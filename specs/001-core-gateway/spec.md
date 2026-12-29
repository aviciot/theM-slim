# Spec 001 — Core gateway

- Status: **draft** (approved when the PR that adds it is merged)
- Feature 1 of 8 in `docs/PRODUCT.md`
- Decisions it relies on: ADR-0002 (Go + Postgres, one service), ADR-0004 (React UI embedded in Go)
- Reviewed by the reviewer agent (2026-12-29, NEEDS_CHANGES). All 12 findings are applied in this version.

## Goal
An internal app can call an AI model through theM-slim exactly as it would call OpenAI: same request format, same SDK, its own token. theM-slim holds the real provider keys, so the app never sees them. One admin sets it up from a browser on a server installed with one command.

## Not in this feature (comes later)
Policies, budgets and rate limits (feature 2). Request log table, cost and usage views (feature 3). PII (4). SSO and the viewer role (5). End-customer usage (6). Body capture (7). MCP (8). Provider key rotation (owner verdict: not in v1).

## Words used
- **Provider:** an AI service plus its key (OpenAI-compatible or Anthropic).
- **Model:** a unique name clients use (for example `gpt-4o-mini`) mapped to one provider and that provider's model ID.
- **Client:** an app or script that calls the gateway with its own token.

## Requirements

### Gateway API
- **REQ-001** `POST /v1/chat/completions` accepts these OpenAI request fields: `model`, `messages` (text content only), `stream`, `stream_options`, `max_tokens`, `temperature`, `top_p`, `stop`. It returns the OpenAI response format. The official OpenAI Python SDK works by changing only `base_url` and the API key.
- **REQ-002** Any other field (`tools`, `tool_choice`, `functions`, `n` > 1, image content parts, `response_format`, …) returns `400` with code `unsupported_parameter`. Unsupported fields are never silently dropped.
- **REQ-003** With `"stream": true` the response is Server-Sent Events in the OpenAI chunk format, ending with `data: [DONE]`.
- **REQ-004** Streams always end with a usage chunk (prompt, completion and total tokens). For OpenAI-compatible providers the gateway asks the upstream for usage (`stream_options.include_usage=true`). For Anthropic it builds the chunk from the upstream usage events. (Legacy recorded 0 tokens here; feature 3 depends on it.)
- **REQ-005** If the upstream fails in the middle of a stream, the gateway sends one OpenAI-style error event and closes the stream without `[DONE]`.
- **REQ-006** A request is routed by its `model` field to the model's provider through the model table, never by name prefix. An unknown or disabled model returns `404`.
- **REQ-007** `GET /v1/models` returns the enabled models in OpenAI list format.
- **REQ-008** All errors use the OpenAI error shape `{"error":{"message","type","code"}}`.
- **REQ-009** Status codes: `400` bad or unsupported body, `401` missing, invalid or revoked token, `404` unknown model, `413` body too large, `502` upstream error or oversized upstream response, `503` cannot verify or route the request, `504` upstream timeout.
- **REQ-010** Upstream error text is passed to the client only after removing any provider key, and it is cut to 1 KB.
- **REQ-011** Fail closed: if the gateway cannot check the token, load the model, or finds a provider config it cannot use (for example, an unknown type or a key it cannot decrypt), it returns `503` and never forwards the request.
- **REQ-012** `/v1/*` accepts only a client bearer token. Cookies and admin sessions are ignored there.

### Limits and timeouts (all configurable)
- **REQ-013** Request body limit: 2 MB.
- **REQ-014** Upstream connect plus first byte: 120 s. Streams: at most 60 s idle between chunks and at most 10 minutes in total.
- **REQ-015** Upstream response cap: 10 MB for a non-streaming body, 1 MB per stream event. Above the cap: `502`, or for a stream, the error event from REQ-005.
- **REQ-016** If the client disconnects, the upstream call is cancelled.

