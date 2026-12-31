// Package logx builds the process logger: JSON lines on one writer, every
// line carrying the request ID of its context, and secret-named attributes
// replaced by "[REDACTED]" (REQ-064).
//
// Redaction is by attribute NAME. It is a safety net, not a licence to log
// secrets: callers must still never pass a secret value under an innocent name,
// and free-text messages are not inspected.
package logx

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"unicode"
)

// Redacted replaces the value of every secret-named attribute.
const Redacted = "[REDACTED]"

type ctxKey struct{}

// WithRequestID returns a context whose log lines carry id as "request_id".
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// RequestID returns the request ID stored by WithRequestID, or "".
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// New returns a JSON logger writing to w at the given level (debug, info, warn,
// error; anything else means info).
func New(w io.Writer, level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lv, ReplaceAttr: redact})
	return slog.New(requestIDHandler{h})
}

// requestIDHandler adds the context's request ID to every record.
type requestIDHandler struct{ slog.Handler }

func (h requestIDHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h requestIDHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return requestIDHandler{h.Handler.WithAttrs(a)}
}

func (h requestIDHandler) WithGroup(name string) slog.Handler {
	return requestIDHandler{h.Handler.WithGroup(name)}
}

// redact is the slog ReplaceAttr hook. It runs on leaf attributes only, with
// the names of the enclosing groups: a member of a group whose name is secret
// (slog.Group("token", ...), WithGroup("secret")) is redacted too, so the whole
// group's values are hidden while its keys stay visible.
func redact(groups []string, a slog.Attr) slog.Attr {
	secret := IsSecretName(a.Key)
	for _, g := range groups {
		if IsSecretName(g) {
			secret = true
		}
	}
	if secret {
		return slog.String(a.Key, Redacted)
	}
	return a
}

// secretWords are whole words of an attribute name that mark it as secret.
// "tokens" (a count, REQ-034) is deliberately not a secret word; "token" is.
var secretWords = map[string]bool{
	"token": true, "secret": true, "password": true, "passwd": true, "pwd": true,
	"authorization": true, "auth": true, "jwt": true, "sid": true, "otp": true,
	"cookie": true, "cookies": true, "session": true, "sessionid": true,
	"credential": true, "credentials": true, "key": true, "apikey": true,
	"dsn": true, "csrf": true, "bearer": true, "passphrase": true,
}

// secretSuffixes and compoundPrefixes catch names written without separators
// ("accesstoken", "secretkey", "privatekey"). A word matches only when it is a
// known prefix followed by a secret suffix, so "monkey" and "turkey" stay
// readable while an unknown compound such as "foobarkey" is NOT caught (the
// documented limit: use separators or camelCase).
var (
	secretSuffixes   = []string{"token", "secret", "password", "key"}
	compoundPrefixes = []string{
		"access", "refresh", "auth", "id", "session", "api", "private", "public",
		"master", "secret", "client", "bearer", "csrf", "signing", "encryption",
		"service", "admin", "app", "user", "license", "provider",
	}
)

func isSecretCompound(w string) bool {
	for _, suf := range secretSuffixes {
		rest, ok := strings.CutSuffix(w, suf)
		if !ok || rest == "" {
			continue
		}
		for _, p := range compoundPrefixes {
			if rest == p {
				return true
			}
		}
	}
	return false
}

// IsSecretName reports whether an attribute name denotes a secret. The name is
// split into words at underscores, hyphens, dots and camelCase boundaries, so
// "api_key", "Api-Key", "apiKey", "access_token" and "Set-Cookie" match while
// "prompt_tokens" and "monkey" do not. Separator-less compounds made of a known
// prefix plus token/secret/password/key ("accesstoken", "privatekey") match
// too. "database_url" is matched explicitly because it embeds a password.
func IsSecretName(name string) bool {
	words := splitWords(name)
	for i, w := range words {
		if secretWords[w] || isSecretCompound(w) {
			return true
		}
		if w == "database" && i+1 < len(words) && words[i+1] == "url" {
			return true
		}
	}
	return false
}

func splitWords(s string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && i > 0 && unicode.IsLower(rs[i-1]):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return words
}
