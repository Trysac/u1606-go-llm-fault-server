package gollmfaultserver_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server"
)

func faultScenarios() []gollmfaultserver.Scenario {
	return []gollmfaultserver.Scenario{
		{Name: "ok", Answer: "hello brave new world"},
		{Name: "slow", FirstTokenDelayMS: 500, TokenDelayMS: 100, Answer: "one two three"},
		{Name: "cut", CutAfterEvents: 2, Answer: "alpha beta gamma delta"},
		{Name: "badjson", Kind: "invalid_json", Answer: "x"},
		{Name: "ratelimit", Kind: "rate_limit", RetryAfterS: 3},
		{Name: "boom", Kind: "server_error"},
		{Name: "empty", Kind: "empty", Answer: "ignored"},
		{Name: "ctx", Kind: "context_limit"},
	}
}

func hasInvalidEvent(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		payload, ok := strings.CutPrefix(line, "data: ")
		if ok && payload != "[DONE]" && !json.Valid([]byte(payload)) {
			return true
		}
	}
	return false
}

func errorCode(t *testing.T, body string) string {
	t.Helper()
	var doc errorDoc
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("error body is not JSON: %v: %q", err, body)
	}
	return doc.Error.Code
}

func checkScenario(t *testing.T, name string, stream bool, res result) {
	t.Helper()
	switch name {
	case "ok", "slow":
		want := "hello brave new world"
		if name == "slow" {
			want = "one two three"
		}
		if res.status != 200 || res.readErr != nil {
			t.Fatalf("status %d, read error %v", res.status, res.readErr)
		}
		if got := contentOf(t, res, stream); got != want {
			t.Fatalf("content = %q, want %q", got, want)
		}
		if _, done := parseSSE(res.body); stream && !done {
			t.Fatal("stream did not end with [DONE]")
		}
	case "cut":
		if res.status != 200 || res.readErr == nil {
			t.Fatalf("status %d, read error %v: want a cut answer", res.status, res.readErr)
		}
		if !stream && json.Valid([]byte(res.body)) {
			t.Fatal("cut body is complete JSON")
		}
	case "badjson":
		if res.status != 200 {
			t.Fatalf("status %d", res.status)
		}
		if stream && !hasInvalidEvent(res.body) {
			t.Fatal("stream has no invalid event")
		}
		if !stream && json.Valid([]byte(res.body)) {
			t.Fatal("body is valid JSON")
		}
	case "ratelimit":
		if res.status != 429 || res.header.Get("Retry-After") != "3" || errorCode(t, res.body) != "rate_limit_exceeded" {
			t.Fatalf("status %d, Retry-After %q, body %q", res.status, res.header.Get("Retry-After"), res.body)
		}
	case "boom":
		if res.status != 500 || errorCode(t, res.body) != "internal_error" {
			t.Fatalf("status %d, body %q", res.status, res.body)
		}
	case "empty":
		if res.status != 200 || contentOf(t, res, stream) != "" {
			t.Fatalf("status %d, body %q", res.status, res.body)
		}
		if _, done := parseSSE(res.body); stream && !done {
			t.Fatal("empty stream did not end with [DONE]")
		}
	case "ctx":
		if res.status != 400 || errorCode(t, res.body) != "context_length_exceeded" {
			t.Fatalf("status %d, body %q", res.status, res.body)
		}
	default:
		t.Fatalf("unexpected scenario %q", name)
	}
}

func TestModelsList(t *testing.T) {
	_, ts, _ := newServer(t, faultScenarios(), 1)
	res := call(t, ts, http.MethodGet, "/v1/models")
	if res.status != 200 || res.header.Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, content type %q", res.status, res.header.Get("Content-Type"))
	}
	var doc struct {
		Object string `json:"object"`
		Data   []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(res.body), &doc); err != nil {
		t.Fatalf("models body: %v", err)
	}
	if doc.Object != "list" || len(doc.Data) != 1 || doc.Data[0].ID != "fault-model" {
		t.Fatalf("unexpected models document: %s", res.body)
	}
}

