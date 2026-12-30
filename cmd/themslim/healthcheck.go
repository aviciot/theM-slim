package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

const healthcheckTimeout = 3 * time.Second

// healthcheckCmd probes GET /readyz on this host and exits 0 only on HTTP 200.
// It exists for the Docker HEALTHCHECK: the distroless image has no curl
// (plan §1). It reads only LISTEN_ADDR, so it needs no MASTER_KEY or database
// URL, and it never prints the response body.
func healthcheckCmd() *command {
	return &command{
		name:    "healthcheck",
		summary: "probe /readyz on this host; exit 0 if ready (for Docker)",
		run: func(ctx context.Context, env *environment, args []string) error {
			fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
			fs.SetOutput(env.stderr)
			addr := fs.String("addr", "", "host:port to probe (default: from LISTEN_ADDR, else :8080)")
			if err := fs.Parse(args); err != nil {
				return errUsage
			}
			target := *addr
			if target == "" {
				var err error
				target, err = probeAddr(os.Getenv("LISTEN_ADDR"))
				if err != nil {
					return err
				}
			}
			return probe(ctx, "http://"+target+"/readyz")
		},
	}
}

// probeAddr turns a listen address into one that can be dialled locally: an
// empty or unspecified host becomes 127.0.0.1. A malformed address is an error,
// not a silent fallback, so a misconfiguration fails the healthcheck.
func probeAddr(listen string) (string, error) {
	listen = strings.TrimSpace(listen)
	if listen == "" {
		listen = ":8080"
	}
	host, port, err := net.SplitHostPort(listen)
	if err != nil || port == "" {
		return "", fmt.Errorf("healthcheck: invalid LISTEN_ADDR %q (want host:port)", listen)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port), nil
}

func probe(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, healthcheckTimeout)
	defer cancel()
	// The target is the operator's own LISTEN_ADDR or -addr flag, not remote input.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil) //nolint:gosec // G704: local operator-supplied address
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	client := &http.Client{
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req) //nolint:gosec // G704: same local address
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: not ready (HTTP %d)", resp.StatusCode)
	}
	return nil
}
