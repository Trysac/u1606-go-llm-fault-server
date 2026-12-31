package gollmfaultserver_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server"
)

// scenarioFile holds the scenarios of faultScenarios in the YAML format the command reads.
const scenarioFile = `scenarios:
  - name: ok
    answer: hello brave new world
  - name: slow
    first_token_delay_ms: 500
    token_delay_ms: 100
    answer: one two three
  - name: cut
    cut_after_events: 2
    answer: alpha beta gamma delta
  - name: badjson
    kind: invalid_json
    answer: x
  - name: ratelimit
    kind: rate_limit
    retry_after_s: 3
  - name: boom
    kind: server_error
  - name: empty
    kind: empty
    answer: ignored
  - name: ctx
    kind: context_limit
`

// startCommand builds the program, runs it on a free port and returns its base URL.
func startCommand(t *testing.T, scenarios string) string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), buildCommand(t),
		"--scenarios", writeFile(t, scenarios), "--addr", "127.0.0.1:0", "--seed", "1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("reading the address: %v", err)
	}
	base, ok := strings.CutPrefix(strings.TrimSpace(line), "listening on ")
	if !ok {
		t.Fatalf("unexpected first line %q", line)
	}
	return base
}

// The client talks over TCP to the built program, with its real clock and scenarios file.
func TestRealClientRunsEveryScenario(t *testing.T) {
	base := startCommand(t, scenarioFile)
	client := &http.Client{Timeout: 30 * time.Second}
	for _, sc := range faultScenarios() {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", sc.Name, stream), func(t *testing.T) {
				start := time.Now()
				res, err := send(client, base, chatPayload(stream), gollmfaultserver.HeaderScenario, sc.Name)
				if err != nil {
					t.Fatalf("POST failed: %v", err)
				}
				checkScenario(t, sc.Name, stream, res)
				if wait := time.Duration(sc.FirstTokenDelayMS) * time.Millisecond; time.Since(start) < wait {
					t.Fatalf("answered in %v, want at least %v", time.Since(start), wait)
				}
			})
		}
	}
}
