package gollmfaultserver_test

import (
	"context"
	"errors"
	"testing"
	"time"

	gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server"
)

func TestRealClock(t *testing.T) {
	var c gollmfaultserver.Clock = gollmfaultserver.RealClock{}
	if c.Now().IsZero() {
		t.Fatal("Now returned the zero time")
	}
	if err := c.Sleep(context.Background(), 0); err != nil {
		t.Fatalf("Sleep(0): %v", err)
	}
	if err := c.Sleep(context.Background(), time.Millisecond); err != nil {
		t.Fatalf("Sleep(1ms): %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Sleep(cancelled, time.Millisecond); !errors.Is(err, context.Canceled) {
		t.Fatalf("Sleep on a cancelled context = %v", err)
	}
	ctx, cancel2 := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel2()
	if err := c.Sleep(ctx, time.Minute); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Sleep interrupted = %v", err)
	}
}

func TestFakeClock(t *testing.T) {
	start := time.Unix(100, 0)
	c := gollmfaultserver.NewFakeClock(start)
	if err := c.Sleep(context.Background(), 3*time.Second); err != nil {
		t.Fatalf("Sleep: %v", err)
	}
	if err := c.Sleep(context.Background(), -time.Second); err != nil {
		t.Fatalf("negative Sleep: %v", err)
	}
	if c.Elapsed() != 3*time.Second {
		t.Fatalf("Elapsed = %v, want 3s", c.Elapsed())
	}
	if !c.Now().Equal(start.Add(3 * time.Second)) {
		t.Fatalf("Now = %v", c.Now())
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Sleep(cancelled, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("Sleep on a cancelled context = %v", err)
	}
	if c.Elapsed() != 3*time.Second {
		t.Fatalf("cancelled Sleep changed Elapsed: %v", c.Elapsed())
	}
}