### Providers
- **REQ-020** Provider type **OpenAI-compatible**: base URL + API key. This covers OpenAI, Azure OpenAI-compatible endpoints, Groq, Ollama and vLLM.
- **REQ-021** Provider type **Anthropic**:
  - **REQ-021a** System messages map to Anthropic's `system` field.
  - **REQ-021b** `max_tokens` defaults to a configured value when missing, because Anthropic requires it.
  - **REQ-021c** Anthropic stream events are translated to OpenAI chunks.
  - **REQ-021d** `stop_reason` maps to `finish_reason`.
  - **REQ-021e** Usage maps to OpenAI usage fields.
- **REQ-022** Provider type **mock** (test only): no network, fixed answer, fixed token counts. Model names `mock-500`, `mock-429`, `mock-timeout` and `mock-slow-stream` simulate those failures. It can be created only when the server runs with `ENABLE_MOCK_PROVIDER=true` (default off). The UI labels it "test only".
- **REQ-023** Provider API keys are encrypted at rest with AES-256-GCM, using a unique random nonce per value. The master key comes from `MASTER_KEY`. The service refuses to start if `MASTER_KEY` is missing or is not 32 bytes.
- **REQ-024** Provider keys are write-only. The API and UI show only the last 4 characters, and keys never appear in logs.
- **REQ-025** Provider URL safety (SSRF):
  - **REQ-025a** The base URL must be `https`.
  - **REQ-025b** The resolved IP is checked when each connection is made, not only when the provider is saved. This blocks DNS rebinding.
  - **REQ-025c** Loopback, link-local (including `169.254.169.254`) and their IPv6 equivalents are always blocked.
  - **REQ-025d** Private ranges (RFC 1918) and `http` are allowed only when the admin turns on "allow local network" for that provider (for example, for Ollama).
  - **REQ-025e** Upstream redirects are never followed.
  - These checks apply to every request, to the provider test, and to every create and update.
- **REQ-026** Requests to providers are built from an allow-list of headers. The client's `Authorization`, cookies and `X-Forwarded-*` headers are never forwarded.
- **REQ-027** The admin can test a provider: one tiny request, then OK or a clear error.
- **REQ-028** Deleting a provider that still has models returns `409`.

### Clients and tokens
- **REQ-030** The admin can create, list, rename and revoke clients.
- **REQ-031** A token is shown **once**, at creation. Format: `tms_` + at least 32 random bytes (base62). Only its SHA-256 hash is stored, looked up by an indexed exact match. A non-secret prefix (the first 8 characters) is stored and shown so admins can tell tokens apart.
- **REQ-032** A revoked token is rejected on the very next request. If tokens are cached in memory, revocation removes the cache entry immediately, and cache entries live at most 5 s.
- **REQ-033** Responses that contain a token, and all admin API responses, send `Cache-Control: no-store`.
- **REQ-034** Each gateway call writes one JSON log line: request ID, client ID, model, provider, status, latency, and token counts when known. Prompt and response text are never logged.

### Admin login and security
- **REQ-040** One local admin account is created at install, with a random password printed once. There is no default password.
- **REQ-041** The admin can change the password (minimum 12 characters, hashed with argon2id). Changing the password ends all other sessions.
- **REQ-042** A server command resets the admin password (`themslim admin reset-password`). This is the recovery path if the password is lost.
- **REQ-043** Sessions are stored server-side in Postgres, with an ID of at least 128 random bits that is stored hashed. The cookie is `HttpOnly` and `SameSite=Strict`, and `Secure` over HTTPS. Sessions expire after 30 minutes idle and 12 hours in total. Logout ends the session immediately.
- **REQ-044** 5 failed logins within 5 minutes lock that IP + username pair for 1 minute.
- **REQ-045** Admin API calls that change something require the session's CSRF token in an `X-CSRF-Token` header, and a matching `Origin`. The admin API never accepts client tokens.
- **REQ-046** UI responses send `Content-Security-Policy: default-src 'self'`, `X-Content-Type-Options: nosniff`, `frame-ancestors 'none'` and `Referrer-Policy: no-referrer`, plus HSTS over HTTPS.
- **REQ-047** HTTPS: TLS is terminated by a reverse proxy, as described in the install guide. `X-Forwarded-For` and `X-Forwarded-Proto` are trusted only from addresses listed in `TRUSTED_PROXIES`. The UI shows a warning banner when served over plain HTTP on an address that is not local.

