package gollmfaultserver_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/iotest"

	gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server"
)

const validDoc = `scenarios:
  - name: slow
    match: "slow please"
    first_token_delay_ms: 250
    token_delay_ms: 40
    cut_after_events: 3
    kind: ok
    retry_after_s: 0
    answer: "hello there"
  - name: limited
    kind: rate_limit
    retry_after_s: 7
  - name: plain
    answer: text
`

func TestLoadScenariosValid(t *testing.T) {
	got, err := gollmfaultserver.LoadScenarios(strings.NewReader(validDoc))
	if err != nil {
		t.Fatalf("LoadScenarios: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d scenarios, want 3", len(got))
	}
	want := gollmfaultserver.Scenario{Name: "slow", Match: "slow please", FirstTokenDelayMS: 250, TokenDelayMS: 40, CutAfterEvents: 3, Kind: "ok", Answer: "hello there"}
	if got[0] != want {
		t.Fatalf("first scenario = %+v, want %+v", got[0], want)
	}
	if got[1].Kind != "rate_limit" || got[1].RetryAfterS != 7 {
		t.Fatalf("second scenario = %+v", got[1])
	}
	if got[2].Kind != "ok" {
		t.Fatalf("default kind = %q, want ok", got[2].Kind)
	}
}

func TestLoadScenariosErrors(t *testing.T) {
	tests := []struct {
		name         string
		doc          string
		wantScenario string
		wantField    string
	}{
		{"empty list", "scenarios: []\n", "", "scenarios"},
		{"empty file", "", "", "scenarios"},
		{"comment only", "# nothing\n", "", "scenarios"},
		{"missing name", "scenarios:\n  - answer: x\n", "#1", "name"},
		{"duplicate name", "scenarios:\n  - name: a\n  - name: a\n", "a", "name"},
		{"long name", "scenarios:\n  - name: " + strings.Repeat("n", 129) + "\n", strings.Repeat("n", 129), "name"},
		{"unknown kind", "scenarios:\n  - name: a\n    kind: bogus\n", "a", "kind"},
		{"negative first delay", "scenarios:\n  - name: a\n    first_token_delay_ms: -1\n", "a", "first_token_delay_ms"},
		{"huge first delay", "scenarios:\n  - name: a\n    first_token_delay_ms: 700000\n", "a", "first_token_delay_ms"},
		{"negative token delay", "scenarios:\n  - name: a\n    token_delay_ms: -5\n", "a", "token_delay_ms"},
		{"huge token delay", "scenarios:\n  - name: a\n    token_delay_ms: 700000\n", "a", "token_delay_ms"},
		{"negative cut", "scenarios:\n  - name: a\n    cut_after_events: -1\n", "a", "cut_after_events"},
		{"negative retry", "scenarios:\n  - name: a\n    retry_after_s: -2\n", "a", "retry_after_s"},
		{"rate limit without retry", "scenarios:\n  - name: a\n    kind: rate_limit\n", "a", "retry_after_s"},
		{"long answer", "scenarios:\n  - name: a\n    answer: " + strings.Repeat("x", 70000) + "\n", "a", "answer"},
		{"unknown field", "scenarios:\n  - name: a\n    colour: red\n", "", ""},
		{"wrong type", "scenarios:\n  - name: a\n    first_token_delay_ms: abc\n", "", ""},
		{"not a map", "- a\n- b\n", "", ""},
		{"broken yaml", "scenarios: [\n", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := gollmfaultserver.LoadScenarios(strings.NewReader(tt.doc))
			var se *gollmfaultserver.ScenarioError
			if !errors.As(err, &se) {
				t.Fatalf("error = %v, want *ScenarioError", err)
			}
			if se.Scenario != tt.wantScenario || se.Field != tt.wantField {
				t.Fatalf("got scenario %q field %q, want %q and %q", se.Scenario, se.Field, tt.wantScenario, tt.wantField)
			}
			if len(se.Message) > 200 {
				t.Fatalf("message has %d characters", len(se.Message))
			}
		})
	}
}

func TestLoadScenariosLimits(t *testing.T) {
	_, err := gollmfaultserver.LoadScenarios(strings.NewReader("#" + strings.Repeat("x", 1<<20)))
	var se *gollmfaultserver.ScenarioError
	if !errors.As(err, &se) || !strings.Contains(se.Message, "larger") {
		t.Fatalf("oversize error = %v", err)
	}
	_, err = gollmfaultserver.LoadScenarios(iotest.ErrReader(errors.New("disk gone")))
	if !errors.As(err, &se) || !strings.Contains(se.Message, "disk gone") {
		t.Fatalf("read error = %v", err)
	}
}

func TestScenarioErrorMessage(t *testing.T) {
	e := &gollmfaultserver.ScenarioError{Scenario: "a", Field: "kind", Message: "bad"}
	if got, want := e.Error(), `invalid scenario "a" field "kind": bad`; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if got, want := (&gollmfaultserver.ScenarioError{Message: "bad"}).Error(), "invalid scenario: bad"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if e.Code() != "invalid_scenario" {
		t.Fatalf("Code() = %q", e.Code())
	}
}

func TestNewValidation(t *testing.T) {
	var se *gollmfaultserver.ScenarioError
	if _, err := gollmfaultserver.New(gollmfaultserver.Options{}); !errors.As(err, &se) || se.Field != "scenarios" {
		t.Fatalf("empty options error = %v", err)
	}
	if _, err := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: []gollmfaultserver.Scenario{{Name: "a", Kind: "bogus"}}}); !errors.As(err, &se) || se.Field != "kind" {
		t.Fatalf("bad kind error = %v", err)
	}
	many := make([]gollmfaultserver.Scenario, 1001)
	for i := range many {
		many[i] = gollmfaultserver.Scenario{Name: fmt.Sprintf("s%d", i)}
	}
	if _, err := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: many}); !errors.As(err, &se) || se.Field != "scenarios" {
		t.Fatalf("too many scenarios error = %v", err)
	}
	longName := strings.Repeat("n", 300)
	if _, err := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: []gollmfaultserver.Scenario{{Name: longName}}}); !errors.As(err, &se) || len(se.Scenario) != 200 {
		t.Fatalf("long name error = %v", err)
	}
}
