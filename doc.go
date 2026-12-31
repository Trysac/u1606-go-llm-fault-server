// Package gollmfaultserver is a fake OpenAI-compatible server that is slow,
// cuts answers or fails on purpose, so that the error handling of a client
// can be tested without a real provider.
//
// Build a [Server] with [New] from scenarios read by [LoadScenarios] (or built
// in code) and use it as an http.Handler, for example with httptest.NewServer.
// The same seed and the same requests always give byte-identical answers.
// [Run] is the entry point of the llm-fault-server command.
package gollmfaultserver
