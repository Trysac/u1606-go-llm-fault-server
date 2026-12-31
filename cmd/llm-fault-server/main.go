// Command llm-fault-server runs a fake OpenAI-compatible server that fails on purpose.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := gollmfaultserver.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
