# Plan 001 — Core gateway

- Status: **approved** (PR #7 merged 2026-12-30)
- Spec: `specs/001-core-gateway/spec.md` (REQ-001 … REQ-071)
- ADRs used: 0002 (Go + Postgres, one service), 0004 (React UI embedded)
- ADRs proposed with this plan: **0005** libraries and codegen (`docs/decisions/0005-libraries-and-codegen.md`), **0006** gateway security design (`0006-gateway-security-design.md`), **0007** legacy UI ports (`0007-legacy-ui-ports.md`)
- Author: architect agent, 2026-12-30. Revision 2: the reviewer's 11 findings are applied, and useful parts of a parallel draft are folded in.
- Nothing here was run. Every library, tool, image and action version is **UNKNOWN (verify before use)**; there was no internet access during planning.

---

## 0. Before implementation starts (governance)

This is a new application. Before T001, the owner confirms these items are in place or accepted.

| Area | What | Where / who |
|---|---|---|
| Deployment platform | One Linux server with Docker Compose (ADR-0002); TLS via a reverse proxy the owner runs | install guide (T035) |
| Observability | `/healthz`, `/readyz`, Prometheus metrics, JSON logs, external uptime check | REQ-062…065 |
| SDLC | **Branch protection on `main`**: required checks `go`, `go-integration`, `web`, `secret-scan`, `req-coverage`, `e2e`; PR review; no direct push | owner, GitHub settings (after T017) |
| Dependency upkeep | **Dependabot** for `gomod`, `npm`, `github-actions`, `docker` (config file only) | T002 |
| Secrets | **`MASTER_KEY` backup procedure** (offline copy; losing it makes provider keys unrecoverable); no secrets in the repo (gitleaks) | T031 prints the reminder, T035 documents it |
| Maintenance | A **named maintenance/security owner** for upgrades (Go, Node, Postgres images) and govulncheck / npm audit findings | **OWNER DECISION M** (§14b) |
| Dev shell | `make` and bash scripts need a POSIX shell. The owner develops on Windows: **Git Bash or WSL2 — UNKNOWN**. CI is Linux | owner |

---

## 1. Architecture in one picture

```
            client app (OpenAI SDK)                  admin browser
                     |  Bearer tms_...                      |  cookie + X-CSRF-Token + Origin
                     v                                      v
  reverse proxy (TLS) ──► :8080  themslim serve (one Go binary, non-root container)
         ├─ /v1/*          gateway   (client bearer token only)
         ├─ /api/admin/*   admin API (session cookie; CSRF + Origin on every mutation)
         ├─ /healthz /readyz /version
         └─ /*             embedded React SPA (index.html fallback, security headers)
  :9090 (not published) /metrics
         │                                   │
         v                                   v
     PostgreSQL (migrations embedded,     netguard client (SSRF-safe) ──► providers
     run at startup)
```

| Command | Purpose | REQ |
|---|---|---|
| `themslim serve` | run migrations, then serve | REQ-061 |
| `themslim admin init` | create the one admin if none exists; print a random password once to stdout (never to logs); no-op if it exists | REQ-040, REQ-060 |
| `themslim admin reset-password` | new random password, printed once; ends all sessions | REQ-042 |
| `themslim healthcheck` | GET `/readyz` on localhost; exit 0/1 (Docker HEALTHCHECK; distroless has no curl) | REQ-066 |

---

## 2. Go package layout

```
cmd/themslim/                main.go: subcommand dispatch and wiring only
internal/config/             env parsing + validation (MASTER_KEY, limits, TRUSTED_PROXIES, PUBLIC_URL)
internal/version/            Version, BuildSHA (set by -ldflags)
internal/keys/               HKDF subkeys from MASTER_KEY: "provider-keys v1", "csrf v1"
internal/db/                 pgx pool, goose runner, embed of migrations/
internal/db/migrations/      00001_init.sql, 00002_admin.sql, 00003_providers_models.sql, 00004_clients.sql
internal/secretbox/          AES-256-GCM seal/open (provider keys)
internal/password/           argon2id hash/verify (PHC string), random password, hash semaphore
internal/store/              hand-written SQL: admin.go, sessions.go, providers.go, models.go, clients.go
internal/clienttoken/        tms_ token generation, hash, prefix
internal/httpx/              middleware: request ID, recover, security headers, trusted-proxy real IP/proto, no-store
internal/logx/               slog JSON handler with redaction of secret-named attrs
internal/metrics/            Prometheus registry + separate listener
internal/adminauth/          sessions, cookie, CSRF (HMAC) + Origin check, login lockout (in memory)
internal/adminapi/           gen.go (generated) + server.go + one file per resource (stubs first, T006)
internal/netguard/           URL rules, SSRF-safe dialer (injectable resolver/dialer), no-proxy no-redirect client, header allow-list
internal/gateway/            /v1: server.go, auth.go, errors.go, validate.go, chat.go, stream.go, redact.go, log.go
internal/openai/             hand-written OpenAI wire types (request, response, chunk, error)
internal/providers/          Adapter interface + registry (fail closed) + Probe (REQ-027)
internal/providers/openaicompat/  adapter.go (sync), stream.go
internal/providers/anthropic/     adapter.go (sync), stream.go
internal/providers/mock/          adapter.go, stream.go
internal/web/                go:embed all:dist, SPA handler (dist/.gitkeep committed)
internal/testutil/testdb/    real Postgres per test (template DB); REQUIRE_DB=1 makes a missing DB a failure
api/openapi.yaml             single API source (admin API + gateway + health)
web/                         Vite + React + TS app (src/api/schema.d.ts generated); web/e2e/ Playwright
test/fakeupstream/           fake OpenAI-compatible + Anthropic handlers; cmd/ serves them for Docker E2E (not in prod image)
test/integration/            cross-package integration tests (build tag `integration`)
deploy/                      Dockerfile, docker-compose.yml, docker-compose.test.yml (CI overlay)
install.sh, scripts/smoke.sh, scripts/sdk_check.py, scripts/req-coverage.sh, scripts/doccheck.sh
specs/001-core-gateway/req-uncovered.txt   shrinking allow-list for the coverage gate (§9)
Makefile, .nvmrc, .gitleaks.toml, .github/dependabot.yml
```

Rules: `internal/` only; no package imports `cmd/`; `providers/*` never import `gateway`.

---

## 3. Request flow — `POST /v1/chat/completions`

| # | Step | Failure → status / code | REQ |
|---|---|---|---|
| 1 | Request ID; `http.MaxBytesReader(2 MB)` | 413 `request_too_large` | REQ-013 |
| 2 | Auth: only `Authorization: Bearer tms_…`; cookies ignored. SHA-256 → `SELECT … FROM clients WHERE token_hash=$1 AND revoked_at IS NULL` (unique index). No cache in feature 1, so revocation is immediate. | missing/invalid/revoked 401 `invalid_api_key`; DB error **503** | REQ-012, 031, 032, 011 |
| 3 | `gateway.Validate(raw)`: decode to `map[string]json.RawMessage`; any key outside the allow-list → 400 `unsupported_parameter` (names the field). `messages[].content` is a string or an array of `{"type":"text"}` parts; roles `system/user/assistant`; `n` absent or 1; `stream_options` only `include_usage`. | 400 `unsupported_parameter` / `invalid_request` | REQ-001, 002 |
| 4 | Route: `SELECT … FROM models m JOIN providers p … WHERE m.name=$1 AND m.enabled`. Never by prefix. | unknown/disabled 404 `model_not_found`; DB error 503 | REQ-006 |
| 5 | `providers.New(p)`: unknown type, key decrypt failure, mock while `ENABLE_MOCK_PROVIDER=false`, stored URL invalid → **503**, nothing forwarded | 503 `service_unavailable` | REQ-011, 022, 025 |
| 6 | The adapter builds a **new** upstream request from the validated struct (`model` = upstream ID) and sends it through the netguard client (§3.1). Context = the client request context (disconnect cancels it) + 10 min total; first-byte timer 120 s. | timeout 504 `upstream_timeout`; netguard block **502 `upstream_blocked`**; redirect 502 `upstream_error` | REQ-014, 016, 025, 026 |
| 7a | Non-stream: read ≤ 10 MB (+1 byte to detect overflow); translate to an OpenAI response; **`model` = client-facing name** | 502 `upstream_response_too_large` | REQ-015 |
| 7b | Stream: SSE writer (`text/event-stream`, flush per event, `X-Accel-Buffering: no`); line reader capped at 1 MB/event; idle timer 60 s; translate to OpenAI chunks (`model` = client-facing name); always a final usage chunk (`choices: []`), then `data: [DONE]`. OpenAI-compatible upstream: force `stream_options.include_usage=true`. Anthropic: usage from `message_start` + `message_delta`. | mid-stream failure / cap / idle → one OpenAI error event, close **without** `[DONE]` | REQ-003, 004, 005, 014, 015, 021c/e |
| 8 | Every upstream-derived message (non-2xx body, stream error event, provider test result) passes **`gateway.RedactUpstream(msg, key)`** (§3.2). Adapters never format client-facing errors themselves. | 502 `upstream_error` (upstream 429: see OWNER DECISION 5) | REQ-009, 010 |
| 9 | One JSON log line (request_id, client_id, model, provider, status, latency_ms, tokens when known, error **code** only — never raw upstream text); metrics with the model label from the table, else `unknown` | — | REQ-034, 063, 064 |

Error writer: `openai.WriteError(w, status, type, code, msg)` → `{"error":{"message","type","code"}}` (REQ-008). The status table in `gateway/errors.go` has one row per typed error, including `BlockedError → 502 upstream_blocked`. `TestREQ009_StatusMappingTable` covers every row.

`GET /v1/models`: same auth; enabled models ordered by name, in OpenAI list format (REQ-007).

**Adapter interface** (`internal/providers`):
```go
type Adapter interface {
    Chat(ctx context.Context, req *openai.ChatRequest, upstreamModel string) (*openai.ChatResponse, error)
    Stream(ctx context.Context, req *openai.ChatRequest, upstreamModel string, out ChunkSink) (openai.Usage, error)
}
func Probe(ctx context.Context, a Adapter, upstreamModel string) error // REQ-027: one tiny Chat call
```
Adapters return typed errors (`UpstreamStatusError{Status, RawBody}`, `TimeoutError`, `TooLargeError`, `BlockedError`). The gateway maps and redacts them. T020 creates stub `adapter.go` files for `openaicompat` and `anthropic` (they return `ErrNotImplemented` → 503), so the registry never changes again and the adapter tasks own disjoint files.

**Mock adapter** (REQ-022): no network; fixed text and token counts. Behaviour is keyed on the model's **upstream model ID**: `mock-500`, `mock-429` (→ 502, OWNER DECISION 5), `mock-timeout` (immediate simulated timeout → 504), `mock-slow-stream` (one chunk every `MOCK_SLOW_STREAM_DELAY`, default 1 s).

**Test seam (no weakening of production):** `netguard` takes an injectable resolver and dialer. Integration tests resolve `api.fake.test` to a public TEST-NET address (`203.0.113.x`) and dial the loopback `httptest` listener. The IP check still runs on the resolved address. Production wiring in `cmd/` always uses the real resolver and dialer; there is no env var or flag that allows loopback. `TestREQ025c_ProductionClientBlocksLoopback` proves this.

### 3.1 netguard (SSRF) rules — REQ-025, REQ-026 (ADR-0006)

| Rule | Detail |
|---|---|
| Proxy | `Transport.Proxy = nil`; `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY` are ignored for upstream calls |
| Redirects | `CheckRedirect` returns an error → 502 (REQ-025e) |
| Dial-time check | `net.Dialer.Control` checks the **resolved** IP of every connection (REQ-025b) |
| Always blocked | `0.0.0.0/8`, `127.0.0.0/8`, `169.254.0.0/16` (incl. `169.254.169.254`), `224.0.0.0/4`, `255.255.255.255`, `::`, `::1`, `fe80::/10`, `ff00::/8`, IPv4-mapped IPv6 (`::ffff:0:0/96`, unmapped first, then checked) (REQ-025c) |
| Allowed only with "allow local network" | RFC 1918, `fc00::/7`, **CGNAT `100.64.0.0/10`** (decision: treated as local) (REQ-025d) |
| `http` scheme | allowed only when "allow local network" is on **and** the dial-time resolved IP is in an allowed-local range; `http` to a public IP is blocked at dial (REQ-025a/d) |
| Save-time check | create, update and test validate the scheme and literal-IP rules; DNS is re-checked at every dial |
| Headers | the request is built from scratch: `Content-Type`, `Accept`, provider auth header, `anthropic-version` (Anthropic), a fixed `User-Agent`. Never the client's `Authorization`, cookies or `X-Forwarded-*` (REQ-026) |
| Block status | every netguard block → **502 `upstream_blocked`**, a row in the REQ-009 table test |

### 3.2 Upstream message redaction — REQ-010 (ADR-0006)

`gateway.RedactUpstream(msg, providerKey)` is one central function:
1. replace every occurrence of the exact key;
2. replace any substring of the key of **6 or more** characters (sliding windows over the key, longest match first);
3. replace pattern matches `sk-[A-Za-z0-9_-]{6,}` and `sk-ant-[A-Za-z0-9_-]{6,}` (keys of other providers echoed back);
4. truncate to 1 KB (UTF-8 safe).

The replacement text is `[REDACTED]`. Raw upstream text is never logged (`TestREQ064_RawUpstreamErrorNotLogged`).

---

## 4. Data model (migrations embedded, goose)

| Table | Key columns | Notes |
|---|---|---|
| `admin_user` (00002) | `id smallint PK CHECK (id=1)`, `username text NOT NULL` (`admin`), `password_hash text` (argon2id PHC), `password_changed_at`, `created_at` | a single row (REQ-040) |
| `admin_session` (00002) | `id_hash bytea PK` (SHA-256 of 32 random bytes), `created_at`, `last_seen_at`, `expires_at` (created + 12 h); index on `expires_at` | idle 30 min via `last_seen_at`; logout and password change = `DELETE`; expired rows purged every 10 min and at login. **No CSRF column** (CSRF is derived, §6) (REQ-041, 043) |
| `providers` (00003) | `id uuid PK DEFAULT gen_random_uuid()`, `name text UNIQUE`, `type text CHECK (type IN ('openai_compatible','anthropic','mock'))`, `base_url text NULL`, `api_key_ct bytea NULL` (version‖nonce‖ciphertext), `api_key_last4 text`, `allow_local_network bool DEFAULT false`, timestamps | AAD = provider `id`; the code still fails closed on an unknown type (REQ-011, 023, 024) |
| `models` (00003) | `id uuid PK`, `name text UNIQUE NOT NULL`, `provider_id uuid REFERENCES providers ON DELETE RESTRICT`, `upstream_model text NOT NULL`, `enabled bool DEFAULT true`, timestamps | RESTRICT → 409 (REQ-028, 052) |
| `clients` (00004) | `id uuid PK`, `name text NOT NULL`, `token_hash bytea UNIQUE NOT NULL`, `token_prefix text NOT NULL` (first 8 chars), `created_at`, `revoked_at timestamptz NULL` | indexed exact match; no delete in normal installs (REQ-030, 031; OWNER DECISION S) |

- Migration numbers are pre-assigned. **Goose runs in strict order (no out-of-order).** Tasks that add migrations merge in migration-number order (T012 `00003` before T013 `00004`). CI always uses a fresh database. A dev DB that sees a gap is reset with `make db-reset`.
- Token: `tms_` + base62(32 bytes from `crypto/rand`), about 47 chars (REQ-031).
- Login lockout counters live in memory (ADR-0002, one instance; reset on restart is accepted). Bounded map with periodic cleanup.

---

## 5. Configuration (env vars)

| Var | Default | Notes |
|---|---|---|
| `DATABASE_URL` | — (required) | compose builds it from `POSTGRES_PASSWORD` |
| `POSTGRES_PASSWORD` | — | generated by `install.sh` (compose only) |
| `MASTER_KEY` | — (required) | base64 (std) of exactly 32 bytes; startup fails otherwise (REQ-023). HKDF subkeys for provider keys and CSRF |
| `PUBLIC_URL` | empty → the request's own scheme + host | Origin check and connect snippets. `install.sh` always sets it (default `http://<host>:<port>`) |
| `LISTEN_ADDR` / `METRICS_ADDR` | `:8080` / `:9090` | compose does not publish the metrics port (REQ-063) |
| `TRUSTED_PROXIES` | empty | CIDR list; empty = trust no forwarded headers (REQ-047). **Behind a proxy it must be set**, or every client shares the proxy's IP and one lockout (REQ-044) locks out everyone. A warning is logged when `X-Forwarded-For` arrives from an untrusted address |
| `ENABLE_MOCK_PROVIDER` | `false` | REQ-022 |
| `LOG_LEVEL` | `info` | |
| `MAX_REQUEST_BODY_BYTES` | `2097152` | REQ-013 |
| `UPSTREAM_FIRST_BYTE_TIMEOUT` | `120s` | REQ-014 |
| `STREAM_IDLE_TIMEOUT` / `STREAM_MAX_DURATION` | `60s` / `10m` | REQ-014 |
| `UPSTREAM_MAX_BODY_BYTES` / `UPSTREAM_MAX_EVENT_BYTES` | `10485760` / `1048576` | REQ-015 |
| `ANTHROPIC_DEFAULT_MAX_TOKENS` | **`4096`** | REQ-021b |
| `SESSION_IDLE_TIMEOUT` / `SESSION_MAX_AGE` | `30m` / `12h` | REQ-043 |
| `MOCK_SLOW_STREAM_DELAY` | `1s` | REQ-022 |

`http.Server`: `ReadHeaderTimeout` set; `WriteTimeout` 0 (streams last up to 10 min); per-request deadlines via `http.ResponseController`. Build: `-ldflags "-X …/version.Version=… -X …/version.BuildSHA=…"`, Docker build arg `BUILD_SHA`.

---

## 6. Admin API and security (exact paths fixed in `api/openapi.yaml`, T006; ADR-0006)

| Path | Notes |
|---|---|
| `POST /api/admin/login` | Origin check; no CSRF (no session yet) |
| `POST /api/admin/logout` | **a mutation: session + CSRF + Origin** |
| `GET /api/admin/session` | returns `csrf_token` |
| `POST /api/admin/password` | min 12 chars; deletes all other sessions |
| `GET/POST /api/admin/providers`, `PATCH/DELETE /api/admin/providers/{id}`, `POST /api/admin/providers/{id}/test` | key write-only; only `api_key_last4` is returned |
| `GET/POST /api/admin/models`, `PATCH/DELETE /api/admin/models/{id}` | |
| `GET/POST /api/admin/clients`, `PATCH /api/admin/clients/{id}` (rename), `POST /api/admin/clients/{id}/revoke` | POST returns the token once |
| `GET /api/admin/server-info` | `public_url`, version, `mock_enabled`, `insecure_http` (REQ-047 banner) |

- **CSRF (REQ-045):** `csrf_token = base64url(HMAC-SHA256(K_csrf, session_id))`, with `K_csrf = HKDF(MASTER_KEY, "csrf v1")`. It is not stored; it is recomputed and compared with `hmac.Equal` (constant time). Every non-GET/HEAD admin route, **logout included**, needs a valid session, `X-CSRF-Token`, and an `Origin` equal to `PUBLIC_URL`'s origin (or, when `PUBLIC_URL` is empty, the request's own scheme + host, with the scheme taken via trusted proxies). **Missing `Origin` → 403.** Login checks the Origin only.
- A `tms_` bearer token on `/api/admin/*` → 401; it is never accepted as admin auth. `/v1/*` reads only the bearer token (REQ-012).
- All `/api/admin/*` responses: `Cache-Control: no-store` (REQ-033).
- Session cookie `themslim_session`: `HttpOnly`, `SameSite=Strict`, `Path=/`, `Secure` when the request is HTTPS (direct TLS, or `X-Forwarded-Proto: https` from a `TRUSTED_PROXIES` address) (REQ-043, 047).
- Lockout: 5 failures within 5 min per (IP, username) → locked for 1 min → `429` (REQ-044). The IP is the real client IP from trusted-proxy resolution.
- argon2id: memory 64 MiB, time 3, threads 2 (UNKNOWN: tune to the container limit). A semaphore allows 2 concurrent hashes.
- UI responses (T017): CSP `default-src 'self'; frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`; **HSTS only when HTTPS is detected by T014's trusted-proxy logic** (REQ-046).

