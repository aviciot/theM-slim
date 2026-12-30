package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealthcheckExitsZeroOnlyWhenReady(t *testing.T) {
	ready := true
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/readyz" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"status":"ready"}`)
	}))
	defer ts.Close()
	addr := strings.TrimPrefix(ts.URL, "http://")

	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{"healthcheck", "-addr", addr}, &out, &errOut); err != nil {
		t.Fatalf("ready server: %v", err)
	}
	ready = false
	if err := run(context.Background(), []string{"healthcheck", "-addr", addr}, &out, &errOut); err == nil {
		t.Fatal("503 must be a failure")
	}
	ts.Close()
	if err := run(context.Background(), []string{"healthcheck", "-addr", addr}, &out, &errOut); err == nil {
		t.Fatal("connection refused must be a failure")
	}
}

func TestHealthcheckUsesListenAddrEnv(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer ts.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(ts.URL, "http://"))
	t.Setenv("LISTEN_ADDR", ":"+port) // unspecified host must be dialled as loopback
	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{"healthcheck"}, &out, &errOut); err != nil {
		t.Fatalf("healthcheck: %v", err)
	}
}

func TestProbeAddr(t *testing.T) {
	for in, want := range map[string]string{
		"":               "127.0.0.1:8080",
		":8080":          "127.0.0.1:8080",
		"0.0.0.0:9000":   "127.0.0.1:9000",
		"[::]:9000":      "127.0.0.1:9000",
		"10.0.0.5:8081":  "10.0.0.5:8081",
		"localhost:8082": "localhost:8082",
	} {
		got, err := probeAddr(in)
		if err != nil || got != want {
			t.Errorf("probeAddr(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"garbage", "host:", "1:2:3"} {
		if got, err := probeAddr(bad); err == nil {
			t.Errorf("probeAddr(%q) = %q, want an error", bad, got)
		}
	}
}

func TestHealthcheckMalformedListenAddrFails(t *testing.T) {
	t.Setenv("LISTEN_ADDR", "garbage")
	var out, errOut bytes.Buffer
	if err := run(context.Background(), []string{"healthcheck"}, &out, &errOut); err == nil {
		t.Fatal("malformed LISTEN_ADDR must fail the healthcheck")
	}
}

// TestServeUntilDoneShutsDownGracefully asserts cancelling the context lets an
// in-flight request finish, then the listener closes and the call returns nil.
func TestServeUntilDoneShutsDownGracefully(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, "done")
	})
	ctx, cancel := context.WithCancel(context.Background())
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	served := make(chan error, 1)
	go func() { served <- serveUntilDone(ctx, logger, ln, h) }()

	type result struct {
		body string
		err  error
	}
	res := make(chan result, 1)
	go func() {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+ln.Addr().String()+"/", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			res <- result{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		res <- result{body: string(b)}
	}()

	<-started
	cancel()
	if r := <-res; r.err != nil || r.body != "done" {
		t.Fatalf("in-flight request was cut: body=%q err=%v", r.body, r.err)
	}
	select {
	case err := <-served:
		if err != nil {
			t.Fatalf("serveUntilDone: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serveUntilDone did not return after cancel")
	}
	if c, err := (&net.Dialer{Timeout: time.Second}).DialContext(context.Background(), "tcp", ln.Addr().String()); err == nil {
		_ = c.Close()
		t.Error("listener still accepting after shutdown")
	}
}
