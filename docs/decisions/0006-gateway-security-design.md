# ADR-0006: Security design of the gateway path and admin login
- Status: proposed
- Date: 2026-12-30
- Related: REQ-009–012, REQ-023–026, REQ-031–033, REQ-040–047, REQ-064; specs/001-core-gateway/plan.md §3, §3.1, §3.2, §4, §6; tasks T007, T009, T011, T014, T018, T020

## Context
The spec sets security outcomes, and several of them can be built in more than one way. Legacy had SSRF via a tenant-set `base_url`, fail-open on DB errors, tokens with no revoke, and logs that could leak secrets (`LEGACY_REFERENCE.md`). These choices are hard to change later, so they are recorded here.

## Decision
1. **SSRF (REQ-025) — one `netguard` client for all provider traffic (T009):**
   - The IP check runs in the dialer on the address actually connected, so DNS rebinding is blocked (REQ-025b).
   - `Transport.Proxy = nil`: `HTTP(S)_PROXY` env vars are ignored, because a proxy would bypass the check.
   - Redirects are never followed (REQ-025e).
   - Always blocked: `0.0.0.0/8`, `127.0.0.0/8`, `169.254.0.0/16`, `224.0.0.0/4`, `255.255.255.255`, `::`, `::1`, `fe80::/10`, `ff00::/8`, and IPv4-mapped IPv6 (unmapped, then checked) (REQ-025c).
   - Allowed only with the provider's "allow local network": RFC 1918, `fc00::/7`, and **CGNAT `100.64.0.0/10`** (REQ-025d).
   - `http` is allowed only with "allow local network" **and** a local resolved IP, checked at dial time (REQ-025a/d).
   - Every block → **502 `upstream_blocked`**, a row in the REQ-009 status table test.
   - The resolver and dialer are injectable for tests only (resolve to a TEST-NET address, dial a loopback listener; the IP check still runs). Production wiring has no switch that allows loopback.
2. **Upstream requests are rebuilt, never forwarded:** a new body from the validated struct and headers from an allow-list (REQ-002, REQ-026).
3. **Upstream messages are redacted centrally (REQ-010, T020):** `gateway.RedactUpstream` removes the exact key, any key substring of 6 or more characters, and `sk-…` / `sk-ant-…` patterns, then cuts to 1 KB. It applies to error bodies, stream error events and provider-test results. Adapters never format client-facing errors. Raw upstream text is never logged; log lines carry the error code only (REQ-064).
4. **Keys from `MASTER_KEY` (REQ-023, T007):** `MASTER_KEY` = base64 of 32 bytes. HKDF derives separate subkeys: "provider-keys v1" for AES-256-GCM (random 12-byte nonce per value, stored as version‖nonce‖ciphertext, **AAD = provider ID** so a ciphertext cannot move to another row) and "csrf v1" for CSRF. No key rotation in v1.
5. **Client tokens (REQ-031/032):** `tms_` + base62 of 32 random bytes; SHA-256 stored with a unique index; **no in-memory cache** in v1, so revocation is effective on the next request by construction.
6. **Fail closed (REQ-011):** any DB error, unknown provider type, undecryptable key, or mock provider while mocks are disabled → 503 before any upstream call.
7. **Admin bootstrap (REQ-040/042):** the server never generates or logs the password. `themslim admin init` (run by `install.sh`) and `themslim admin reset-password` print it to stdout once.
8. **Sessions (REQ-043/044, T011):** 256-bit random ID, stored as SHA-256 in Postgres; idle 30 min, absolute 12 h; expired rows purged. Lockout counters live in memory, keyed by the real client IP (trusted-proxy resolution) and username.
9. **CSRF and Origin (REQ-045, T014):** `csrf_token = HMAC-SHA256(K_csrf, session_id)`. It is **not stored**; it is recomputed and compared in constant time (`hmac.Equal`). Every non-GET/HEAD admin route, **logout included**, needs session + `X-CSRF-Token` + `Origin` equal to `PUBLIC_URL`'s origin (or the request's own scheme + host when `PUBLIC_URL` is empty). **A missing `Origin` is rejected (403).** Login checks the Origin only.
10. **Separation (REQ-012/045):** `/v1/*` reads only the bearer token; `/api/admin/*` reads only the session cookie and rejects `tms_` tokens.
11. **Trusted proxies (REQ-047):** `X-Forwarded-For/Proto` are used only from `TRUSTED_PROXIES`. Behind a proxy with the list empty, all clients share one IP and the lockout hits everyone. The install guide says so, and a warning is logged.

## Alternatives considered
- Check the IP only when saving the provider: rejected, open to DNS rebinding.
- Honour proxy env vars for egress: rejected, they bypass the IP check.
- Token cache with a 5 s TTL (allowed by REQ-032): not needed at internal-team load; it adds invalidation code.
- Server prints the first password at first start: rejected, it would land in container logs (REQ-064).
- Stored per-session CSRF token or its hash: rejected. A stored hash cannot be returned to the UI, and a stored plain token is one more secret at rest. HMAC needs no storage.
- Double-submit CSRF cookie: weaker than a server-keyed HMAC, and no simpler with server-side sessions.
- Per-adapter redaction: rejected, it would be easy to forget in one adapter.

## Consequences
- One DB lookup per gateway call for the token and one for the model; fine for one server, revisit with a measurement.
- Lockout resets on restart (accepted, ADR-0002).
- Losing `MASTER_KEY` makes stored provider keys unrecoverable and invalidates all CSRF tokens (sessions must log in again). The install guide requires an offline backup.
- Tests reach `httptest` upstreams only through the injectable resolver/dialer.