---

## 7. OpenAPI as the single source; UI embedding

| Artifact | Generated by | Where | Drift check |
|---|---|---|---|
| Go types + strict server interface (`/api/admin/*`, ops) | oapi-codegen (std-http, strict) | `internal/adminapi/gen.go` | `make lint` → `make generate-check` (regenerate + `git diff --exit-code`) |
| TS types | openapi-typescript | `web/src/api/schema.d.ts` | `web` job regenerates + `git diff --exit-code` |
| TS client | openapi-fetch + a ~40-line wrapper (`credentials: 'same-origin'`, `X-CSRF-Token`) | `web/src/api/client.ts` | — |
| API reference | `@redocly/cli build-docs` (**dev-only**, never in the image); `redocly lint` in CI | `docs/api/index.html` | T035 |
| `/v1/*` handlers and types | **hand-written** in `internal/gateway` + `internal/openai` (strict unknown-field rejection and SSE do not fit codegen) | — | contract tests validate real responses against `openapi.yaml` (kin-openapi) |

- T006 commits `adminapi/server.go` (all wiring) and 501 stubs `auth.go`, `password.go`, `providers.go`, `providers_test_endpoint.go`, `models.go`, `clients.go`. Each later task owns exactly one of these files.
- Rule: the UI never declares an API type by hand and never calls `fetch` directly. ESLint `no-restricted-globals` / `no-restricted-imports` allows `fetch` only in `web/src/api/client.ts` (REQ-055).
- UI build: Vite `outDir: ../internal/web/dist` → `//go:embed all:dist`. A path not under `/api/`, `/v1/`, `/healthz`, `/readyz`, `/version` gets the exact file if present (hashed assets `immutable`), else `index.html` (`no-cache`). Node is needed at build time only. Dev: `vite dev` proxies `/api` and `/v1` to `localhost:8080`.

