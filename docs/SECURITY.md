# Security notes

## Threat model

`github.com/Trysac/u1606-go-llm-fault-server` is a library and a local command. It is test tooling: it is designed to run on 127.0.0.1 inside a test or a developer machine.

Defended:

- **Credentials in the request log**: the `Authorization`, `Api-Key` and `X-Api-Key` header values are masked in `GET /__control/requests`.
- **Oversized input**: request bodies are read with a 1 MiB limit; scenario files are limited to 1 MiB and 1000 scenarios; the recorder keeps at most 1000 requests and stores at most 2048 bytes of each body.
- **Invalid scenario files**: `LoadScenarios` returns a `*ScenarioError` that names the scenario and the field.
- **Scenario file access**: the file named on the command line is opened through `os.OpenRoot` on its directory.
- **Predictable output**: no `math/rand` or `crypto/rand` is used; answer ids come from `sha256` over the seed and request number.

Not defended:

- **Network exposure**: the default listen address is 127.0.0.1. Binding to another address exposes the server and its control endpoints, which have no authentication.
- **TLS**: the server speaks plain HTTP only; TLS is out of scope.
- **Recorded data**: only the listed headers are masked; other headers and bodies (up to 2048 bytes) are stored in memory as sent.
- **Resource exhaustion from clients**: no rate limit or connection limit is applied to incoming requests beyond the body size cap.
- **Production use**: the server returns fabricated answers and faults by design; it must not be used as a real model endpoint.