func TestChatShapes(t *testing.T) {
	_, ts, _ := newServer(t, faultScenarios(), 1)
	res := post(t, ts, chatPayload(false), gollmfaultserver.HeaderScenario, "ok")
	var doc completionDoc
	if err := json.Unmarshal([]byte(res.body), &doc); err != nil {
		t.Fatalf("completion: %v", err)
	}
	if !strings.HasPrefix(doc.ID, "chatcmpl-") || len(doc.ID) != 33 || doc.Model != "test-model" {
		t.Fatalf("id %q model %q", doc.ID, doc.Model)
	}
	if !strings.Contains(res.body, `"finish_reason":"stop"`) || !strings.Contains(res.body, `"usage"`) {
		t.Fatalf("missing fields in %s", res.body)
	}
	streamed := post(t, ts, chatPayload(true), gollmfaultserver.HeaderScenario, "ok")
	if streamed.header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type %q", streamed.header.Get("Content-Type"))
	}
	if !strings.HasPrefix(streamed.body, "data: ") || !strings.Contains(streamed.body, `"role":"assistant"`) || !strings.HasSuffix(streamed.body, "data: [DONE]\n\n") {
		t.Fatalf("unexpected stream: %q", streamed.body)
	}
	defaulted := post(t, ts, `{"messages":[]}`, gollmfaultserver.HeaderScenario, "ok")
	var doc2 completionDoc
	if err := json.Unmarshal([]byte(defaulted.body), &doc2); err != nil || doc2.Model != "fault-model" {
		t.Fatalf("default model: %v %q", err, defaulted.body)
	}
}

func TestCutHappensInsideAnEvent(t *testing.T) {
	cutting := []gollmfaultserver.Scenario{{Name: "s", CutAfterEvents: 2, Answer: "alpha beta gamma delta"}}
	whole := []gollmfaultserver.Scenario{{Name: "s", Answer: "alpha beta gamma delta"}}
	_, tsCut, _ := newServer(t, cutting, 9)
	_, tsFull, _ := newServer(t, whole, 9)
	cutRes := post(t, tsCut, chatPayload(true))
	full := post(t, tsFull, chatPayload(true))
	if cutRes.readErr == nil {
		t.Fatal("the cut stream ended cleanly")
	}
	if strings.HasSuffix(cutRes.body, "\n\n") {
		t.Fatalf("cut fell between events: %q", cutRes.body)
	}
	if got := strings.Count(cutRes.body, "\n\n"); got != 2 {
		t.Fatalf("%d whole events before the cut, want 2", got)
	}
	fragment := cutRes.body[strings.LastIndex(cutRes.body, "\n\n")+2:]
	if !strings.HasPrefix(fragment, "data: ") || len(fragment) <= len("data: ") {
		t.Fatalf("fragment %q is not the start of an event", fragment)
	}
	if !strings.HasPrefix(full.body, cutRes.body) || len(cutRes.body) >= len(full.body) {
		t.Fatalf("cut body is not a strict prefix of the whole body")
	}
}

func transcript(t *testing.T, seed int64) string {
	t.Helper()
	_, ts, _ := newServer(t, faultScenarios(), seed)
	var sb strings.Builder
	for _, sc := range faultScenarios() {
		for _, stream := range []bool{false, true} {
			res := post(t, ts, chatPayload(stream), gollmfaultserver.HeaderScenario, sc.Name)
			sb.WriteString(fmt.Sprintf("%d|%s|%t\n%s\n", res.status, res.header.Get("Retry-After"), res.readErr != nil, res.body))
		}
	}
	return sb.String()
}

func TestTwoRunsWithTheSameSeedAreIdentical(t *testing.T) {
	first := transcript(t, 42)
	second := transcript(t, 42)
	if first != second {
		t.Fatal("two runs with the same seed differ")
	}
	if !strings.Contains(first, "chatcmpl-") {
		t.Fatal("transcript has no completion id")
	}
	if first == transcript(t, 43) {
		t.Fatal("a different seed gave the same bytes")
	}
}

func answerOf(t *testing.T, ts *httptest.Server, body string, hdr ...string) string {
	t.Helper()
	return contentOf(t, post(t, ts, body, hdr...), false)
}

