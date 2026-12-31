# Project record

## Objective

Provide a fake OpenAI-compatible server that is slow, cuts answers or fails on purpose, so that applications can test how they react to a slow or failing model without a real provider.

## Scope

- In scope: the public API described in [README.md](../README.md): `New`, `Options`, `LoadScenarios`, `Scenario`, `ScenarioError` and `Run`; the `llm-fault-server` command; the chat completion and model listing routes in normal and stream shape; scenario selection; request recording with masked credentials.
- Out of scope: real model answers, tool calls, TLS, and any dependency beyond `go.yaml.in/yaml/v3`.

## Timeline

| Date | Event                                                 |
| ---- | ----------------------------------------------------- |
| 2026 | Repository created from the factory utility template. |

## Effort metrics

Values are filled by the factory after measurement.

| Metric                  | Value               |
| ----------------------- | ------------------- |
| Tokens (input / output) | 3096491 / 197009    |
| Hours (human)           | pending measurement |
| Cost (USD)              | 0.9235              |