---

## 8. Libraries (details and rejected options in ADR-0005; all versions UNKNOWN)

| Area | Choice | Why (one line) |
|---|---|---|
| Go | latest stable (≥ 1.22; UNKNOWN) | owner's language (ADR-0002) |
| HTTP router | stdlib `net/http.ServeMux` | method + path patterns built in |
| Postgres driver | `jackc/pgx/v5` (pgxpool) | de-facto standard |
| Queries | hand-written SQL in `internal/store` | 5 tables; integration tests catch SQL errors |
| Migrations | `pressly/goose/v3` with `embed.FS`, strict order | library use at startup, SQL files |
| Password hash | `golang.org/x/crypto/argon2` | Go-team maintained |
| Key derivation | `golang.org/x/crypto/hkdf` (or stdlib `crypto/hkdf` if Go ≥ 1.24 — UNKNOWN) | separate subkeys from one `MASTER_KEY` |
| Encryption / HMAC | stdlib AES-256-GCM, `crypto/hmac` | no dependency |
| Logging / CLI | stdlib `log/slog` JSON, `flag` | enough for this size |
| Metrics | `prometheus/client_golang` | REQ-063 |
| OpenAPI Go | `oapi-codegen/v2` (std-http, strict) | server interface + types for the stdlib mux |
| Contract tests | `getkin/kin-openapi` | validates responses against the spec |
| Go tests | stdlib `testing` + `httptest`; real Postgres via `TEST_DATABASE_URL`, `REQUIRE_DB=1` in CI | no DB mocks (legacy lesson); no testcontainers |
| Go lint / vulns | `golangci-lint`; `govulncheck` | one lint config; known-CVE check |
| UI | Vite + React + TypeScript; `react-router`; Tailwind v4 (`@tailwindcss/vite`) | ADR-0004; the legacy look is Tailwind |
| TS codegen | `openapi-typescript` + `openapi-fetch` | types only + a tiny client |
| UI tests | Vitest + Testing Library + user-event + jsdom | Vite-native |
| TS lint / audit | ESLint 9 + `typescript-eslint` + `react-hooks`; `tsc --noEmit`; `npm audit --omit=dev` | standard |
| Browser test | `@playwright/test` (Chromium only), dev-only | only way to prove the built app works under the real CSP |
| Secret scan | `gitleaks` CLI (pinned), full history; `.gitleaks.toml` allows only `testdata/` fakes | the action needs a licence for org repos |
| Shell lint | `shellcheck` | `install.sh` and `smoke.sh` are security-relevant |
| E2E | bash `smoke.sh` (curl + jq) + `sdk_check.py` (official `openai` Python SDK, pinned) | REQ-071, Acceptance 3 |
| API reference | `@redocly/cli` (dev-only) | lint + HTML from `openapi.yaml` |
| Container | node stage → go build (`CGO_ENABLED=0`, ldflags) → `distroless/static:nonroot` | small, non-root (REQ-066) |
| Node | current LTS pinned in `.nvmrc` (UNKNOWN) | build time only |