func TestScenarioSelection(t *testing.T) {
	scenarios := []gollmfaultserver.Scenario{
		{Name: "a", Answer: "AAA"},
		{Name: "b", Answer: "BBB"},
		{Name: "m", Match: "trigger-word", Answer: "MMM"},
	}
	_, ts, _ := newServer(t, scenarios, 1)
	plain := chatPayload(false)
	trigger := `{"model":"m","messages":[{"role":"user","content":"please trigger-word now"}]}`
	steps := []struct {
		name string
		body string
		hdr  []string
		want string
	}{
		{"first by order", plain, nil, "AAA"},
		{"second by order", plain, nil, "BBB"},
		{"by text", trigger, nil, "MMM"},
		{"third by order", plain, nil, "MMM"},
		{"wraps around", plain, nil, "AAA"},
		{"by header", plain, []string{gollmfaultserver.HeaderScenario, "b"}, "BBB"},
		{"header beats text", trigger, []string{gollmfaultserver.HeaderScenario, "a"}, "AAA"},
		{"order continues", plain, nil, "BBB"},
	}
	for _, st := range steps {
		if got := answerOf(t, ts, st.body, st.hdr...); got != st.want {
			t.Fatalf("%s: got %q, want %q", st.name, got, st.want)
		}
	}
	if res := call(t, ts, http.MethodPost, "/__control/reset"); res.status != 200 {
		t.Fatalf("reset status %d", res.status)
	}
	if got := answerOf(t, ts, plain); got != "AAA" {
		t.Fatalf("after reset got %q, want AAA", got)
	}
}

func TestUnknownScenarioHeader(t *testing.T) {
	srv, ts, _ := newServer(t, faultScenarios(), 1)
	res := post(t, ts, chatPayload(false), gollmfaultserver.HeaderScenario, "nope")
	if res.status != 400 || errorCode(t, res.body) != "unknown_scenario" {
		t.Fatalf("status %d, body %q", res.status, res.body)
	}
	if reqs := srv.Requests(); len(reqs) != 1 || reqs[0].Scenario != "" {
		t.Fatalf("recorded %+v", reqs)
	}
}

func TestRecorderMasksSecrets(t *testing.T) {
	srv, ts, _ := newServer(t, faultScenarios(), 1)
	post(t, ts, chatPayload(false), "Authorization", "Bearer not-a-real-key", "Api-Key", "not-a-real-key", "X-Api-Key", "not-a-real-key", "X-Custom", "visible", gollmfaultserver.HeaderScenario, "ok")
	res := call(t, ts, http.MethodGet, "/__control/requests")
	if res.status != 200 || strings.Contains(res.body, "not-a-real-key") {
		t.Fatalf("status %d, secret leaked: %s", res.status, res.body)
	}
	var doc requestsDoc
	if err := json.Unmarshal([]byte(res.body), &doc); err != nil {
		t.Fatalf("requests body: %v", err)
	}
	if len(doc.Requests) != 1 {
		t.Fatalf("recorded %d requests, want 1", len(doc.Requests))
	}
	r := doc.Requests[0]
	for _, name := range []string{"Authorization", "Api-Key", "X-Api-Key"} {
		if r.Headers[name] != "[masked]" {
			t.Fatalf("header %s = %q", name, r.Headers[name])
		}
	}
	if r.Headers["X-Custom"] != "visible" || r.Method != "POST" || r.Path != "/v1/chat/completions" || r.Scenario != "ok" || r.Seq != 1 || !strings.Contains(r.Body, "test-model") {
		t.Fatalf("unexpected record %+v", r)
	}
	if len(srv.Requests()) != 1 {
		t.Fatal("Requests() does not match the control endpoint")
	}
	call(t, ts, http.MethodPost, "/__control/reset")
	after := call(t, ts, http.MethodGet, "/__control/requests")
	if !strings.Contains(after.body, `"requests":[]`) || len(srv.Requests()) != 0 {
		t.Fatalf("requests not cleared: %s", after.body)
	}
	post(t, ts, chatPayload(false))
	srv.Reset()
	if len(srv.Requests()) != 0 {
		t.Fatal("Reset did not clear the requests")
	}
}

