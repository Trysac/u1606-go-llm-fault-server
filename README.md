# go-llm-fault-server

A fake OpenAI-compatible server that is slow, cuts answers or fails on purpose, to test your client.
Testing how an application reacts to a slow or failing model is hard and expensive with a real provider.
This server runs locally, is deterministic and needs no account.

## Install

The package is not published yet. Use it from the repository (Go 1.24 or newer is needed for `os.OpenRoot`):

```sh
git clone https://github.com/Trysac/u1606-go-llm-fault-server.git
cd u1606-go-llm-fault-server
go build -o llm-fault-server ./cmd/llm-fault-server
```

In another module, depend on `github.com/Trysac/u1606-go-llm-fault-server` with a `replace` directive that points to your clone.

## Usage

As an `http.Handler` inside Go tests:

```go
package main

import ("fmt"; "net/http"; "net/http/httptest"; "strings"; gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server")

func main() {
	srv, _ := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: []gollmfaultserver.Scenario{{Name: "limited", Kind: gollmfaultserver.KindRateLimit, RetryAfterS: 2}}})
	ts := httptest.NewServer(srv)
	defer ts.Close()
	resp, _ := http.Post(ts.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"m"}`))
	fmt.Println(resp.StatusCode, resp.Header.Get("Retry-After"))
}
```

As a command:

```sh
llm-fault-server --scenarios scenarios.yaml --addr 127.0.0.1:0 --seed 1
```

The command prints `listening on http://127.0.0.1:PORT` and serves until interrupted. A scenarios file:

```yaml
scenarios:
  - name: limited
    kind: rate_limit
    retry_after_s: 2
  - name: cut
    cut_after_events: 2
    answer: hello from the fault server
  - name: fine
    answer: hello from the fault server
```

Fields: `name`, `match`, `first_token_delay_ms`, `token_delay_ms`, `cut_after_events`, `kind` (`ok`, `invalid_json`, `rate_limit`, `server_error`, `empty`, `context_limit`), `retry_after_s`, `answer`.

Selection order: the `X-Fault-Scenario` header first (an unknown name returns 400), then the first scenario whose `match` is non-empty and contained in the request body, then the scenarios in order with a counter that wraps around.

## Public API

- `New(Options) (*Server, error)`: builds a server. `Options` has `Scenarios []Scenario`, `Seed` and `Clock`. `*Server` implements `http.Handler` through its own mux.
- `LoadScenarios(r io.Reader) ([]Scenario, error)`: reads a YAML file with a `scenarios` list.
- `Scenario`: one fault definition with the fields listed above.
- `ScenarioError`: returned for an invalid scenario file; it carries the scenario name and field.
- `Run(ctx, args, stdout, stderr) int`: the logic of the `llm-fault-server` command.

Routes: `GET /v1/models` and `POST /v1/chat/completions`, as normal answers or as streams. `GET /__control/requests` lists the recorded requests, with `Authorization`, `Api-Key` and `X-Api-Key` values masked. `POST /__control/reset` clears the records and restarts the scenario order.

Limits: 1 MiB request body, 1 MiB scenario file, 1000 scenarios, 1000 recorded requests with bodies capped at 2048 bytes. A non-stream answer with a positive `cut_after_events` sends half of the body and closes the connection.

The server listens on 127.0.0.1 by default. Real model answers, tool calls and TLS are not provided.

## How to verify

```sh
go vet ./...
go test -race -cover ./...
```

The tests use no network beyond 127.0.0.1.

## Security

See [docs/SECURITY.md](docs/SECURITY.md) for the threat model and its limits.

## License

MIT
