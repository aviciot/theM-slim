# Tasks 001 — Core gateway

- Plan: `specs/001-core-gateway/plan.md` · ADRs: 0005 (libraries), 0006 (security design), 0007 (legacy UI ports) — all proposed
- Status: **proposed** (the owner approves together with the plan)
- Size: each task is about ½–1 day for one implementer agent.
- Format: `ID — description — REQ — Files/area — Depends on — Parallel group`, then a `Tests:` line naming the REQ tests.
- **Done rule (every task):** the tests on its `Tests:` line exist, their names contain the REQ-ID, and they pass in CI on the task's PR. The task removes its REQs from `specs/001-core-gateway/req-uncovered.txt` (the coverage gate fails otherwise). No secrets. Docs touched by the task are updated. Only then tick the box.

## Working rules for parallel tasks

1. Max 3 tasks at once, each in its own git worktree (`claude --worktree <task>`). A wave starts only when its dependencies are merged to the feature branch.
2. Tasks in one wave own disjoint files (the "Files/area" field). Shared files have **one writer per wave** (table below).
3. **`go.mod` / `go.sum`:** every task runs `go mod tidy` before its PR and rebases on the feature branch before merging. On a conflict in these two files, take the branch version and re-run `go mod tidy`; never hand-merge.
4. **Migrations:** numbers are pre-assigned (plan §4); goose runs in strict order; T012 (`00003`) merges before T013 (`00004`).
5. Stub files are pre-created so later tasks only replace their own file: admin API stubs (T006), adapter stubs (T020), UI routes and nav (T021).

### Shared-file writers per wave

| Wave | `ci.yml` | `Makefile` | `cmd/themslim/main.go` | `adminapi/server.go` | `gateway/server.go` | UI router / nav | `deploy/Dockerfile` |
|---|---|---|---|---|---|---|---|
| seq (T001–T004) | T002 | T001 | T001 → T003 → T004 | — | — | — | — |
| A | T005 | T006 | T006 | T006 | — | — | T005 |
| B | — | T010 | T008 | — | — | — | — |
| C | — | — | — | T011 | — | — | — |
| D | — | — | — | T014 | — | — | — |
| E | T017 | T017 | T018 | — | T018 | — | T017 |
| F | — | — | — | — | T020 | T021 | — |
| G, H | — | — | — | — | — | — | — |
| I | T031 | — | — | — | — | — | — |
| J | — | — | T033 | — | — | — | — |
| K | T034 | — | — | — | — | — | — |
| seq (T036–T038) | T036 → T037 → T038 | — | — | — | — | — | — |

## Task list (in order)

### Foundation (sequential — CI from day one)

