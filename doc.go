// Package gollmfaultserver is a small, dependency-free Go library: A fake OpenAI-compatible server that is slow, cuts answers or fails on purpose, to test your client
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package gollmfaultserver
