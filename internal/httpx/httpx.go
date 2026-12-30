// Package httpx holds the HTTP plumbing shared by every handler: the mux with
// the operational endpoints (REQ-062) and the middleware chain (request ID,
// panic recovery, access log).
package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/aviciot/theM-slim/internal/logx"
)

// RequestIDHeader is set on every response.
const RequestIDHeader = "X-Request-ID"

// Pinger reports whether the database answers. *pgxpool.Pool satisfies it.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Options wires the server. Logger and Pinger are required.
type Options struct {
	Logger    *slog.Logger
	DB        Pinger
	Version   string
	BuildSHA  string
	PingLimit time.Duration // readiness probe timeout; default 2s
}

// Server is the handler tree. Later tasks mount more routes on Mux before
// calling Handler.
type Server struct {
	// Mux is the route table. Register routes before serving.
	Mux  *http.ServeMux
	opts Options
}

// New creates the server with /healthz, /readyz and /version registered.
func New(o Options) *Server {
	if o.PingLimit <= 0 {
		o.PingLimit = 2 * time.Second
	}
	s := &Server{Mux: http.NewServeMux(), opts: o}
	s.Mux.HandleFunc("GET /healthz", s.healthz)
	s.Mux.HandleFunc("GET /readyz", s.readyz)
	s.Mux.HandleFunc("GET /version", s.version)
	return s
}

// Handler returns the mux wrapped in the middleware chain. Order, outermost
// first: request ID, access log, panic recovery. Recovery sits inside the log
// so a panicking request is still logged, with status 500.
func (s *Server) Handler() http.Handler {
	return requestID(accessLog(s.opts.Logger, recoverPanic(s.opts.Logger, s.Mux)))
}

// healthz: the process is alive. It never touches the database, so a database
// outage does not make an orchestrator kill a healthy process.
func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "build_sha": s.opts.BuildSHA})
}

// readyz: the database answers. The body never carries the driver error, which
// can name hosts or users; the cause goes to the log.
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.opts.PingLimit)
	defer cancel()
	if err := s.opts.DB.Ping(ctx); err != nil {
		s.opts.Logger.WarnContext(r.Context(), "readiness check failed", "error", err.Error())
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) version(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": s.opts.Version, "build_sha": s.opts.BuildSHA})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// requestID gives every request a fresh random ID. A client-supplied
// X-Request-ID is ignored: accepting it would let a caller forge or inject
// content into log lines.
func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b [16]byte
		_, _ = rand.Read(b[:])
		id := hex.EncodeToString(b[:])
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(logx.WithRequestID(r.Context(), id)))
	})
}

// statusRecorder remembers the status code and forwards Flush, which streaming
// handlers need. Unwrap keeps http.ResponseController working.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// headersWritten reports whether the final status line has been committed.
func (s *statusRecorder) headersWritten() bool { return s.status != 0 }

// WriteHeader records the final status. 1xx informational codes (except 101)
// are forwarded but are not final, so they are not recorded.
func (s *statusRecorder) WriteHeader(code int) {
	if code >= 100 && code < 200 && code != http.StatusSwitchingProtocols {
		s.ResponseWriter.WriteHeader(code)
		return
	}
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(p)
}

func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// accessLog writes one line per request: method, path (never the query string,
// which may carry tokens), status and duration. Probe endpoints log at debug
// so a Docker healthcheck does not flood the log.
func accessLog(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		level := slog.LevelInfo
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			level = slog.LevelDebug
		}
		log.Log(r.Context(), level, "request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

// recoverPanic turns a handler panic into a 500 with a generic body. The panic
// value is not logged (it may contain request data); its type and the stack are.
func recoverPanic(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec, ok := w.(*statusRecorder)
		if !ok {
			rec = &statusRecorder{ResponseWriter: w}
			w = rec
		}
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler { //nolint:errorlint // sentinel panic value, compared by identity per net/http docs
				panic(v)
			}
			log.ErrorContext(r.Context(), "panic in handler",
				"panic_type", fmt.Sprintf("%T", v), "stack", string(debug.Stack()))
			// If the handler already committed headers, a JSON error body would be
			// appended to a half-written (possibly streaming) response, so only the
			// log line above is produced and the response ends as it is.
			if rec.headersWritten() {
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
		}()
		next.ServeHTTP(w, r)
	})
}
