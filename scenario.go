package gollmfaultserver

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

const maxScenarioFileBytes = 1 << 20

const maxScenarios = 1000

const maxNameLen = 128

const maxAnswerBytes = 65536

const maxDelayMS = 600000

const maxErrorText = 200

// Scenario describes how the server answers one request.
//
// Name identifies the scenario. Match is a text that selects it when the
// request body contains it. FirstTokenDelayMS delays the first byte and
// TokenDelayMS the following events. CutAfterEvents, when positive, cuts the
// connection in the middle of the event that follows that many whole events.
// Kind is one of the Kind constants (default ok), RetryAfterS is the
// Retry-After value of a rate_limit answer and Answer is the text returned.
type Scenario struct {
	Name              string `yaml:"name"`
	Match             string `yaml:"match"`
	FirstTokenDelayMS int    `yaml:"first_token_delay_ms"`
	TokenDelayMS      int    `yaml:"token_delay_ms"`
	CutAfterEvents    int    `yaml:"cut_after_events"`
	Kind              string `yaml:"kind"`
	RetryAfterS       int    `yaml:"retry_after_s"`
	Answer            string `yaml:"answer"`
}

// ScenarioError reports an invalid scenario or scenario file. Scenario and
// Field are empty when the problem is not tied to one scenario or field.
type ScenarioError struct {
	Scenario string
	Field    string
	Message  string
}

// Error implements the error interface.
func (e *ScenarioError) Error() string {
	text := "invalid scenario"
	if e.Scenario != "" {
		text += fmt.Sprintf(" %q", e.Scenario)
	}
	if e.Field != "" {
		text += fmt.Sprintf(" field %q", e.Field)
	}
	return text + ": " + e.Message
}

// Code returns the stable machine-readable code of the error.
func (e *ScenarioError) Code() string {
	return "invalid_scenario"
}

func truncate(s string) string {
	r := []rune(s)
	if len(r) > maxErrorText {
		return string(r[:maxErrorText])
	}
	return s
}

func newScenarioError(scenario, field, message string) *ScenarioError {
	return &ScenarioError{Scenario: truncate(scenario), Field: field, Message: truncate(message)}
}

type scenarioFile struct {
	Scenarios []Scenario `yaml:"scenarios"`
}

// LoadScenarios reads a YAML document with a top-level "scenarios" list. The
// input is limited to 1 MiB. Any problem is returned as a *ScenarioError.
func LoadScenarios(r io.Reader) ([]Scenario, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxScenarioFileBytes+1))
	if err != nil {
		return nil, newScenarioError("", "", "cannot read scenarios: "+err.Error())
	}
	if len(data) > maxScenarioFileBytes {
		return nil, newScenarioError("", "", "scenario file is larger than 1 MiB")
	}
	var file scenarioFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, newScenarioError("", "scenarios", "file is empty")
		}
		return nil, newScenarioError("", "", "invalid YAML: "+err.Error())
	}
	return validateScenarios(file.Scenarios)
}

func validateScenarios(in []Scenario) ([]Scenario, error) {
	if len(in) == 0 {
		return nil, newScenarioError("", "scenarios", "at least one scenario is required")
	}
	if len(in) > maxScenarios {
		return nil, newScenarioError("", "scenarios", "too many scenarios")
	}
	out := make([]Scenario, len(in))
	seen := make(map[string]bool, len(in))
	for i, sc := range in {
		label := sc.Name
		if label == "" {
			label = fmt.Sprintf("#%d", i+1)
		}
		if sc.Name == "" {
			return nil, newScenarioError(label, "name", "name is required")
		}
		if len(sc.Name) > maxNameLen {
			return nil, newScenarioError(label, "name", "name is too long")
		}
		if seen[sc.Name] {
			return nil, newScenarioError(label, "name", "duplicate name")
		}
		seen[sc.Name] = true
		switch sc.Kind {
		case "":
			sc.Kind = KindOK
		case KindOK, KindInvalidJSON, KindRateLimit, KindServerError, KindEmpty, KindContextLimit:
		default:
			return nil, newScenarioError(label, "kind", fmt.Sprintf("unknown kind %q", sc.Kind))
		}
		if sc.FirstTokenDelayMS < 0 || sc.FirstTokenDelayMS > maxDelayMS {
			return nil, newScenarioError(label, "first_token_delay_ms", "must be between 0 and 600000")
		}
		if sc.TokenDelayMS < 0 || sc.TokenDelayMS > maxDelayMS {
			return nil, newScenarioError(label, "token_delay_ms", "must be between 0 and 600000")
		}
		if sc.CutAfterEvents < 0 {
			return nil, newScenarioError(label, "cut_after_events", "must not be negative")
		}
		if sc.RetryAfterS < 0 {
			return nil, newScenarioError(label, "retry_after_s", "must not be negative")
		}
		if sc.Kind == KindRateLimit && sc.RetryAfterS == 0 {
			return nil, newScenarioError(label, "retry_after_s", "a rate_limit scenario needs a positive value")
		}
		if len(sc.Answer) > maxAnswerBytes {
			return nil, newScenarioError(label, "answer", "answer is too long")
		}
		out[i] = sc
	}
	return out, nil
}
