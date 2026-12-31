package gollmfaultserver_test

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server"
)

func buildCommand(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "llm-fault-server")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	out, err := exec.Command("go", "build", "-o", bin, "./cmd/llm-fault-server").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func TestCommandRunsAsAProcess(t *testing.T) {
	bin := buildCommand(t)
	path := writeFile(t, runDoc)
	cmd := exec.CommandContext(context.Background(), bin, "--scenarios", path, "--addr", "127.0.0.1:0", "--seed", "7")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("reading the address: %v", err)
	}
	base, ok := strings.CutPrefix(strings.TrimSpace(line), "listening on ")
	if !ok || !strings.HasPrefix(base, "http://127.0.0.1:") {
		t.Fatalf("unexpected first line %q", line)
	}
	if status, body := getURL(t, base+"/v1/models"); status != 200 || !strings.Contains(body, "fault-model") {
		t.Fatalf("models: %d %s", status, body)
	}
	if runtime.GOOS == "windows" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("signal: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the command did not exit cleanly: %v", err)
	}
}

func TestCommandUsageError(t *testing.T) {
	bin := buildCommand(t)
	var stderr strings.Builder
	cmd := exec.CommandContext(context.Background(), bin)
	cmd.Stderr = &stderr
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	select {
	case err := <-done:
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
			t.Fatalf("error = %v, want exit code 2", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the command did not exit")
	}
	if !strings.Contains(stderr.String(), "--scenarios") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if _, err := gollmfaultserver.LoadScenarios(strings.NewReader(runDoc)); err != nil {
		t.Fatalf("fixture is invalid: %v", err)
	}
}
