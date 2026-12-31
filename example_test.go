package gollmfaultserver_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	gollmfaultserver "github.com/Trysac/u1606-go-llm-fault-server"
)

func recoveryScenarios() []gollmfaultserver.Scenario {
	return []gollmfaultserver.Scenario{
		{Name: "limited", Kind: gollmfaultserver.KindRateLimit, RetryAfterS: 2},
		{Name: "cut", CutAfterEvents: 2, Answer: "hello from the fault server"},
		{Name: "fine", Answer: "hello from the fault server"},
	}
}

// recoverChat is a small application: it waits after a 429 and retries a cut stream.
func recoverChat(client *http.Client, baseURL string, sleep func(time.Duration), logf func(string, ...any)) (string, error) {
	for attempt := 1; attempt <= 5; attempt++ {
		res, err := send(client, baseURL, chatPayload(true))
		if err != nil {
			return "", err
		}
		if res.status == http.StatusTooManyRequests {
			secs, convErr := strconv.Atoi(res.header.Get("Retry-After"))
			if convErr != nil {
				secs = 1
			}
			logf("retry %d: rate limited, waiting %ds", attempt, secs)
			sleep(time.Duration(secs) * time.Second)
			continue
		}
		content, done := parseSSE(res.body)
		if res.readErr != nil || !done {
			logf("retry %d: stream cut, retrying", attempt)
			continue
		}
		return content, nil
	}
	return "", errors.New("gave up after 5 attempts")
}

func ExampleNew() {
	srv, err := gollmfaultserver.New(gollmfaultserver.Options{Scenarios: recoveryScenarios(), Seed: 1})
	if err != nil {
		fmt.Println(err)
		return
	}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	logf := func(format string, args ...any) { fmt.Println(fmt.Sprintf(format, args...)) }
	answer, err := recoverChat(ts.Client(), ts.URL, func(time.Duration) {}, logf)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("answer:", answer)
	// Output:
	// retry 1: rate limited, waiting 2s
	// retry 2: stream cut, retrying
	// answer: hello from the fault server
}

func TestExampleRecovers(t *testing.T) {
	srv, ts, _ := newServer(t, recoveryScenarios(), 1)
	var slept []time.Duration
	var logged int
	answer, err := recoverChat(ts.Client(), ts.URL, func(d time.Duration) { slept = append(slept, d) }, func(string, ...any) { logged++ })
	if err != nil {
		t.Fatalf("recoverChat: %v", err)
	}
	if answer != "hello from the fault server" {
		t.Fatalf("answer = %q", answer)
	}
	if len(slept) != 1 || slept[0] != 2*time.Second || logged != 2 {
		t.Fatalf("slept %v, logged %d", slept, logged)
	}
	reqs := srv.Requests()
	if len(reqs) != 3 || reqs[0].Scenario != "limited" || reqs[1].Scenario != "cut" || reqs[2].Scenario != "fine" {
		t.Fatalf("recorded %+v", reqs)
	}
}

func TestRecoverGivesUp(t *testing.T) {
	_, ts, _ := newServer(t, []gollmfaultserver.Scenario{{Name: "limited", Kind: gollmfaultserver.KindRateLimit, RetryAfterS: 1}}, 1)
	if _, err := recoverChat(ts.Client(), ts.URL, func(time.Duration) {}, func(string, ...any) {}); err == nil {
		t.Fatal("expected the application to give up")
	}
	if _, err := recoverChat(ts.Client(), "http://127.0.0.1:1", func(time.Duration) {}, func(string, ...any) {}); err == nil {
		t.Fatal("expected a connection error")
	}
}