Not used: provider SDKs (hand-written adapters keep header and stream control), ORM, Redis, testcontainers, axios, zustand, Next.js, icon fonts.

---

## 9. Testing strategy

Naming: every test name contains the REQ-ID — Go `TestREQ025c_BlocksLinkLocalMetadataIP`, Vitest/Playwright `it('REQ-053: token shown once')`, Python `test_REQ001_sdk_sync_mock`, shell steps `REQ-071.7`. Each task in `tasks.md` names its tests.

**Coverage gate (from T002, enforcing from day one):** `scripts/req-coverage.sh` extracts every REQ-ID (incl. sub-IDs) from `spec.md` and searches test names in `**/*_test.go`, `web/src/**/*.test.tsx`, `web/e2e/**`, `scripts/*.sh`, `scripts/*.py`. It **fails** if (a) a REQ has no test and is not listed in `specs/001-core-gateway/req-uncovered.txt`, or (b) a REQ listed there already has a test, so the list must shrink. T002 starts the list with all REQs; each task removes the REQs it covers; T038 asserts that the list is empty.

| Level | Where | What | CI job |
|---|---|---|---|
| Unit | next to the code | secretbox, keys, password, token, netguard IP/URL rules, validation tables, status table, redaction, translators, config | `go` |
| Integration (real Postgres, **no DB mocks**) | `test/integration` (tag `integration`), `internal/testutil/testdb` | migrations; stores; admin API (session, CSRF, lockout, 409); gateway with **fake upstreams** (`test/fakeupstream`: OpenAI sync, SSE + usage, 500/429, slow first byte, idle stream, oversized body/event, mid-stream drop, redirect, header recorder, key echoed in an error; Anthropic messages + SSE incl. `message_start`/`message_delta` usage); log capture (REQ-064) | `go-integration` |
| Contract | integration | responses validated against `api/openapi.yaml` | `go-integration` |
| UI | `web/src/**/*.test.tsx` | stubbed `fetch`: token shown once, masked key, CSRF header, banner, routes | `web` |
| E2E | built image | `install.sh` (twice) → `smoke.sh` → `sdk_check.py` → Playwright under the real CSP → `docker inspect` → scan `docker compose logs` for secrets created during the run | `e2e` |