- [x] T001 — Go skeleton: `go.mod`, `cmd/themslim` subcommand dispatch, `internal/config` (all env vars of plan §5; refuse to start if `MASTER_KEY` is missing or not base64 of 32 bytes; limit defaults + overrides), `internal/version` (ldflags), `Makefile` (`build test test-integration lint docker db-up db-down db-reset`), `.golangci.yml`, `.editorconfig`, `.gitignore` additions (plan §10) — REQ: REQ-023, REQ-013, REQ-014, REQ-015, REQ-070 — Files/area: `cmd/themslim/`, `internal/config/`, `internal/version/`, `Makefile`, `.golangci.yml`, `.gitignore` — Depends on: — — Parallel group: seq
  - Tests: `TestREQ023_StartupRefusesMissingMasterKey`, `TestREQ023_StartupRefusesMasterKeyNot32Bytes`, `TestREQ013_REQ014_REQ015_LimitDefaultsAndOverrides`, `TestREQ070_GitignoreCoversSecretFiles`
  - Also added (resolving plan §0 UNKNOWN #9, dev shell): `scripts/dev-setup.sh`, `docs/DEV_SETUP.md`, `docs/decisions/0008-dev-toolchain.md`, `.gitattributes`, `internal/buildcheck/`, `internal/web/dist/.gitkeep`.
  - **Caveat on the Done rule:** the four tests above pass locally (`go test -race -count=1 ./...`, `make lint` 0 issues, shellcheck clean) and passed in CI on T002's first green run (PR #14), at package level.
- [x] T002 — Real CI: replace the placeholder with jobs `go` (`make lint`, `go test -race`, `govulncheck`), `go-integration` (Postgres service, `TEST_DATABASE_URL`, `REQUIRE_DB=1`), `secret-scan` (gitleaks CLI full history, shellcheck, `.gitignore` check), `req-coverage` (**enforcing** with `req-uncovered.txt` initialised to all REQ-IDs); `.github/dependabot.yml` (gomod, npm, github-actions, docker); `.gitleaks.toml` (allow-list only `testdata/`); actions pinned by SHA; `permissions: contents: read`; concurrency — REQ: REQ-070 — Files/area: `.github/workflows/ci.yml`, `.github/dependabot.yml`, `.gitleaks.toml`, `scripts/req-coverage.sh`, `specs/001-core-gateway/req-uncovered.txt` — Depends on: T001 — Parallel group: seq
  - Tests: `TestREQ070_CoverageScriptFailsOnUncoveredREQ`, `TestREQ070_CoverageScriptFailsOnStaleAllowList` (Go tests running the script on a fixture spec)
- [ ] T003 — `internal/db`: pgx pool, goose (strict order) with embedded `migrations/00001_init.sql` (checks `gen_random_uuid`), run at `serve` startup, exit non-zero on failure; `internal/testutil/testdb` (template DB per package; `REQUIRE_DB=1` turns a missing DB into a failure) — REQ: REQ-061 — Files/area: `internal/db/`, `internal/testutil/testdb/`, `cmd/themslim/main.go` — Depends on: T002 — Parallel group: seq
  - Tests: `TestREQ061_MigrationsRunAtStartup`, `TestREQ061_FailedMigrationStopsStartup`
  - **Status: implemented, awaiting CI.** These and 11 more `TestREQ061_*` tests pass locally against Postgres 18.7 (`make test-integration`, `REQUIRE_DB=1`); tick this box when `go-integration` is green on the PR.
- [ ] T004 — HTTP server: `ServeMux`, request ID, recover, `internal/logx` (JSON slog, redaction of secret-named attrs), `/healthz` (alive + SHA), `/readyz` (DB ping), `/version`; graceful shutdown; `themslim healthcheck` subcommand — REQ: REQ-062, REQ-064 — Files/area: `internal/httpx/`, `internal/logx/`, `cmd/themslim/` — Depends on: T003 — Parallel group: seq
  - Tests: `TestREQ062_HealthzReturnsBuildSHA`, `TestREQ062_ReadyzFailsWhenDBDown`, `TestREQ062_NoAuthNoSecrets`, `TestREQ064_LogsAreJSONWithRequestID`, `TestREQ064_RedactsSecretNamedAttrs`

### Wave A

- [ ] T005 — Container v1: multi-stage `deploy/Dockerfile` building a **Go-only** image (UI stage added in T017; `internal/web/dist/.gitkeep` is enough), `BUILD_SHA` ldflag + OCI label, distroless nonroot; `deploy/docker-compose.yml` (Postgres + app, healthchecks via `themslim healthcheck`, memory limits, metrics port not published); CI `e2e` v1 (`needs: [go]`, `compose up --wait`, checks) — REQ: REQ-066, REQ-062, REQ-063, REQ-070 — Files/area: `deploy/`, `scripts/e2e-checks.sh`, `.github/workflows/ci.yml` — Depends on: T004 — Parallel group: A
  - Tests: e2e steps `REQ-066: non-root`, `REQ-066: healthcheck`, `REQ-066: memory limit`, `REQ-063: metrics port not published`, `REQ-062: /version SHA equals build SHA`
- [ ] T006 — `api/openapi.yaml` (3.0.3) for all feature-1 endpoints (admin, gateway `/v1`, health, error schema); oapi-codegen config; `Makefile` `generate` + `generate-check` (part of `make lint`); `internal/adminapi/server.go` (all wiring) + 501 stubs `auth.go`, `password.go`, `providers.go`, `providers_test_endpoint.go`, `models.go`, `clients.go`; mount in `main.go`; `internal/testutil/oapivalidate` (kin-openapi) — REQ: REQ-055, REQ-008 — Files/area: `api/`, `internal/adminapi/`, `internal/testutil/oapivalidate/`, `Makefile`, `cmd/themslim/main.go` — Depends on: T004 — Parallel group: A
  - Tests: `TestREQ055_GeneratedCodeUpToDate`, `TestREQ055_OpenAPISpecValid`, `TestREQ008_ErrorSchemaValidates`
- [ ] T007 — `internal/secretbox` (AES-256-GCM, random nonce per value, version byte, AAD) + `internal/keys` (HKDF subkeys "provider-keys v1", "csrf v1") — REQ: REQ-023, REQ-045 — Files/area: `internal/secretbox/`, `internal/keys/` — Depends on: T001 — Parallel group: A
  - Tests: `TestREQ023_SealOpenRoundTrip`, `TestREQ023_UniqueNoncePerSeal`, `TestREQ023_TamperedCiphertextFails`, `TestREQ023_WrongAADFails`, `TestREQ045_CSRFSubkeyDiffersFromProviderKeySubkey`

### Wave B

- [ ] T008 — Admin account: migration `00002_admin.sql` (`admin_user`, `admin_session`), `internal/password` (argon2id PHC, random password, semaphore, params measured), `store/admin.go`, `themslim admin init` (idempotent, stdout only) and `admin reset-password` (deletes all sessions) — REQ: REQ-040, REQ-041, REQ-042, REQ-064 — Files/area: `internal/db/migrations/00002_admin.sql`, `internal/password/`, `internal/store/admin.go`, `cmd/themslim/admin.go`, `cmd/themslim/main.go` — Depends on: T003, T004 — Parallel group: B
  - Tests: `TestREQ040_InitCreatesAdminOncePrintsPassword`, `TestREQ040_NoDefaultPassword`, `TestREQ041_Argon2idPHCRoundTrip`, `TestREQ042_ResetPasswordEndsAllSessions`, `TestREQ064_AdminInitPasswordNeverLogged`
- [ ] T009 — `internal/netguard` (plan §3.1): URL rules; dial-time IP check with injectable resolver/dialer; always-blocked list incl. `0.0.0.0/8`, `::`, multicast, broadcast, IPv4-mapped; RFC 1918 / `fc00::/7` / CGNAT only with allow-local; `http` only to a local IP at dial; `Proxy = nil`; no redirects; header allow-list builder; `BlockedError` — REQ: REQ-025, REQ-025a, REQ-025b, REQ-025c, REQ-025d, REQ-025e, REQ-026 — Files/area: `internal/netguard/` — Depends on: T001 — Parallel group: B
  - Tests: `TestREQ025a_RequiresHTTPSUnlessAllowLocal`, `TestREQ025b_RebindingBlockedAtDial`, `TestREQ025c_BlocksLoopbackLinkLocalMetadata`, `TestREQ025c_BlocksUnspecifiedMulticastBroadcastIPv4Mapped`, `TestREQ025d_PrivateAndCGNATOnlyWithAllowLocal`, `TestREQ025d_HTTPOnlyToLocalIPAtDial`, `TestREQ025e_RedirectNotFollowed`, `TestREQ025_IgnoresProxyEnv`, `TestREQ026_HeaderAllowList`
- [ ] T010 — Web skeleton: Vite + React + TS + Tailwind v4 + react-router + ESLint (fetch allowed only in `client.ts`) + Vitest; `.nvmrc`; `openapi-typescript` → `web/src/api/schema.d.ts`; `web/src/api/client.ts` (openapi-fetch, `X-CSRF-Token`); design tokens from legacy `globals.css` into `@theme`; logo + favicon; `index.html` + theme in `main.tsx` (no inline script); Vite `outDir` → `internal/web/dist`; dev proxy; `Makefile` `ui` target — REQ: REQ-055, REQ-045 — Files/area: `web/`, `.nvmrc`, `Makefile` — Depends on: T006 — Parallel group: B
  - Tests: `it('REQ-055: API types come only from schema.d.ts')`, `it('REQ-055: only client.ts calls fetch')`, `it('REQ-045: client sends X-CSRF-Token on writes')`

### Wave C

- [ ] T011 — Sessions: `adminauth` session create/lookup/touch, ID ≥ 128 bits stored hashed, cookie flags, idle 30 min / absolute 12 h, expired-row purge (every 10 min + at login), lockout 5/5 min → 1 min (429); `adminapi/auth.go` login, logout, session; `store/sessions.go` — REQ: REQ-043, REQ-044 — Files/area: `internal/adminauth/session.go`, `internal/adminauth/lockout.go`, `internal/adminapi/auth.go`, `internal/store/sessions.go`, `internal/adminapi/server.go` — Depends on: T006, T008 — Parallel group: C
  - Tests: `TestREQ043_SessionIDHashedAtRest`, `TestREQ043_CookieFlags`, `TestREQ043_IdleAndAbsoluteExpiry`, `TestREQ043_LogoutEndsSession`, `TestREQ043_ExpiredSessionsPurged`, `TestREQ044_LockoutAfterFiveFailures`, `TestREQ044_LockoutExpiresAfterOneMinute`
- [ ] T012 — Providers API: migration `00003_providers_models.sql` (providers + models), `store/providers.go`, `adminapi/providers.go` (CRUD; key sealed with secretbox; only `last4` returned; type check; mock only when `ENABLE_MOCK_PROVIDER=true`; netguard URL rules on create/update; delete with models → 409) — REQ: REQ-020, REQ-021, REQ-022, REQ-023, REQ-024, REQ-025, REQ-025a, REQ-025d, REQ-028 — Files/area: `internal/db/migrations/00003_providers_models.sql`, `internal/store/providers.go`, `internal/adminapi/providers.go` — Depends on: T006, T007, T009 — Parallel group: C (merge before T013)
  - Tests: `TestREQ020_CreateOpenAICompatibleProvider`, `TestREQ021_CreateAnthropicProvider`, `TestREQ022_MockRejectedWhenFlagOff`, `TestREQ023_KeyStoredEncryptedInDB`, `TestREQ024_KeyNeverReturnedOnlyLast4`, `TestREQ025_URLRulesOnCreateAndUpdate`, `TestREQ025a_CreateRejectsHTTPWithoutAllowLocal`, `TestREQ025d_AllowLocalPerProvider`, `TestREQ028_DeleteWithModelsReturns409`
- [ ] T013 — Clients API: migration `00004_clients.sql`, `internal/clienttoken` (`tms_` + base62 of 32 bytes, SHA-256, 8-char prefix), `store/clients.go`, `adminapi/clients.go` (create returns the token once, list, rename, revoke) — REQ: REQ-030, REQ-031, REQ-033 — Files/area: `internal/db/migrations/00004_clients.sql`, `internal/clienttoken/`, `internal/store/clients.go`, `internal/adminapi/clients.go` — Depends on: T006, T003 — Parallel group: C (merge after T012)
  - Tests: `TestREQ030_CreateListRenameRevoke`, `TestREQ031_TokenFormatAndEntropy`, `TestREQ031_OnlyHashAndPrefixStored`, `TestREQ031_LookupByHashUsesIndex`, `TestREQ033_TokenResponseNoStore`

### Wave D

- [ ] T014 — Admin request security: CSRF = HMAC(`K_csrf`, session ID) with constant-time compare; every non-GET/HEAD admin route (logout included) needs session + `X-CSRF-Token` + `Origin` (= `PUBLIC_URL` origin, else the request's own scheme + host); missing Origin → 403; `tms_` tokens rejected on `/api/admin`; `Cache-Control: no-store` on all admin responses; `httpx/proxy.go` (`TRUSTED_PROXIES` real IP / `IsHTTPS`; warning on untrusted forwarded headers); `server-info` (`insecure_http`); table test over **every** admin operation in `openapi.yaml` — REQ: REQ-045, REQ-033, REQ-047, REQ-044, REQ-012 — Files/area: `internal/adminauth/csrf.go`, `internal/httpx/proxy.go`, `internal/httpx/nostore.go`, `internal/adminapi/server.go` — Depends on: T011, T007 — Parallel group: D
  - Tests: `TestREQ045_EveryMutationRequiresCSRFAndOrigin`, `TestREQ045_MissingOriginRejected`, `TestREQ045_LogoutRequiresCSRF`, `TestREQ045_CSRFTokenIsHMACConstantTimeCompare`, `TestREQ045_OriginFallsBackToRequestHost`, `TestREQ045_ClientTokenRejectedOnAdminAPI`, `TestREQ033_AllAdminResponsesNoStore`, `TestREQ047_ForwardedHeadersOnlyFromTrustedProxies`, `TestREQ047_ServerInfoInsecureHTTPFlag`, `TestREQ044_LockoutUsesRealClientIPBehindTrustedProxy`
- [ ] T015 — Models API: `store/models.go`, `adminapi/models.go` (create, list, update incl. enable/disable, delete; unique name → 409) — REQ: REQ-052 — Files/area: `internal/store/models.go`, `internal/adminapi/models.go` — Depends on: T012 — Parallel group: D
  - Tests: `TestREQ052_CRUD`, `TestREQ052_DuplicateNameReturns409`, `TestREQ052_EnableDisable`
- [ ] T016 — Chat request validation (pure function, no handler): `internal/openai` chat types; `gateway/validate.go` (allow-list, text-only content incl. text parts, roles, `n` ≤ 1, `stream_options.include_usage` only; error names the field) — REQ: REQ-001, REQ-002 — Files/area: `internal/openai/chat.go`, `internal/gateway/validate.go` — Depends on: T001 — Parallel group: D
  - Tests: `TestREQ001_AcceptsAllowedFields`, `TestREQ001_TextPartsAccepted`, `TestREQ002_UnsupportedFieldsReturn400` (table: tools, tool_choice, functions, n=2, image part, response_format, user, seed, unknown), `TestREQ002_ErrorNamesField`

### Wave E

- [ ] T017 — UI serving: `internal/web` (embed, SPA fallback, cache headers); `httpx/headers.go` (CSP, nosniff, frame-ancestors, referrer; **HSTS via T014's `IsHTTPS`**); Dockerfile node stage; `Makefile` `docker` builds the UI; CI `web` job (`npm ci`, type regeneration diff, `tsc`, eslint, vitest, build, `npm audit --omit=dev`, `redocly lint`); `e2e` v2 (`needs: [go, web]`, header check on `/`) — REQ: REQ-046, REQ-055, REQ-070 — Files/area: `internal/web/`, `internal/httpx/headers.go`, `deploy/Dockerfile`, `Makefile`, `.github/workflows/ci.yml`, `scripts/e2e-checks.sh` — Depends on: T005, T010, T014 — Parallel group: E
  - Tests: `TestREQ046_SecurityHeadersOnUI`, `TestREQ046_HSTSOnlyOverHTTPS`, `TestREQ055_SPAFallbackExcludesAPIPaths`, e2e step `REQ-046: / serves CSP headers`
- [ ] T018 — Gateway skeleton: `/v1` mux mounted in `main.go`; `openai` error writer + list types; `gateway/errors.go` status table (incl. `BlockedError → 502 upstream_blocked`); bearer-only auth (cookies ignored, no cache, DB error → 503); 2 MB body limit → 413; `GET /v1/models` — REQ: REQ-007, REQ-008, REQ-009, REQ-011, REQ-012, REQ-013, REQ-032 — Files/area: `internal/gateway/server.go`, `internal/gateway/auth.go`, `internal/gateway/errors.go`, `internal/gateway/models.go`, `internal/openai/errors.go`, `cmd/themslim/main.go` — Depends on: T013, T015, T006 — Parallel group: E
  - Tests: `TestREQ007_ListsEnabledModelsOpenAIFormat`, `TestREQ008_ErrorShape`, `TestREQ009_StatusMappingTable`, `TestREQ011_TokenDBErrorReturns503`, `TestREQ012_CookieAndSessionIgnoredOnV1`, `TestREQ013_BodyOver2MBReturns413`, `TestREQ032_RevokedTokenRejectedNextRequest`
- [ ] T019 — Password change: `adminapi/password.go` (verify current, min 12 chars, argon2id, delete all other sessions) — REQ: REQ-041 — Files/area: `internal/adminapi/password.go` — Depends on: T011 — Parallel group: E
  - Tests: `TestREQ041_MinLength12`, `TestREQ041_ChangeEndsOtherSessions`, `TestREQ041_WrongCurrentPasswordRejected`

### Wave F

- [ ] T020 — Chat sync path: `gateway/chat.go` (validate → route by model table → registry → adapter → response with client-facing `model`); `internal/providers` (Adapter, typed errors, registry failing closed, `Probe`); stub `openaicompat/adapter.go` + `anthropic/adapter.go` (`ErrNotImplemented` → 503); `providers/mock/adapter.go` (sync + failure models); **central `gateway/redact.go`** (plan §3.2) — REQ: REQ-006, REQ-010, REQ-011, REQ-022, REQ-001, REQ-052 — Files/area: `internal/gateway/chat.go`, `internal/gateway/redact.go`, `internal/gateway/server.go`, `internal/providers/` (incl. stubs), `internal/providers/mock/adapter.go` — Depends on: T018, T016, T012, T007 — Parallel group: F
  - Tests: `TestREQ006_RoutesByModelTableNotPrefix`, `TestREQ006_UnknownOrDisabledModel404`, `TestREQ011_UnknownProviderTypeReturns503`, `TestREQ011_UndecryptableKeyReturns503NoForward`, `TestREQ011_ModelDBErrorReturns503`, `TestREQ022_MockFixedAnswerAndTokens`, `TestREQ022_MockFailureModels`, `TestREQ022_MockDisabledFlagReturns503`, `TestREQ010_RedactsExactKeySubstringsAndPatterns`, `TestREQ010_TruncatesTo1KBUTF8Safe`, `TestREQ001_SyncResponseUsesClientFacingModel`, `TestREQ052_DeletedModelRejectedNextRequest`
- [ ] T021 — UI shell + Login + Account: router with **all feature-1 routes and sidebar entries** (placeholder pages for providers/models/clients); ported Sidebar, PageFrame, Toggle; AuthGuard (rewrite); login page (ported look, **no dev prefill**); password page; logout; plain-HTTP warning banner; inline SVG icons; frontend-design pass; update ADR-0007 rows — REQ: REQ-050, REQ-041, REQ-047, REQ-055 — Files/area: `web/src/app/`, `web/src/components/` (Sidebar, PageFrame, Toggle, Icons), `web/src/pages/login/`, `web/src/pages/account/`, `web/src/pages/*/Placeholder` — Depends on: T010, T014, T019 — Parallel group: F
  - Tests: `it('REQ-050: login success navigates to /providers')`, `it('REQ-050: wrong password shows error')`, `it('REQ-050: login fields are not prefilled')`, `it('REQ-041: rejects password under 12 chars')`, `it('REQ-047: banner on http non-local, hidden on localhost/https')`, `it('REQ-055: guard redirects to /login without session')`
- [ ] T022 — Fake upstreams (test infrastructure): `test/fakeupstream/openai` and `…/anthropic` handlers with scripted scenarios (OK, error status, key echoed in error, slow first byte, idle stream, oversized body/event, mid-stream drop, redirect, header recorder; Anthropic `message_start`/`message_delta` usage); `test/fakeupstream/cmd` binary + `Dockerfile` for E2E — REQ: — (enables REQ-004, 005, 010, 014, 015, 016, 021, 025e, 026) — Files/area: `test/fakeupstream/` — Depends on: T001 — Parallel group: F
  - Tests: `TestFakeUpstream_Scenarios` (self-test; no REQ of its own)

### Wave G

- [ ] T023 — Streaming core: `gateway/stream.go` (SSE writer, flush, `X-Accel-Buffering: no`, final usage chunk, `[DONE]`, mid-stream error event via `RedactUpstream` without `[DONE]`, idle 60 s / total 10 min, disconnect cancels); `providers/mock/stream.go` (+ `mock-slow-stream`) — REQ: REQ-003, REQ-004, REQ-005, REQ-014, REQ-016, REQ-022 — Files/area: `internal/gateway/stream.go`, `internal/providers/mock/stream.go` — Depends on: T020 — Parallel group: G
  - Tests: `TestREQ003_SSEChunkFormatEndsWithDone`, `TestREQ004_StreamAlwaysEndsWithUsage`, `TestREQ005_MidStreamFailureErrorEventNoDone`, `TestREQ014_StreamIdleTimeout`, `TestREQ014_StreamMaxDuration`, `TestREQ016_ClientDisconnectCancelsUpstream`, `TestREQ022_MockSlowStream`
- [ ] T024 — UI Providers page: list, add/edit (type, name, base URL, write-only key, allow-local toggle), masked key, test button, delete with 409 message, mock labelled "test only" and offered only when enabled; frontend-design pass — REQ: REQ-051, REQ-022, REQ-024, REQ-025d, REQ-027, REQ-028 — Files/area: `web/src/pages/providers/` — Depends on: T021, T012 — Parallel group: G
  - Tests: `it('REQ-051: add/edit/test/delete provider')`, `it('REQ-024: key input write-only and masked')`, `it('REQ-022: mock labelled test only, hidden when disabled')`, `it('REQ-027: test button shows OK or error')`, `it('REQ-028: shows in-use message on 409')`, `it('REQ-025d: allow-local toggle sent')`
- [ ] T025 — UI Models page: list, add/edit (provider select, upstream ID), enable toggle, delete, duplicate-name error; frontend-design pass — REQ: REQ-052 — Files/area: `web/src/pages/models/` — Depends on: T021, T015 — Parallel group: G
  - Tests: `it('REQ-052: create, toggle, delete model')`, `it('REQ-052: duplicate name error')`

### Wave H

- [ ] T026 — OpenAI-compatible adapter, sync: replaces `openaicompat/adapter.go`; netguard client; auth header; 120 s first byte; 10 MB body cap; typed errors (status, timeout, too large, blocked) — REQ: REQ-020, REQ-001, REQ-009, REQ-010, REQ-014, REQ-015, REQ-025b, REQ-025c, REQ-025e, REQ-026 — Files/area: `internal/providers/openaicompat/adapter.go`, `test/integration/gateway_openai_sync_test.go` — Depends on: T020, T009, T022 — Parallel group: H
  - Tests: `TestREQ020_OpenAICompatibleSync`, `TestREQ001_SyncChatValidatesAgainstOpenAPI`, `TestREQ009_Upstream429Returns502`, `TestREQ010_UpstreamErrorKeyRedactedInResponse`, `TestREQ014_FirstByteTimeoutReturns504`, `TestREQ015_UpstreamBodyOver10MBReturns502`, `TestREQ025b_EveryRequestDialChecked`, `TestREQ025c_ProductionClientBlocksLoopback`, `TestREQ025e_UpstreamRedirectReturns502`, `TestREQ026_ClientAuthAndCookiesNotForwarded`
- [ ] T027 — Anthropic adapter, sync: replaces `anthropic/adapter.go`; system → `system`; default `max_tokens` 4096; `stop_reason` → `finish_reason`; usage mapping; `x-api-key` + `anthropic-version`; caps — REQ: REQ-021, REQ-021a, REQ-021b, REQ-021d, REQ-021e, REQ-010, REQ-015, REQ-026 — Files/area: `internal/providers/anthropic/adapter.go`, `internal/providers/anthropic/translate.go`, `test/integration/gateway_anthropic_sync_test.go` — Depends on: T020, T009, T022 — Parallel group: H
  - Tests: `TestREQ021a_SystemMessagesToSystemField`, `TestREQ021b_DefaultMaxTokens`, `TestREQ021d_StopReasonMapping`, `TestREQ021e_UsageMapping`, `TestREQ010_AnthropicErrorRedacted`, `TestREQ015_AnthropicBodyOver10MBReturns502`, `TestREQ026_AnthropicHeaderAllowList`
- [ ] T028 — UI Clients page + ConnectPanel: create (token-once panel, copy with fallback), list with prefix and revoked state, rename, revoke; ConnectPanel (ported + merged) with curl, Python `openai` SDK, JS `openai` SDK using `public_url` + `/v1`; frontend-design pass; update ADR-0007 rows — REQ: REQ-053, REQ-054, REQ-030 — Files/area: `web/src/pages/clients/`, `web/src/components/ConnectPanel.tsx`, `web/src/components/Badge.tsx` — Depends on: T021, T013 — Parallel group: H
  - Tests: `it('REQ-053: token shown once with copy button')`, `it('REQ-053: rename, revoke, prefix shown')`, `it('REQ-054: curl, Python SDK, JS SDK snippets use public_url + /v1')`, `it('REQ-030: list shows revoked state')`

### Wave I

- [ ] T029 — OpenAI-compatible adapter, streaming: `openaicompat/stream.go` (forces `include_usage`, SSE reader 1 MB/event, chunk pass-through with client-facing model) — REQ: REQ-003, REQ-004, REQ-005, REQ-015, REQ-016 — Files/area: `internal/providers/openaicompat/stream.go`, `test/integration/gateway_openai_stream_test.go` — Depends on: T023, T026 — Parallel group: I
  - Tests: `TestREQ003_OpenAICompatStreamChunks`, `TestREQ004_OpenAICompatForcesIncludeUsage`, `TestREQ005_OpenAIUpstreamDropMidStream`, `TestREQ015_StreamEventOver1MBErrorEvent`, `TestREQ016_OpenAIDisconnectCancelsUpstream`
- [ ] T030 — Anthropic adapter, streaming: `anthropic/stream.go` (event → chunk translation, `finish_reason`, usage from `message_start` + `message_delta`) — REQ: REQ-021c, REQ-021d, REQ-021e, REQ-003, REQ-004, REQ-005, REQ-010, REQ-014, REQ-016 — Files/area: `internal/providers/anthropic/stream.go`, `test/integration/gateway_anthropic_stream_test.go` — Depends on: T023, T027 — Parallel group: I
  - Tests: `TestREQ021c_StreamEventsToOpenAIChunks`, `TestREQ021d_StreamFinishReason`, `TestREQ004_AnthropicStreamUsageChunk`, `TestREQ003_AnthropicStreamEndsWithDone`, `TestREQ005_AnthropicErrorEventNoDone`, `TestREQ010_AnthropicStreamErrorRedacted`, `TestREQ014_AnthropicStreamIdleTimeout`, `TestREQ016_AnthropicDisconnectCancelsUpstream`
- [ ] T031 — `install.sh`: accepts `--public-url` / prompts (default `http://<host>:<port>`), `--non-interactive`; creates the secrets file once (`chmod 600`, never overwritten: `MASTER_KEY`, `POSTGRES_PASSWORD`); builds the image locally with `BUILD_SHA=$(git rev-parse HEAD)`; `docker compose up -d --wait`; `themslim admin init`; prints URL, first password, `MASTER_KEY` backup reminder and the `TRUSTED_PROXIES` note; `scripts/test-install.sh`; CI `e2e` v3 (install twice) — REQ: REQ-060, REQ-040 — Files/area: `install.sh`, `scripts/test-install.sh`, `deploy/docker-compose.yml`, `.github/workflows/ci.yml` — Depends on: T017, T008 — Parallel group: I
  - Tests: `test-install.sh` steps `REQ-060: secrets file 600 and unchanged on rerun`, `REQ-060: prints URL and password once`, `REQ-060: PUBLIC_URL default and flag`, `REQ-040: second run prints no password`

### Wave J

- [ ] T032 — Provider test endpoint: `adminapi/providers_test_endpoint.go` → `providers.Probe` through netguard; result redacted with `RedactUpstream` — REQ: REQ-027, REQ-025, REQ-010 — Files/area: `internal/adminapi/providers_test_endpoint.go`, `test/integration/provider_test_endpoint_test.go` — Depends on: T026, T027 — Parallel group: J
  - Tests: `TestREQ027_ProviderTestOK`, `TestREQ027_ProviderTestClearRedactedError`, `TestREQ025_TestEndpointAppliesSSRFRules`
- [ ] T033 — Observability: `gateway/log.go` (one JSON line per call; error code only, never raw upstream text); `internal/metrics` (Prometheus on `METRICS_ADDR`, model label from the table else `unknown`, no tokens/IPs) wired in `main.go`; full-flow log-secrecy tests — REQ: REQ-034, REQ-063, REQ-064, REQ-024 — Files/area: `internal/gateway/log.go`, `internal/metrics/`, `cmd/themslim/main.go`, `test/integration/logsecrets_test.go` — Depends on: T029, T030 — Parallel group: J
  - Tests: `TestREQ034_OneLogLinePerCall`, `TestREQ034_NoPromptOrResponseText`, `TestREQ063_MetricsOnSeparatePort`, `TestREQ063_UnknownModelLabel`, `TestREQ063_NoSecretsInLabels`, `TestREQ064_NoSecretsInLogsFullFlow`, `TestREQ064_RawUpstreamErrorNotLogged`, `TestREQ024_ProviderKeyNeverLogged`

### Wave K

- [ ] T034 — `scripts/smoke.sh`: the 10 steps of REQ-071 (step 1 compares `/version` to `EXPECTED_SHA`, default `git rev-parse HEAD`); clients named `smoke-<ts>`; cleanup via trap (delete model + provider; client cleanup per **OWNER DECISION S**: if (a), add the test-only `DELETE /api/admin/clients/{id}` present only when `ENABLE_MOCK_PROVIDER=true`); `deploy/docker-compose.test.yml` (mock on); CI `e2e` v4 — REQ: REQ-071 — Files/area: `scripts/smoke.sh`, `deploy/docker-compose.test.yml`, `.github/workflows/ci.yml` (+ if S=(a): `api/openapi.yaml`, `internal/adminapi/clients_testonly.go`) — Depends on: T031, T023, T020 — Parallel group: K
  - Tests: smoke steps `REQ-071.1` … `REQ-071.10` (+ if S=(a): `TestREQ071_TestOnlyClientDeleteAbsentWhenMockDisabled`)
- [ ] T035 — Docs as built: `docs/architecture.md`; `docs/install.md` (TLS reverse proxy with SSE buffering off, `TRUSTED_PROXIES` and the lockout warning, plain-HTTP banner, `MASTER_KEY` backup, Postgres backup, uptime check on `/readyz`, Ollama via a private address); `docs/api/` via redocly (dev-only); `docs/STATE.md`; `scripts/doccheck.sh` — REQ: REQ-065, REQ-047, REQ-060 — Files/area: `docs/`, `scripts/doccheck.sh` — Depends on: T031 — Parallel group: K
  - Tests: doccheck steps `REQ-065: install guide has uptime check`, `REQ-047: install guide has TLS proxy and TRUSTED_PROXIES`, `REQ-060: install guide warns to back up MASTER_KEY`

### Final (sequential)

- [ ] T036 — Acceptance 3: `scripts/sdk_check.py` (official `openai` Python SDK, pinned in `scripts/requirements-e2e.txt`) against the mock and against the fake Anthropic container (compose test overlay; provider with allow-local on a private Docker network), sync + stream, token counts asserted; CI `e2e` v5 — REQ: REQ-001, REQ-003, REQ-004, REQ-021e, REQ-025d — Files/area: `scripts/sdk_check.py`, `scripts/requirements-e2e.txt`, `deploy/docker-compose.test.yml`, `.github/workflows/ci.yml` — Depends on: T034, T029, T030, T022 — Parallel group: seq
  - Tests: `test_REQ001_sdk_sync_mock`, `test_REQ003_REQ004_sdk_stream_usage_mock`, `test_REQ021e_sdk_sync_and_stream_fake_anthropic`, `test_REQ025d_fake_anthropic_via_allow_local`
- [ ] T037 — Browser test under the real CSP: Playwright (Chromium) against the built image: every page loads with no CSP violation or console error; login, add mock provider, add model, create client (token once, copy), connect panel shows the server address, revoke; e2e step scanning `docker compose logs` for secrets created during the run; upload logs on failure; CI `e2e` v6 — REQ: REQ-046, REQ-050, REQ-051, REQ-052, REQ-053, REQ-054, REQ-064 — Files/area: `web/e2e/`, `web/playwright.config.ts`, `scripts/e2e-checks.sh`, `.github/workflows/ci.yml` — Depends on: T036, T024, T025, T028 — Parallel group: seq
  - Tests: `REQ-046: no CSP violations on any page`, `REQ-050: login`, `REQ-051: add mock provider`, `REQ-052: add model`, `REQ-053: create client, token shown once`, `REQ-054: connect panel shows server address`, e2e step `REQ-064: no secrets in container logs`
- [ ] T038 — Final gate: `req-uncovered.txt` must be empty (the script asserts it); reviewer agent security checklist (REQ-010, 011, 012, 023–026, 031–033, 041–047, 064); STATE.md updated; **owner actions listed in the PR**: branch protection on `main` with required checks, `ANTHROPIC_API_KEY` repo secret (Claude review workflow), manual install + smoke on a clean VM (Acceptance 2), TLS reverse proxy set up per the install guide, offline `MASTER_KEY` backup, a named maintenance owner (OWNER DECISION M) — REQ: REQ-070 — Files/area: `scripts/req-coverage.sh`, `specs/001-core-gateway/req-uncovered.txt`, `.github/workflows/ci.yml`, `docs/STATE.md` — Depends on: all — Parallel group: seq
  - Tests: `TestREQ070_AllowListEmpty`

**Total: 38 tasks** — 4 sequential foundation tasks, 11 parallel waves (A–K, 2–3 tasks each), 3 sequential final tasks.

## Parallelism

| Wave | Tasks | Why they are safe together |
|---|---|---|
| seq | T001 → T002 → T003 → T004 | foundation; every later task relies on CI, DB and server |
| A | T005, T006, T007 | `deploy/` + ci e2e · `api/` + `adminapi/` stubs + Makefile + main · `secretbox/`, `keys/` |
| B | T008, T009, T010 | migration 00002 + `password/` + main · `netguard/` · `web/` + Makefile `ui` |
| C | T011, T012, T013 | `adminauth/session` + `auth.go` + `server.go` · migration 00003 + `providers.go` · migration 00004 + `clients.go` (merge T012 first) |
| D | T014, T015, T016 | `adminauth/csrf` + `httpx/proxy` + `server.go` · `models.go` · `openai/chat.go` + `gateway/validate.go` |
| E | T017, T018, T019 | `internal/web` + headers + Dockerfile + ci + Makefile · `gateway/` skeleton + main · `password.go` |
| F | T020, T021, T022 | `gateway/chat`, `redact` + `providers/` · `web/src/app`, login, account, router · `test/fakeupstream/` |
| G | T023, T024, T025 | `gateway/stream` + `mock/stream` · UI providers · UI models |
| H | T026, T027, T028 | `openaicompat/adapter` · `anthropic/adapter` · UI clients |
| I | T029, T030, T031 | `openaicompat/stream` · `anthropic/stream` · `install.sh` + ci |
| J | T032, T033 | `providers_test_endpoint.go` · `gateway/log` + `metrics/` + main |
| K | T034, T035 | `smoke.sh` + ci · `docs/` |
| seq | T036 → T037 → T038 | each edits the `e2e` job; T038 needs everything |

## REQ → task coverage

| REQ | Tasks | | REQ | Tasks |
|---|---|---|---|---|
| REQ-001 | T016, T020, T026, T036 | | REQ-025d | T009, T012, T024, T036 |
| REQ-002 | T016 | | REQ-025e | T009, T026 |
| REQ-003 | T023, T029, T030, T036 | | REQ-026 | T009, T026, T027 |
| REQ-004 | T023, T029, T030, T036 | | REQ-027 | T024, T032 |
| REQ-005 | T023, T029, T030 | | REQ-028 | T012, T024 |
| REQ-006 | T020 | | REQ-030 | T013, T028 |
| REQ-007 | T018 | | REQ-031 | T013 |
| REQ-008 | T006, T018 | | REQ-032 | T018 |
| REQ-009 | T018, T026 | | REQ-033 | T013, T014 |
| REQ-010 | T020, T026, T027, T030, T032 | | REQ-034 | T033 |
| REQ-011 | T018, T020 | | REQ-040 | T008, T031 |
| REQ-012 | T014, T018 | | REQ-041 | T008, T019, T021 |
| REQ-013 | T001, T018 | | REQ-042 | T008 |
| REQ-014 | T001, T023, T026, T030 | | REQ-043 | T011 |
| REQ-015 | T001, T026, T027, T029 | | REQ-044 | T011, T014 |
| REQ-016 | T023, T029, T030 | | REQ-045 | T007, T010, T014 |
| REQ-020 | T012, T026 | | REQ-046 | T017, T037 |
| REQ-021 | T012, T027 | | REQ-047 | T014, T021, T035 |
| REQ-021a | T027 | | REQ-050 | T021, T037 |
| REQ-021b | T027 | | REQ-051 | T024, T037 |
| REQ-021c | T030 | | REQ-052 | T015, T020, T025, T037 |
| REQ-021d | T027, T030 | | REQ-053 | T028, T037 |
| REQ-021e | T027, T030, T036 | | REQ-054 | T028, T037 |
| REQ-022 | T012, T020, T023, T024 | | REQ-055 | T006, T010, T017, T021 |
| REQ-023 | T001, T007, T012 | | REQ-060 | T031, T035 |
| REQ-024 | T012, T024, T033 | | REQ-061 | T003 |
| REQ-025 | T009, T012, T032 | | REQ-062 | T004, T005 |
| REQ-025a | T009, T012 | | REQ-063 | T005, T033 |
| REQ-025b | T009, T026 | | REQ-064 | T004, T008, T033, T037 |
| REQ-025c | T009, T026 | | REQ-065 | T035 |
| | | | REQ-066 | T005 |
| | | | REQ-070 | T001, T002, T017, T038 |
| | | | REQ-071 | T034 |

Every REQ-ID and sub-ID in `spec.md` has at least one task and a named test. Limits:
- **REQ-065** is checked by a doc test only (the section exists); the uptime check itself runs outside theM-slim.
- **REQ-060** (clean server) and **REQ-047** (real TLS proxy) are partly manual: owner actions in T038.
- **T022** is test infrastructure with no REQ of its own.
