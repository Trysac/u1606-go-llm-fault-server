package gollmfaultserver_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("closed")
}

const runDoc = "scenarios:\n  - name: first\n    answer: from the command\n"

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "scenarios.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

func getURL(t *testing.T, url string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	data, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return resp.StatusCode, string(data)
}

func TestRunServesUntilCancelled(t *testing.T) {
	path := writeFile(t, runDoc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out, errOut := &syncBuffer{}, &syncBuffer{}
	codeCh := make(chan int, 1)
	go func() {
		codeCh <- gollmfaultserver.Run(ctx, []string{"--scenarios", path, "--addr", "127.0.0.1:0", "--seed", "5"}, out, errOut)
	}()
	var base string
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if line, ok := strings.CutSuffix(out.String(), "\n"); ok {
			base = strings.TrimPrefix(line, "listening on ")
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.HasPrefix(base, "http://127.0.0.1:") {
		t.Fatalf("address not printed: %q, stderr %q", out.String(), errOut.String())
	}
	if status, body := getURL(t, base+"/v1/models"); status != 200 || !strings.Contains(body, "fault-model") {
		t.Fatalf("models: %d %s", status, body)
	}
	res, err := send(http.DefaultClient, base, chatPayload(false))
	if err != nil || contentOf(t, res, false) != "from the command" {
		t.Fatalf("chat: %v %+v", err, res)
	}
	cancel()
	select {
	case code := <-codeCh:
		if code != 0 {
			t.Fatalf("exit code %d, stderr %q", code, errOut.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestRunFailures(t *testing.T) {
	good := writeFile(t, runDoc)
	bad := writeFile(t, "scenarios: []\n")
	missing := filepath.Join(t.TempDir(), "missing.yaml")
	missingDir := filepath.Join(t.TempDir(), "no-such-dir", "x.yaml")
	tests := []struct {
		name   string
		args   []string
		stdout io.Writer
		want   int
		msg    string
	}{
		{"no flags", nil, io.Discard, 2, "--scenarios"},
		{"unknown flag", []string{"--bogus"}, io.Discard, 2, "bogus"},
		{"help", []string{"-h"}, io.Discard, 0, "scenarios"},
		{"extra argument", []string{"--scenarios", good, "extra"}, io.Discard, 2, "unexpected"},
		{"missing file", []string{"--scenarios", missing}, io.Discard, 1, "cannot load"},
		{"missing directory", []string{"--scenarios", missingDir}, io.Discard, 1, "cannot load"},
		{"invalid file", []string{"--scenarios", bad}, io.Discard, 1, "cannot load"},
		{"bad address", []string{"--scenarios", good, "--addr", "127.0.0.1:notaport"}, io.Discard, 1, "cannot listen"},
		{"stdout fails", []string{"--scenarios", good}, failingWriter{}, 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errOut := &syncBuffer{}
			if code := gollmfaultserver.Run(context.Background(), tt.args, tt.stdout, errOut); code != tt.want {
				t.Fatalf("exit code %d, want %d, stderr %q", code, tt.want, errOut.String())
			}
			if !strings.Contains(errOut.String(), tt.msg) {
				t.Fatalf("stderr %q does not contain %q", errOut.String(), tt.msg)
			}
		})
	}
}
