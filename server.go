package gollmfaultserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxBodyBytes = 1 << 20

// Options configures a [Server].
//
// Scenarios is required. Seed feeds the deterministic request ids. Clock
// defaults to [RealClock]; use a [FakeClock] in tests so that delays do not wait.
type Options struct {
	Scenarios []Scenario
	Seed      int64
	Clock     Clock
}

// Server is an http.Handler that imitates an OpenAI-compatible API and fails
// on purpose according to its scenarios.
type Server struct {
	mux       *http.ServeMux
	scenarios []Scenario
	byName    map[string]int
	seed      int64
	clock     Clock
	rec       *recorder
	mu        sync.Mutex
	counter   int
	reqNum    uint64
}

type chatRequest struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
}

type requestList struct {
	Requests []RecordedRequest `json:"requests"`
}

// New validates the options and returns a ready Server. Invalid scenarios are
// reported as *ScenarioError.
func New(opts Options) (*Server, error) {
	scenarios, err := validateScenarios(opts.Scenarios)
	if err != nil {
		return nil, err
	}
	clock := opts.Clock
	if clock == nil {
		clock = RealClock{}
	}
	s := &Server{scenarios: scenarios, byName: make(map[string]int, len(scenarios)), seed: opts.Seed, clock: clock, rec: &recorder{}}
	for i, sc := range scenarios {
		s.byName[sc.Name] = i
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", s.handleModels)
	mux.HandleFunc("POST /v1/chat/completions", s.handleChat)
	mux.HandleFunc("GET /__control/requests", s.handleRequests)
	mux.HandleFunc("POST /__control/reset", s.handleReset)
	s.mux = mux
	return s, nil
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// Requests returns a copy of the recorded requests, oldest first (at most 1000).
func (s *Server) Requests() []RecordedRequest {
	return s.rec.snapshot()
}

// Reset clears the recorded requests and restarts the scenario order and the
// request numbering.
func (s *Server) Reset() {
	s.mu.Lock()
	s.counter = 0
	s.reqNum = 0
	s.mu.Unlock()
	s.rec.reset()
}

func (s *Server) record(r *http.Request, body []byte, scenario string) {
	var rr RecordedRequest
	rr.Method = r.Method
	rr.Path = r.URL.Path
	rr.Headers = maskHeaders(r.Header)
	rr.Body = string(body)
	rr.Scenario = scenario
	s.rec.add(rr)
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	// A failed write means the client is gone; there is nobody left to tell.
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter, status int, typ, code, message string, retryAfter int) {
	if retryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	}
	writeJSON(w, status, errorBody(typ, code, message))
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	s.record(r, nil, "")
	writeJSON(w, http.StatusOK, modelsBody())
}

func (s *Server) handleRequests(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, marshal(requestList{Requests: s.rec.snapshot()}))
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	s.Reset()
	writeJSON(w, http.StatusOK, []byte(`{"status":"reset"}`))
}

// pick chooses the scenario: header, then body text, then the wrapping counter.
func (s *Server) pick(r *http.Request, body []byte) (Scenario, uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqNum++
	num := s.reqNum
	if name := r.Header.Get(HeaderScenario); name != "" {
		idx, ok := s.byName[name]
		if !ok {
			return Scenario{}, num, false
		}
		return s.scenarios[idx], num, true
	}
	for _, sc := range s.scenarios {
		if sc.Match != "" && bytes.Contains(body, []byte(sc.Match)) {
			return sc, num, true
		}
	}
	sc := s.scenarios[s.counter]
	s.counter = (s.counter + 1) % len(s.scenarios)
	return sc, num, true
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "invalid_request_error", "request_too_large", "request body is too large", 0)
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_request_error", "body_unreadable", "request body could not be read", 0)
		return
	}
	var req chatRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "invalid_json", "request body is not a valid chat completion request", 0)
		return
	}
	sc, num, found := s.pick(r, body)
	if !found {
		s.record(r, body, "")
		writeError(w, http.StatusBadRequest, "invalid_request_error", "unknown_scenario", "unknown fault scenario", 0)
		return
	}
	s.record(r, body, sc.Name)
	s.respond(w, r, sc, num, req, body)
}

func msDuration(ms int) time.Duration {
	return time.Duration(ms) * time.Millisecond
}

func (s *Server) respond(w http.ResponseWriter, r *http.Request, sc Scenario, num uint64, req chatRequest, body []byte) {
	ctx := r.Context()
	if err := s.clock.Sleep(ctx, msDuration(sc.FirstTokenDelayMS)); err != nil {
		return
	}
	switch sc.Kind {
	case KindRateLimit:
		writeError(w, http.StatusTooManyRequests, "rate_limit_error", "rate_limit_exceeded", "Rate limit reached for requests", sc.RetryAfterS)
		return
	case KindServerError:
		writeError(w, http.StatusInternalServerError, "server_error", "internal_error", "The server had an error while processing your request", 0)
		return
	case KindContextLimit:
		writeError(w, http.StatusBadRequest, "invalid_request_error", "context_length_exceeded", "The maximum context length of the model was exceeded", 0)
		return
	}
	id := requestID(s.seed, num)
	model := req.Model
	if model == "" {
		model = DefaultModel
	}
	answer := sc.Answer
	if sc.Kind == KindEmpty {
		answer = ""
	}
	if req.Stream {
		var events [][]byte
		if sc.Kind == KindInvalidJSON {
			events = invalidStreamEvents(id)
		} else {
			events = streamEvents(id, model, answer)
		}
		s.writeStream(ctx, w, sc, events)
		return
	}
	var single []byte
	if sc.Kind == KindInvalidJSON {
		single = invalidBody(id)
	} else {
		single = completionBody(id, model, answer, len(strings.Fields(string(body))))
	}
	s.writeSingle(ctx, w, sc, single, len(splitTokens(answer)))
}

// abortWith sends part of a body and closes the connection abruptly.
func abortWith(w http.ResponseWriter, part []byte) {
	if _, err := w.Write(part); err == nil {
		// Best effort: the connection is about to be aborted anyway.
		_ = http.NewResponseController(w).Flush()
	}
	panic(http.ErrAbortHandler)
}

func (s *Server) writeStream(ctx context.Context, w http.ResponseWriter, sc Scenario, events [][]byte) {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	cutAt := min(sc.CutAfterEvents, len(events)-1)
	for i, ev := range events {
		if i > 0 && sc.TokenDelayMS > 0 {
			if err := s.clock.Sleep(ctx, msDuration(sc.TokenDelayMS)); err != nil {
				return
			}
		}
		if sc.CutAfterEvents > 0 && i == cutAt {
			abortWith(w, ev[:len(ev)/2])
		}
		if _, err := w.Write(ev); err != nil {
			return
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}

func (s *Server) writeSingle(ctx context.Context, w http.ResponseWriter, sc Scenario, body []byte, tokens int) {
	if sc.TokenDelayMS > 0 && tokens > 0 {
		if err := s.clock.Sleep(ctx, msDuration(sc.TokenDelayMS*tokens)); err != nil {
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if sc.CutAfterEvents > 0 {
		w.WriteHeader(http.StatusOK)
		abortWith(w, body[:len(body)/2])
	}
	writeJSON(w, http.StatusOK, body)
}