### Admin UI (minimal, React embedded in the Go binary)
- **REQ-050** Login page and password change.
- **REQ-051** Providers page: add, edit, test and delete; key shown masked.
- **REQ-052** Models page: map a model name to a provider and an upstream model ID; enable or disable; model names are unique; deleting a model takes effect at once.
- **REQ-053** Clients page: create (token shown once, with a copy button), rename, revoke; the token prefix is shown.
- **REQ-054** Connect panel: curl, Python and OpenAI SDK snippets with this server's real address.
- **REQ-055** The UI uses only the public admin API, and its API types are generated from the OpenAPI file.

### Install and operations
- **REQ-060** `./install.sh` on a clean Linux server with Docker:
  - creates secrets once, including `MASTER_KEY`, in a `chmod 600` file that is never overwritten;
  - runs `docker compose up -d --wait`;
  - prints the URL and the first admin password.
  Running it again changes nothing. The install guide warns that losing `MASTER_KEY` makes stored provider keys unrecoverable, and says to back it up.
- **REQ-061** Database migrations are embedded in the binary and run at startup. If a migration fails, the service does not start.
- **REQ-062** `GET /healthz` (process alive, build SHA), `GET /readyz` (database reachable), `GET /version` (version and build SHA). No login needed and no secrets returned.
- **REQ-063** Prometheus metrics on a separate port that is not published outside the server by default. Labels use only model names from the model table (others become `unknown`). No tokens, IPs or client secrets in labels.
- **REQ-064** Logs are JSON lines with a request ID. Tokens, provider keys, passwords, session IDs and cookies never appear in them; a test checks this.
- **REQ-065** The install guide explains how to set up an external uptime check on `/readyz` that alerts when the server stops answering. (The check runs outside theM-slim.)
- **REQ-066** Containers run as non-root, with health checks and memory limits.

### Quality gate
- **REQ-070** CI on every PR runs:
  - Go vet, lint and tests;
  - integration tests against a real Postgres;
  - UI type check, lint, tests and production build;
  - a secret scan;
  - the end-to-end smoke test against the built Docker image.
  The placeholder failing step is removed. `.env` and secret files are git-ignored.
- **REQ-071** `scripts/smoke.sh` runs against a running install (with `ENABLE_MOCK_PROVIDER=true`) and cleans up after itself. Steps:
  1. `/version` SHA equals the SHA of the built image.
  2. Log in.
  3. Add a mock provider and a model.
  4. Create a client.
  5. A normal call succeeds.
  6. A streaming call succeeds, and its usage chunk is present.
  7. An unknown model returns 404.
  8. An unsupported field returns 400.
  9. A revoked token returns 401.
  10. A wrong admin password is rejected.

## Acceptance (how we know feature 1 is done)
1. Every REQ above has at least one test whose name includes the REQ-ID. The tester agent's coverage table shows no gaps.
2. `./install.sh` on a clean VM, then `scripts/smoke.sh`, passes.
3. The official OpenAI Python SDK, pointed at theM-slim, gets answers from the mock provider and from a fake Anthropic upstream (sync and streaming, with correct token counts).
4. The reviewer agent's verdict on the code is PASS, including the security requirements (REQ-010, 011, 012, 023–026, 031–033, 041–047, 064).
5. `docs/` describes the system as built: architecture overview, install guide (TLS, backup of `MASTER_KEY`, uptime check), and an API reference generated from OpenAPI. `docs/STATE.md` is updated.

## Open questions for the owner
1. Are the default limits OK: 2 MB request, 120 s to first byte, 10 minutes per stream? (Proposal: yes.)
2. Should the admin UI be in English only for v1? (Proposal: yes.)