func serveDirect(srv *gollmfaultserver.Server, method, path string, body io.Reader) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(method, path, body))
	return rec
}

func TestRecorderEvictsOldest(t *testing.T) {
	srv, err := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: faultScenarios()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for i := 0; i < 1005; i++ {
		serveDirect(srv, http.MethodGet, "/v1/models", nil)
	}
	reqs := srv.Requests()
	if len(reqs) != 1000 || reqs[0].Seq != 6 || reqs[999].Seq != 1005 {
		t.Fatalf("got %d records, first seq %d, last seq %d", len(reqs), reqs[0].Seq, reqs[len(reqs)-1].Seq)
	}
	srv.Reset()
	pad := `{"model":"m","pad":"` + strings.Repeat("a", 5000) + `"}`
	serveDirect(srv, http.MethodPost, "/v1/chat/completions", strings.NewReader(pad))
	if got := srv.Requests(); len(got) != 1 || len(got[0].Body) != 2048 {
		t.Fatalf("stored body not capped: %d records", len(got))
	}
}

func TestRequestErrors(t *testing.T) {
	srv, err := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: faultScenarios()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	tests := []struct {
		name   string
		method string
		path   string
		body   func() io.Reader
		want   int
	}{
		{"wrong method", http.MethodGet, "/v1/chat/completions", func() io.Reader { return nil }, 405},
		{"unknown path", http.MethodPost, "/nope", func() io.Reader { return nil }, 404},
		{"invalid JSON", http.MethodPost, "/v1/chat/completions", func() io.Reader { return strings.NewReader("{oops") }, 400},
		{"wrong field type", http.MethodPost, "/v1/chat/completions", func() io.Reader { return strings.NewReader(`{"stream":"yes"}`) }, 400},
		{"unreadable body", http.MethodPost, "/v1/chat/completions", func() io.Reader { return iotest.ErrReader(errors.New("boom")) }, 400},
		{"oversize body", http.MethodPost, "/v1/chat/completions", func() io.Reader { return strings.NewReader(strings.Repeat("a", 1<<20+10)) }, 413},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveDirect(srv, tt.method, tt.path, tt.body())
			if rec.Code != tt.want {
				t.Fatalf("status %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestFakeClockSeesDelays(t *testing.T) {
	_, ts, clock := newServer(t, faultScenarios(), 1)
	post(t, ts, chatPayload(true), gollmfaultserver.HeaderScenario, "slow")
	if got := clock.Elapsed(); got != time.Second {
		t.Fatalf("stream delay = %v, want 1s", got)
	}
	post(t, ts, chatPayload(false), gollmfaultserver.HeaderScenario, "slow")
	if got := clock.Elapsed(); got != 1800*time.Millisecond {
		t.Fatalf("total delay = %v, want 1.8s", got)
	}
}

func TestDisconnectLeavesNoGoroutine(t *testing.T) {
	base := runtime.NumGoroutine()
	srv, err := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: []gollmfaultserver.Scenario{{Name: "slow", TokenDelayMS: 60000, Answer: "one two three"}}, Seed: 1})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	done := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		srv.ServeHTTP(w, r)
	}))
	defer ts.Close()
	transport := &http.Transport{}
	client := &http.Client{Transport: transport}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/v1/chat/completions", strings.NewReader(chatPayload(true)))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "data: ") {
		t.Fatalf("first event: %q, %v", line, err)
	}
	cancel()
	_ = resp.Body.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler kept running after the client left")
	}
	ts.Close()
	transport.CloseIdleConnections()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && runtime.NumGoroutine() > base {
		time.Sleep(10 * time.Millisecond)
	}
	if got := runtime.NumGoroutine(); got > base {
		t.Fatalf("%d goroutines after the disconnect, %d before", got, base)
	}
}

func TestDefaultClockServes(t *testing.T) {
	srv, err := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: []gollmfaultserver.Scenario{{Name: "fast", FirstTokenDelayMS: 1, Answer: "hi"}}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rec := serveDirect(srv, http.MethodPost, "/v1/chat/completions", strings.NewReader(chatPayload(false)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"content":"hi"`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}
