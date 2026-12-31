# Architecture

`gollmfaultserver` is a single Go package at the repository root plus the command `cmd/llm-fault-server`.

| File | Role |
|---|---|
| `scenario.go` | `Scenario`, `ScenarioError`, `LoadScenarios` and the shared validation (size, count and delay limits) |
| `clock.go` | `Clock` with `Now()` and `Sleep(ctx, d)`, `RealClock` (timer and `ctx.Done()`), `FakeClock` (adds up time under a mutex) |
| `recorder.go` | `RecordedRequest` and a mutex-protected list capped at 1000 entries; masks `Authorization`, `Api-Key`, `X-Api-Key` |
| `answer.go` | Builds chat completions, SSE events and error bodies as bytes |
| `server.go` | `Options`, `New`, `Server.ServeHTTP` over its own `http.NewServeMux()`, scenario selection |
| `run.go` | `Run(ctx, args, stdout, stderr) int`, the logic of the command; it listens first, prints the real address, then serves until the context ends |

## Decisions

- Determinism: the id of an answer is the start of `sha256(seed:request number)` and `created` is a constant, so two runs with the same seed and requests give the same bytes. No time of day and no random source is used.
- A cut writes the first half of the bytes of one event, flushes and panics with `http.ErrAbortHandler`, so the connection closes in the middle of an event. In a non-stream answer a positive `cut_after_events` cuts the body in half.
- Delays go through `Clock`, and a client that disconnects cancels the request context, which ends the sleep.
- The scenario file named on the command line is opened through `os.OpenRoot` on its directory.
- Limits: 1 MiB request body, 1 MiB scenario file, 1000 scenarios, 1000 recorded requests with bodies capped at 2048 bytes.
