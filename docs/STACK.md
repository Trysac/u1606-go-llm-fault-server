# Stack

## Used

| Tool | Why |
|---|---|
| Go >= 1.24 | Required for `os.OpenRoot`; one toolchain covers build, test and format. |
| Go modules | Built-in dependency management with checksum verification (`go.sum`). |
| `go.yaml.in/yaml/v3` v3.0.6 | The only third-party dependency; it parses the scenarios file. |
| gofmt + go vet | The canonical formatter and static checks; no configuration to maintain. |
| go test (race detector, cover) | Built-in tests, runnable examples, race detection and coverage. |
| govulncheck | Official scanner that reports only vulnerabilities reachable from the code. |
| gitleaks | Secret scanning locally and in CI. |
| gosec | Security linter; high severity findings fail the security gate. |

## Discarded

| Tool | Why not |
|---|---|
| golangci-lint | Large external tool; `go vet` is enough for a small library. |
| testify | The standard `testing` package keeps the module dependency-free. |
