package gollmfaultserver

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func say(w io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(w, format, args...)
	return err
}

func loadFile(path string) ([]Scenario, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(filepath.Base(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return LoadScenarios(f)
}

// Run is the llm-fault-server command. It parses args (without the program
// name), listens on the requested address, prints "listening on http://ADDR"
// to stdout and serves until ctx ends. It returns the process exit code: 0 on
// a clean stop, 1 on a runtime failure and 2 on a usage error.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("llm-fault-server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("scenarios", "", "path of the YAML scenarios file (required)")
	addr := fs.String("addr", "127.0.0.1:0", "address to listen on")
	seed := fs.Int64("seed", 0, "seed of the deterministic request ids")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		_ = say(stderr, "unexpected argument: %s\n", truncate(fs.Arg(0)))
		return 2
	}
	if *path == "" {
		_ = say(stderr, "the --scenarios flag is required\n")
		return 2
	}
	scenarios, err := loadFile(*path)
	if err != nil {
		_ = say(stderr, "cannot load scenarios: %s\n", truncate(err.Error()))
		return 1
	}
	srv, err := New(Options{Scenarios: scenarios, Seed: *seed})
	if err != nil {
		_ = say(stderr, "cannot start: %s\n", truncate(err.Error()))
		return 1
	}
	lc := net.ListenConfig{}
	ln, err := lc.Listen(ctx, "tcp", *addr)
	if err != nil {
		_ = say(stderr, "cannot listen: %s\n", truncate(err.Error()))
		return 1
	}
	if err := say(stdout, "listening on http://%s\n", ln.Addr()); err != nil {
		_ = ln.Close()
		return 1
	}
	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- hs.Serve(ln) }()
	select {
	case err := <-errCh:
		_ = say(stderr, "server stopped: %s\n", truncate(err.Error()))
		return 1
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := hs.Shutdown(shutdownCtx); err != nil {
		_ = hs.Close()
	}
	<-errCh
	return 0
}