| Acceptance | Covered by |
|---|---|
| 1. Every REQ has a named test | coverage gate (T002 → T038) |
| 2. install on a clean VM + smoke | `e2e` on a fresh runner; a manual clean-VM run is an owner action (T038) |
| 3. OpenAI Python SDK vs mock and fake Anthropic | `sdk_check.py` (T036) |
| 4. Reviewer PASS incl. security REQs | reviewer on the PR (T038) |
| 5. Docs as built | T035 |

---

## 10. CI design (`.github/workflows/ci.yml`)

| Job | Steps | Added by |
|---|---|---|
| `go` | setup-go · `make lint` (vet, golangci-lint, generate-check from T006) · `go test -race ./...` · `govulncheck ./...` | T002 |
| `go-integration` | Postgres service · `make test-integration` (`TEST_DATABASE_URL`, `REQUIRE_DB=1`) | T002 |
| `secret-scan` | `fetch-depth: 0` · gitleaks CLI · shellcheck · `.gitignore` check | T002 |
| `req-coverage` | `scripts/req-coverage.sh` (enforcing, with allow-list) | T002 |
| `e2e` v1 | `needs: [go]`; build a **Go-only** image (`BUILD_SHA`), `compose up --wait`, `/version` == SHA, `docker inspect` | T005 |
| `web` | setup-node (`.nvmrc`) · `npm ci` · regenerate types + diff · `tsc --noEmit` · eslint · vitest · `vite build` · `npm audit --omit=dev` · `redocly lint` | T017 |
| `e2e` v2 | `needs: [go, web]`; image with the UI stage; header check on `/` | T017 |
| `e2e` v3 | replace `compose up` with `./install.sh` (twice, idempotency check) | T031 |
| `e2e` v4 | `scripts/smoke.sh` | T034 |
| `e2e` v5 | `sdk_check.py` with the fake Anthropic container | T036 |
| `e2e` v6 | Playwright under the real CSP; log scan for secrets; upload logs on failure | T037 |

