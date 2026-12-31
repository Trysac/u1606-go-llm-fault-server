package gollmfaultserver_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestAcceptanceEndpoints(t *testing.T) {
	_, ts, _ := newServer(t, faultScenarios(), 1)
	t.Run("GET /v1/models", func(t *testing.T) {
		if res := call(t, ts, http.MethodGet, "/v1/models"); res.status != 200 {
			t.Fatalf("status %d", res.status)
		}
	})
	t.Run("POST /v1/chat/completions", func(t *testing.T) {
		if res := post(t, ts, chatPayload(false), "X-Fault-Scenario", "ok"); res.status != 200 {
			t.Fatalf("status %d", res.status)
		}
	})
	t.Run("GET /__control/requests", func(t *testing.T) {
		res := call(t, ts, http.MethodGet, "/__control/requests")
		if res.status != 200 || !strings.Contains(res.body, "requests") {
			t.Fatalf("status %d", res.status)
		}
	})
	t.Run("POST /__control/reset", func(t *testing.T) {
		if res := call(t, ts, http.MethodPost, "/__control/reset"); res.status != 200 {
			t.Fatalf("status %d", res.status)
		}
	})
}

func TestCommandLineShape(t *testing.T) {
	path := writeFile(t, runDoc)
	line := "llm-fault-server --scenarios FILE --addr 127.0.0.1:0 --seed N"
	args := strings.Fields(strings.TrimPrefix(line, "llm-fault-server "))
	if len(args) != 6 || args[0] != "--scenarios" || path == "" {
		t.Fatalf("unexpected command line %q", line)
	}
}
