# ADR-0005: Libraries, OpenAPI codegen and test tooling for feature 1
- Status: proposed
- Date: 2026-12-30
- Related: specs/001-core-gateway/plan.md (§7, §8, §9, §10), REQ-055, REQ-061, REQ-063, REQ-070; ADR-0002, ADR-0004, ADR-0006, ADR-0007

## Context
Feature 1 is the first code in the repo. ADR-0002 fixes Go + Postgres in one service. ADR-0004 fixes a React SPA embedded in the binary, with API types generated from OpenAPI. CLAUDE.md forbids dependencies outside an approved plan. Legacy lessons: hand-maintained API types (a 1,352-line `apiTypes.ts`), DB-mocked tests that hid real bugs, CI that rotted, and a frontend that was never built in CI.
The versions below were **not verified** (no internet during planning). Every version is UNKNOWN and is pinned by the task that adds it.

## Decision
Prefer the Go standard library. Add a small, widely used library only where it removes real work.

**Go runtime**
| Need | Choice |
|---|---|
| Router | stdlib `net/http.ServeMux` (Go ≥ 1.22 patterns) |
| Postgres | `jackc/pgx/v5` (pgxpool); hand-written SQL in `internal/store` |
| Migrations | `pressly/goose/v3`, SQL files in `embed.FS`, run at startup, **strict order** (no out-of-order) |
| Password hashing | `golang.org/x/crypto/argon2` (argon2id) |
| Key derivation | `golang.org/x/crypto/hkdf`, or stdlib `crypto/hkdf` if the Go version has it (UNKNOWN) |
| Encryption / MAC | stdlib AES-256-GCM, `crypto/hmac` |
| Logging / CLI | stdlib `log/slog` (JSON) with a redacting handler; `flag` |
| Metrics | `prometheus/client_golang` |

**API contract (single source: `api/openapi.yaml`, OpenAPI 3.0.3)**
| Output | Tool |
|---|---|
| Go admin API server interface + types | `oapi-codegen/v2` (std-http, strict) → `internal/adminapi/gen.go` |
| TS types + typed client | `openapi-typescript` → `web/src/api/schema.d.ts`; `openapi-fetch` at runtime |
| Contract tests | `getkin/kin-openapi` validates real responses against the file |
| Gateway `/v1` Go types | hand-written in `internal/openai` (SSE + content unions), checked by contract tests |
| API reference HTML + spec lint | `@redocly/cli` (**dev-only**, never in the image) |

CI regenerates the Go and TS code and fails on any diff.

**UI:** Vite, React, TypeScript, `react-router`, Tailwind CSS v4 (`@tailwindcss/vite`). No state library, no data-fetching library, no axios, no icon font. Node version pinned in `.nvmrc`; Node is needed at build time only.

**Quality tooling**
| Area | Choice |
|---|---|
| Go lint / vulnerabilities | `golangci-lint`; `govulncheck` |
| TS checks | ESLint 9 + `typescript-eslint` + `eslint-plugin-react-hooks`; `tsc --noEmit`; `npm audit --omit=dev` |
| UI tests | Vitest + Testing Library + user-event + jsdom |
| Go integration tests | real Postgres (CI service container, `TEST_DATABASE_URL`, `REQUIRE_DB=1`), never a mocked DB; template database per package |
| Fake providers | fake OpenAI-compatible and Anthropic upstreams written in Go (`test/fakeupstream`), also run as a test-only container |
| Browser | `@playwright/test`, Chromium only, dev-only: the built app under the real CSP (T037) |
| Secret scan | `gitleaks` CLI (pinned), full history; `.gitleaks.toml` allows only `testdata/` fakes |
| Shell lint | `shellcheck` |
| E2E | `install.sh` + `scripts/smoke.sh` (bash, curl, jq) + `scripts/sdk_check.py` (official `openai` Python SDK, pinned, CI only) |
| Dependency upkeep | Dependabot (gomod, npm, github-actions, docker) |

**Container:** multi-stage build (node → go → `distroless/static:nonroot`); the `themslim healthcheck` subcommand replaces curl.

**Legacy UI reuse** is recorded separately in ADR-0007.

## Alternatives considered
- **chi / gin / echo**: rejected; the stdlib mux now covers method + path params.
- **sqlc**: deferred; 5 tables do not justify another codegen step. Revisit when queries grow (feature 3).
- **golang-migrate**: also fine; goose was chosen for its simpler embedded-library use.
- **testcontainers-go**: rejected for now; a CI service container + `TEST_DATABASE_URL` is simpler and needs no Docker inside tests.
- **openapi-generator / orval**: rejected; heavy generated runtime. Types-only + `openapi-fetch` is the smallest option.
- **Generating the gateway server from OpenAPI too**: rejected; SSE streaming and strict unknown-field rejection (REQ-002) need hand-written handlers.
- **Provider SDKs** (OpenAI, Anthropic Go SDKs): rejected; hand-written adapters keep full control of headers (REQ-026), caps and streams.
- **zustand, TanStack Query, axios** (legacy deps): rejected; six pages need none of them.
- **gitleaks GitHub Action**: avoided; it needs a licence for organisation repos (UNKNOWN whether this repo is one).

## Consequences
- Few runtime dependencies (pgx, goose, x/crypto, client_golang, plus generated code); easy to audit.
- API changes start in `openapi.yaml`; Go and TS cannot drift without CI failing (fixes the legacy `apiTypes.ts` problem).
- The build needs Node and the codegen tools; the runtime does not. Python and Playwright are CI-only.
- Integration tests need Postgres locally (`make db-up`).
- Every version is pinned and verified by the task that introduces it; any later library needs a plan entry or a new ADR.