The e2e job never references a job or script before the task that creates it. `permissions: contents: read`; `concurrency` cancels superseded runs; actions pinned by commit SHA (resolved in T002: checkout v7.0.1, setup-go v7.1.0; gitleaks, shellcheck and govulncheck pinned by exact version, the first two with SHA-256 checks). `.gitignore` gains `internal/web/dist/*`, `!internal/web/dist/.gitkeep`, `web/node_modules/`, `bin/`, `coverage/`, `playwright-report/`, `test-results/`.

**Build SHA:** `install.sh` builds the image locally from the checked-out repo with `BUILD_SHA=$(git rev-parse HEAD)`, also set as the OCI label `org.opencontainers.image.revision`. `smoke.sh` step 1 compares `/version` to `EXPECTED_SHA` (default `git rev-parse HEAD`; in CI the checkout HEAD equals `github.sha`).

---

## 11. UI plan (ADR-0004; legacy ports recorded in ADR-0007)

| Route | Page | REQ | Task |
|---|---|---|---|
| `/login` | login (username, password) | 050, 044 (error text) | T021 |
| `/account/password` | change password | 041, 050 | T021 |
| `/providers` | list + add/edit, masked key, test button, allow-local-network toggle, mock labelled "test only" | 051, 022, 024, 025d, 027, 028 | T024 |
| `/models` | list, add/edit, enable toggle, delete | 052 | T025 |
| `/clients` | create (token-once panel + copy), rename, revoke, prefix column, connect panel | 053, 054, 030 | T028 |
| `/` | redirect to `/providers` | — | T021 |
| shell | sidebar (Providers, Models, Clients, Account), logout, theme toggle, plain-HTTP warning banner | 047 | T021 |

- **T021 registers every route and sidebar entry with placeholder pages**, so T024/T025/T028 replace only their own page files.
- Each screen is refined with the **frontend-design** skill during its task (fix the legacy dark hard-coded gateway styling and the "closed-agent clients" wording). Target: no file over 300 lines; feature-1 UI ≈ 1,500 lines of TS.
- **Connect panel snippets (REQ-054):** curl, **Python `openai` SDK**, **JavaScript `openai` SDK**; base URL `${public_url}/v1`; example model = the first enabled model; clipboard fallback (select text) on non-secure origins.

**Legacy findings that shape the port (CSP and weight):**
- **Never port the dev prefill `admin`/`admin123`** in `app/login/page.tsx`.
- The inline theme `<script>` in `app/layout.tsx` and the inline `<style>` blocks (login page) break CSP `default-src 'self'` → the theme is applied from bundled JS in `main.tsx`, and styles move to CSS / Tailwind classes.
- The **964 KB** `material-symbols-outlined.ttf` icon font is dropped → about 10 inline SVG icons.
- Most legacy components use inline `style={{}}`; ports use Tailwind classes.
- A **Playwright test of the built app under the real CSP** (T037) loads every page in Chromium, fails on any CSP violation or console error, and logs in, creates a client and copies the token.

Legacy deps: next 16, react 19, zustand, axios, clsx, tailwind-merge, cva, Tailwind v4 (postcss), livekit/xyflow/dagre (non-goals). **Kept:** react, Tailwind v4. **Dropped:** everything else.

### Port vs rewrite (legacy root `../theM-legacy/frontend/src/`; "port" = re-type structure and look, never copy files)

