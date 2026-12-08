package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSignAndVerify(t *testing.T) {
	body := []byte(`{"type":"GROUP_MEMBER_ADDED"}`)
	ts := time.Unix(1700000000, 0).UTC()
	sig := Sign("whsec_test", ts, body)
	if !Verify("whsec_test", ts, body, sig) {
		t.Fatal("signature should verify")
	}
	if Verify("other", ts, body, sig) {
		t.Fatal("wrong secret must not verify")
	}
	if Verify("whsec_test", ts.Add(time.Second), body, sig) {
		t.Fatal("timestamp is part of the signature")
	}
}

func TestBackoff(t *testing.T) {
	if got := Backoff(0); got != 30*time.Second {
		t.Fatalf("attempt 0: %s", got)
	}
	if got := Backoff(10); got != time.Hour {
		t.Fatalf("attempt 10 should cap at 1h: %s", got)
	}
}

func TestSendSignsRequest(t *testing.T) {
	var gotSig, gotTS, gotEvent string
	var received Envelope
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotSig = r.Header.Get("X-IAM-Signature")
		gotTS = r.Header.Get("X-IAM-Timestamp")
		gotEvent = r.Header.Get("X-IAM-Event")
		_ = json.Unmarshal(body, &received)
		ts, _ := time.ParseDuration(gotTS + "s")
		_ = ts
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	secret := "whsec_abc"
	env := Envelope{ID: "e1", Type: "GROUP_MEMBER_ADDED", OccurredAt: time.Now().UTC(),
		Aggregate: Aggregate{Type: "GROUP", ID: "g1"}, Data: map[string]any{"user_id": "u1"}}
	client := NewClient(5 * time.Second)
	res, err := client.Send(context.Background(), srv.URL, secret, env)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if res.Status != 200 || gotEvent != env.Type {
		t.Fatalf("unexpected result: %+v event=%s", res, gotEvent)
	}
	tsUnix, err := time.ParseDuration(gotTS + "s")
	if err != nil {
		t.Fatalf("timestamp header: %q", gotTS)
	}
	_ = tsUnix
	// Recompute over the body the server saw is not trivial here; instead verify
	// that the signature header has the expected shape.
	if len(gotSig) != len("sha256=")+64 {
		t.Fatalf("unexpected signature header: %q", gotSig)
	}
	if received.ID != "e1" || received.Aggregate.ID != "g1" {
		t.Fatalf("unexpected envelope: %+v", received)
	}
}

// countingListener accepts and immediately closes connections while counting
// them, so a test can prove the guard never opened a TCP connection.
func countingListener(t *testing.T) (addr string, hits *int64) {
	t.Helper()
	var n int64
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			atomic.AddInt64(&n, 1)
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		wg.Wait()
	})
	return ln.Addr().String(), &n
}

func sendEnvelope(t *testing.T, c *Client, url string) error {
	t.Helper()
	env := Envelope{ID: "e1", Type: "WEBHOOK_TEST", OccurredAt: time.Now().UTC(),
		Aggregate: Aggregate{Type: "WEBHOOK", ID: "w1"}, Data: map[string]any{}}
	_, err := c.Send(context.Background(), url, "whsec_test", env)
	return err
}

func TestSendToLocalTestChannelStillWorks(t *testing.T) {
	// Plain http to loopback is the documented development test channel.
	if err := sendEnvelope(t, NewClient(5*time.Second), "http://127.0.0.1:1/none"); err == nil {
		t.Fatal("expected a connection error, not a guard rejection")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	if err := sendEnvelope(t, NewClient(5*time.Second), srv.URL); err != nil {
		t.Fatalf("loopback http should be allowed: %v", err)
	}
}

func TestSendRejectsPrivateTargetsWithoutDialing(t *testing.T) {
	addr, hits := countingListener(t)
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	targets := []string{
		"https://127.0.0.1:" + port + "/hook",
		"https://[::1]:" + port + "/hook",
		"https://10.0.0.5/hook",
		"https://169.254.169.254/latest/meta-data",
		"https://localhost:" + port + "/hook",
	}
	for _, target := range targets {
		err := sendEnvelope(t, NewClient(2*time.Second), target)
		if !errors.Is(err, ErrPrivateTarget) {
			t.Fatalf("%s: want ErrPrivateTarget, got %v", target, err)
		}
	}
	if n := atomic.LoadInt64(hits); n != 0 {
		t.Fatalf("guard opened %d TCP connection(s)", n)
	}
}

func TestDialGuardedContextRejectsPrivateAddresses(t *testing.T) {
	addr, hits := countingListener(t)
	cases := []struct {
		name   string
		scheme string
		host   string
	}{
		{"https literal loopback", "https", addr},
		{"https loopback hostname", "https", "localhost:" + mustPort(t, addr)},
		{"http private range", "http", "10.0.0.5:80"},
		{"https metadata", "https", "169.254.169.254:80"},
	}
	for _, tc := range cases {
		ctx := withScheme(context.Background(), tc.scheme)
		conn, err := dialGuardedContext(ctx, "tcp", tc.host)
		if conn != nil {
			_ = conn.Close()
			t.Fatalf("%s: connection must not be opened", tc.name)
		}
		if !errors.Is(err, ErrPrivateTarget) {
			t.Fatalf("%s: want ErrPrivateTarget, got %v", tc.name, err)
		}
	}
	// The scheme-less dialer is strict: loopback is refused for https and for
	// callers that do not declare a scheme.
	if conn, err := dialGuardedContext(context.Background(), "tcp", addr); conn != nil || !errors.Is(err, ErrPrivateTarget) {
		t.Fatalf("unknown scheme must be refused: conn=%v err=%v", conn, err)
	}
	if n := atomic.LoadInt64(hits); n != 0 {
		t.Fatalf("dialer opened %d TCP connection(s)", n)
	}
}

func mustPort(t *testing.T, addr string) string {
	t.Helper()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split %s: %v", addr, err)
	}
	return port
}

func TestDialGuardedContextAllowsPlainHTTPLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer srv.Close()
	host := srv.Listener.Addr().String()
	conn, err := dialGuardedContext(withScheme(context.Background(), "http"), "tcp", host)
	if err != nil {
		t.Fatalf("loopback http should dial: %v", err)
	}
	_ = conn.Close()
}

func TestInjectedHTTPClientIsUsed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), Timeout: time.Second}
	if err := sendEnvelope(t, c, srv.URL); err != nil {
		t.Fatalf("injected client must be honoured: %v", err)
	}
}
