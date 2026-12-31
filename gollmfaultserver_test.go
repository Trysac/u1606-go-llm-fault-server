package gollmfaultserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server"
)

type result struct {
	status  int
	header  http.Header
	body    string
	readErr error
}

type messageDoc struct {
	Content string `json:"content"`
}

type choiceDoc struct {
	Message messageDoc `json:"message"`
}

type completionDoc struct {
	ID      string      `json:"id"`
	Model   string      `json:"model"`
	Choices []choiceDoc `json:"choices"`
}

type deltaDoc struct {
	Content string `json:"content"`
}

type streamChoiceDoc struct {
	Delta deltaDoc `json:"delta"`
}

type chunkDoc struct {
	Choices []streamChoiceDoc `json:"choices"`
}

type errorBody struct {
	Code string `json:"code"`
}

type errorDoc struct {
	Error errorBody `json:"error"`
}

type requestsDoc struct {
	Requests []gollmfaultserver.RecordedRequest `json:"requests"`
}

func chatPayload(stream bool) string {
	return fmt.Sprintf(`{"model":"test-model","stream":%t,"messages":[{"role":"user","content":"hi"}]}`, stream)
}

func send(client *http.Client, baseURL, body string, hdr ...string) (result, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, baseURL+"/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		return result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := client.Do(req)
	if err != nil {
		return result{}, err
	}
	data, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return result{status: resp.StatusCode, header: resp.Header, body: string(data), readErr: readErr}, nil
}

func post(t *testing.T, ts *httptest.Server, body string, hdr ...string) result {
	t.Helper()
	res, err := send(ts.Client(), ts.URL, body, hdr...)
	if err != nil {
		t.Fatalf("POST failed: %v", err)
	}
	return res
}

func call(t *testing.T, ts *httptest.Server, method, path string) result {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, ts.URL+path, nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, path, err)
	}
	data, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return result{status: resp.StatusCode, header: resp.Header, body: string(data), readErr: readErr}
}

func newServer(t *testing.T, scenarios []gollmfaultserver.Scenario, seed int64) (*gollmfaultserver.Server, *httptest.Server, *gollmfaultserver.FakeClock) {
	t.Helper()
	clock := gollmfaultserver.NewFakeClock(time.Unix(0, 0))
	srv, err := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: scenarios, Seed: seed, Clock: clock})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return srv, ts, clock
}

// parseSSE joins the content deltas of a stream and reports whether [DONE] was seen.
func parseSSE(body string) (string, bool) {
	var sb strings.Builder
	done := false
	for _, line := range strings.Split(body, "\n") {
		payload, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		if payload == "[DONE]" {
			done = true
			continue
		}
		var c chunkDoc
		if err := json.Unmarshal([]byte(payload), &c); err != nil {
			continue
		}
		for _, ch := range c.Choices {
			sb.WriteString(ch.Delta.Content)
		}
	}
	return sb.String(), done
}

func contentOf(t *testing.T, res result, stream bool) string {
	t.Helper()
	if stream {
		content, _ := parseSSE(res.body)
		return content
	}
	var doc completionDoc
	if err := json.Unmarshal([]byte(res.body), &doc); err != nil {
		t.Fatalf("body is not a completion: %v: %q", err, res.body)
	}
	if len(doc.Choices) != 1 {
		t.Fatalf("want one choice, got %d", len(doc.Choices))
	}
	return doc.Choices[0].Message.Content
}

func TestKindConstants(t *testing.T) {
	want := []string{"ok", "invalid_json", "rate_limit", "server_error", "empty", "context_limit"}
	got := []string{gollmfaultserver.KindOK, gollmfaultserver.KindInvalidJSON, gollmfaultserver.KindRateLimit, gollmfaultserver.KindServerError, gollmfaultserver.KindEmpty, gollmfaultserver.KindContextLimit}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("kind %d = %q, want %q", i, got[i], want[i])
		}
	}
	if gollmfaultserver.HeaderScenario != "X-Fault-Scenario" || gollmfaultserver.DefaultModel != "fault-model" {
		t.Fatal("unexpected header or model constant")
	}
}