| Legacy file | Lines | Decision | Why | What changes | Task |
|---|---|---|---|---|---|
| `app/login/page.tsx` | 310 | **PORT (look + layout)** | the owner likes the login look | drop `next/navigation`, zustand, tenant lookup, org code, SSO (feature 5), edition logic, **dev prefill**; inline `<style>` → CSS; new product text; ≤ 130 lines | T021 |
| `components/Sidebar.tsx` | 277 | **PORT (Slim branch)** | the Slim look | feature-1 items only; `NavLink`; CSS hover instead of JS handlers; inline SVG icons; no tenant logo / edition / zustand; keep logo + theme toggle; ≤ 120 lines | T021 |
| `app/admin/gateway/GatewayShell.tsx` | 21 | **PORT as `PageFrame`** | title/subtitle frame | router layout instead of AuthGuard + Sidebar | T021 |
| `app/admin/settings/Toggle.tsx` | 28 | **PORT** | small, good | Tailwind, `role="switch"` + `aria-checked` | T021 |
| `app/globals.css` | 331 | **PORT (tokens only)** | `--tm-*` light/dark tokens carry the look | Tailwind v4 `@theme`; drop canvas tokens, icon `@font-face`, `!important` hacks | T010 |
| `public/logos/theM-clean.svg`, `public/favicon.svg` | assets | **PORT** | the owner's brand | none | T010 |
| `app/admin/gateway/ClientsTab.tsx` | 211 | **PORT (structure)** | create row + table + one-time token flow | drop app/policy/usage columns; revoke instead of delete; add rename + prefix; Tailwind; generated client | T028 |
| `app/admin/gateway/ConnectInfoPanel.tsx` + `ClientConnectCard.tsx` | 118 + 33 | **PORT + MERGE** → `ConnectPanel` | snippet tabs + copy match REQ-053/054 | no tenant slug; `/v1` from `public_url`; curl + Python SDK + JS SDK; model from enabled models; clipboard fallback; `token?` prop | T028 |
| `app/admin/gateway/gatewayShared.tsx` | 16 | **REWRITE** | hard-coded hex colours | `Badge` on design tokens | T028 |
| `app/admin/gateway/page.tsx` | 85 | **DROP** | edition/tab redirect logic | — | — |
| `app/admin/settings/LLMProvidersPanel.tsx`, `LLMProviderKeysPanel.tsx` | 239, 236 | **REWRITE** (card look only) | legacy = fixed provider names × named keys × allowed models; ours = provider rows + a separate models table | new Providers and Models pages | T024, T025 |
| `app/admin/settings/page.tsx` | 101 | **DROP** (header style idea only) | full-edition tabs | — | — |
| `components/AuthGuard.tsx` | 41 | **REWRITE** | zustand + `next/navigation` | guard on `GET /api/admin/session` | T021 |
| `components/AISetupNav.tsx` | 31 | **DROP** | one sidebar item per page | — | — |
| `components/EditionGate.tsx` | 25 | **DROP** | no editions | — | — |
| `app/layout.tsx` | 28 | **REWRITE** | inline theme script breaks CSP | `index.html` + theme in `main.tsx` | T010 |
| `public/fonts/material-symbols-outlined.ttf` | 964 KB | **DROP** | too heavy for ~10 icons | inline SVG | — |
| `lib/api.ts`, `lib/apiTypes.ts`, `lib/apiClient.ts` | 914, 1352, 75 | **DROP** | hand-written API layer (legacy lesson 13) | generated types + `openapi-fetch` | — |
| `PolicyProfilesTab.tsx`, `CompanyDefaultPolicy.tsx`, `ClientPolicyCard.tsx` | 345, 70, 57 | later (feature 2) | — | — | — |
| `RequestsTab.tsx`, `requestErrors.ts`, `clients/[id]/page.tsx`, `ClientCustomersCard.tsx` | 156, 16, 119, 44 | later (features 3, 6) | — | — | — |
| `app/control-tower/*` (5 files) | 269 | later (feature 3) | — | — | — |

ADR-0007 is the CLAUDE.md record of exactly the PORT rows above. Each implementing task adds a Vitest test for its ported piece and updates ADR-0007 with what was actually copied and changed.

---

## 12. Risks

