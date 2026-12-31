# Testing

## Running

```sh
go vet ./...
go test -race -cover ./...
```

## Tests

The tests live next to the code and exercise the public API through `httptest.NewServer`, using one table of scenarios. Named tests:

- `TestTwoRunsWithTheSameSeedAreIdentical`: the same seed and requests give byte-identical answers.
- `TestCutHappensInsideAnEvent`: a cut closes the connection in the middle of an event, not between events.
- `TestRealClientRunsEveryScenario`: a real HTTP client goes through every scenario against the built program.
- `TestExampleRecovers`: an application recovers from a 429 and from a cut answer.
- `TestDisconnectLeavesNoGoroutine`: a client that disconnects stops its answer and leaves no goroutine behind.

Delays use the injectable `FakeClock`, so the tests do not wait on the wall clock.

## Policy

- Tests are deterministic: no wall clock and no dependence on test order.
- The tests use no network beyond 127.0.0.1, no remote service and no real model.
- Repeated steps are kept in helper functions.
- Each bug fix starts with a failing test that reproduces it.
