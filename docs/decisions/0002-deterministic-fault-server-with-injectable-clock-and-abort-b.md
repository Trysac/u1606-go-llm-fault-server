# Deterministic fault server with injectable clock and abort-based cuts

Status: accepted (generated, pending human review)

## Context

Testing how a client handles a slow, cut or failing LLM provider needs a local server whose behaviour is reproducible, fast in tests, and able to break a connection in the middle of an SSE event.

## Decision

A single Go package exposes an http.Handler built from YAML or in-code scenarios. Ids derive from sha256 of the seed and the request number, created is constant, delays go through a Clock interface (RealClock or FakeClock), selection follows header, body text, then a wrapping counter, and a cut writes half of an event, flushes and panics with http.ErrAbortHandler. The command is a thin wrapper over Run.

## Consequences

Two runs with the same seed give identical bytes and tests never wait. The cut produces a real truncated connection that clients must handle. The server is not a full OpenAI implementation: no tool calls, real answers or TLS.