| Risk | Mitigation |
|---|---|
| CSP vs ported inline styles / legacy inline script | Tailwind classes; no inline `<script>`/`<style>`; e2e header check; Playwright CSP-violation test (T037) |
| SSRF test seam misused in production | injectable resolver/dialer only via a Go constructor; IP check still runs in tests; `TestREQ025c_ProductionClientBlocksLoopback` |
| Proxy env vars routing upstream calls | `Transport.Proxy = nil`; `TestREQ025_IgnoresProxyEnv` |
| Streams cut by proxy buffering / `WriteTimeout` | `WriteTimeout=0`, per-request deadlines, `X-Accel-Buffering: no`; proxy config in the install guide |
| Lockout behind a proxy with empty `TRUSTED_PROXIES` locks out everyone | install guide; `install.sh` prints the setting; warning log on forwarded headers from an untrusted address |
| argon2id memory × concurrent logins | semaphore (2); params measured in T008 |
| Always sending a usage chunk (REQ-004) | `choices: []` (OpenAI's own format); SDK check in e2e |
| Parallel worktree conflicts | ownership table in `tasks.md` (one writer per wave for `ci.yml`, `Makefile`, `cmd/themslim/main.go`, `adminapi/server.go`, `gateway/server.go`, UI router/nav); stub files pre-created; `go mod tidy` + rebase rule for `go.mod`/`go.sum` |
| Migration gaps across worktrees | strict order; merge in migration-number order; `make db-reset` for dev DBs |
| DB tests silently skipped | `REQUIRE_DB=1` in CI turns a missing DB into a failure |
| `go:embed` without a UI build | committed `internal/web/dist/.gitkeep`; Go-only image until T017 |
| Clipboard API missing on plain-HTTP non-local origins | select-text fallback in `ConnectPanel` |
| gitleaks flags fake test tokens | `.gitleaks.toml` allow-list only for `testdata/` |
| Fake upstreams drift from real provider formats | fixtures from public docs; the owner may run once with real keys (manual, optional) |
| Python SDK + pip need network in CI | pinned `scripts/requirements-e2e.txt` (version UNKNOWN); never in the image |
| Size: 38 tasks ≈ 25–35 agent-days | 11 parallel waves of ≤ 3 (`tasks.md`) |

## 13. UNKNOWNs (verify before use)

1. All library, tool, image and action versions (Go, Node LTS, pgx, goose, oapi-codegen, kin-openapi, client_golang, golangci-lint, govulncheck, Vite, React, react-router, Tailwind v4, openapi-typescript/-fetch, Vitest, ESLint, Playwright, gitleaks, shellcheck, Redocly CLI, `openai` Python SDK, distroless tag).
2. Postgres major (16, 17 or newer).
3. Action commit SHAs to pin.
4. Whether the repo is org-owned (gitleaks action licence) — avoided by using the CLI.
5. The `anthropic-version` header value to send.
6. argon2id parameters that fit the container memory limit.
7. oapi-codegen OpenAPI 3.1 support and strict-server output for std-http (plan uses 3.0.3; fallback: non-strict `ServerInterface`).
8. Whether stdlib `crypto/hkdf` is available (Go ≥ 1.24) or `x/crypto/hkdf` is used.
9. Owner's dev shell on Windows: Git Bash or WSL2.

## 14. Spec issues (spec.md not edited)

### (a) Resolved by architect

| # | Issue | Resolution |
|---|---|---|
| 1 | The spec header says "draft" | doc-keeper sets it to approved when the PR merges |
| 3 | "Text content only" vs arrays of text parts | arrays of `{"type":"text"}` parts are accepted; any other part → 400 |
| 4 | Mock failure names / timing | keyed on the **upstream model ID**; `mock-timeout` answers 504 at once; `mock-slow-stream` sends 1 chunk/s (configurable) |
| 7 | `MASTER_KEY` encoding | base64 (std) of exactly 32 bytes; `install.sh` uses `openssl rand -base64 32` |
| 8 | "Matching Origin" | `Origin` must equal `PUBLIC_URL`'s origin if set, else the request's own scheme + host; missing `Origin` → 403; `install.sh` always sets `PUBLIC_URL` |
| 9 | `http` to public IPs with "allow local network" | `http` only when the dial-time IP is local; CGNAT counts as local |
| 10 | Mock flag turned off while mock providers exist | their models → 503 (fail closed); the UI marks them unusable |
| 11 | First admin "at install" vs no passwords in logs | `install.sh` runs `themslim admin init` (stdout only); username `admin` |
| 12 | "SHA of the built image" | `install.sh` builds from the repo with `BUILD_SHA=$(git rev-parse HEAD)`; smoke compares to `EXPECTED_SHA` (default the same) |
| 13 | REQ-065 (and the doc parts of REQ-047/060) are documentation-only | a doc check (`scripts/doccheck.sh`, steps named with the REQ-ID) asserts the guide sections exist |
| 14 | Ollama on the same host | must be reached via a private address (e.g. the Docker host gateway), because loopback is always blocked; stated in the install guide |
| 15 | REQ-021b default `max_tokens` value | `ANTHROPIC_DEFAULT_MAX_TOKENS=4096` (configurable) |
| 16 | REQ-054 "curl, Python and OpenAI SDK snippets" is ambiguous | curl, Python `openai` SDK, JavaScript `openai` SDK |
| 17 | REQ-001 response `model` field: upstream ID or client-facing name? | the client-facing name (does not leak the upstream mapping) |
| 18 | Acceptance 2 "clean VM" cannot run in CI | the CI runner approximates it; the owner runs once on a clean VM before merge |

### (b) OWNER DECISIONS

> **Decided 2026-12-30:** the owner accepted all recommended defaults below (approved with the merge of PR #7). Decision 6 means REQ-020's "Azure OpenAI-compatible endpoints" covers only Azure endpoints that accept Bearer auth.

| # | Question | Options | Recommended default | Reason |
|---|---|---|---|---|
| 2 | Fields outside REQ-001 (`user`, `seed`, `presence_penalty`, `frequency_penalty`, `logit_bias`, `logprobs`, …) | reject with 400 / ignore silently | **Reject (400 `unsupported_parameter`)**; accept `n` absent or 1 | REQ-002 says unsupported fields are never silently dropped; the list can grow later, one field at a time |
| 5 | Upstream `429` (and `mock-429`) | map to 502 (as REQ-009 reads) / pass through 429 | **502 with code `upstream_rate_limited`**, upstream status in the message | follows REQ-009 as written; feature 2 brings the gateway's own 429, so passing upstream 429 through now would mix two meanings |
| 6 | "Azure OpenAI-compatible endpoints" (REQ-020) | reword to "Azure endpoints that accept Bearer" / add `api-key` header + `api-version` support | **Reword** | no Azure-specific code in feature 1; add support later with its own REQ if needed |
| S | `smoke.sh` cleanup: there is no client delete | (a) smoke clients named `smoke-<ts>` + a test-only `DELETE /api/admin/clients/{id}` that exists only when `ENABLE_MOCK_PROVIDER=true`; (b) revoke and leave `smoke-` clients behind | **(a)** | REQ-071 says smoke cleans up after itself; the endpoint is absent from normal installs, like the mock provider |
| M | Named maintenance/security owner (upgrades, govulncheck / npm audit / Dependabot findings) | the owner / a named team member | **The project owner, until a team member is named** | someone must act on Dependabot and vulnerability alerts, or CI hygiene rots (legacy lesson 3) |
