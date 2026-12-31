package gollmfaultserver

// Scenario kinds accepted in the "kind" field of a scenario.
const (
	KindOK           = "ok"
	KindInvalidJSON  = "invalid_json"
	KindRateLimit    = "rate_limit"
	KindServerError  = "server_error"
	KindEmpty        = "empty"
	KindContextLimit = "context_limit"
)

// HeaderScenario is the request header that selects a scenario by name.
const HeaderScenario = "X-Fault-Scenario"

// DefaultModel is the model name used when a request does not name one.
const DefaultModel = "fault-model"
