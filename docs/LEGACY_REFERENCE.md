# Legacy reference (../theM-legacy) — READ ONLY

> **DRAFT (2026-12-29, by Claude, not yet reviewed by the owner).**
> Legacy HEAD at time of reading: `d86ee83d` (2026-11-15). ~2,060 commits between 2026-06-28 and 2026-11-15.
> Read: `README.md`, `CLAUDE.md`, `docs/CURRENT.md`, all of `docs/architecture/` (17 files), `deploy/slim/` (compose, install, migrate, smoke), `docs/plans/slim-edition-plan.md`, `docs/plans/slim-ui-design.md`, all of `docs/lessons/` (11 files).
> `docs/LESSONS.md` does **not exist**. The lessons are in `docs/lessons/<area>.md`, plus an archived `docs/_archive/lessons-learned.md` (not read).
> Nothing here was run. Every claim comes from **reading docs**, and most legacy docs say they were "verified by reading code, not run live". Treat anything not quoted with a source as UNKNOWN.

## What the slim version was meant to be
- Source: `deploy/slim/docker-compose.yml:1`: "the-M Slim — AI control tower (LLM gateway, policies, PII/usage monitoring). No Temporal, no workers."
- Source: `slim-edition-plan.md §1`: companies point apps at the-M instead of at OpenAI/Anthropic. The-M decides who may call which model, scans for PII, tracks tokens and cost, and shows it all in a dashboard. One machine, one install command.
- **One organization per install** (`slim-edition-plan.md §14`, `auth-and-roles.md:94`).
- In legacy, Slim was **a distribution of the same codebase** (same images, `THE_M_EDITION=slim`, UI menu hidden), **not a separate product** (`slim-edition-plan.md §2`). The API was not restricted by edition (`frontend.md:55`).
- Built 2026-11-04 → 2026-11-15 (git log, 36 slim commits).

## Components in slim (and what each does)
From `deploy/slim/docker-compose.yml`:

| Container | Role |
|---|---|
| postgres 16 | all data (multi-tenant schema with RLS, ~160 KB baseline SQL) |
| redis 7 | policy cache, rate limits, sessions |
| migrate (one-shot) | creates DB roles, applies baseline + newer migrations, creates the first admin and the company tenant |
| auth (Go) | login, JWT, OIDC SSO |
| bridge (Go) | admin API + LLM gateway `/{org}/llm/v1/chat/completions` + usage API |
| mcp (Go) | MCP server registry + health checks (no consumer in the gateway path) |
| frontend (Next.js 16) | Control Tower dashboard, Clients, Policies, Requests, AI Setup, Organization/SSO |
| traefik v3.6 | reverse proxy, TLS (http / own cert / ACME), no Docker socket |

Measured idle RAM: ~128 MB for 6 containers (`slim-edition-plan.md §12`).

## What worked / what was unfinished
**Worked (per legacy docs and smoke tests, not re-run by us):**
- Gateway call with a per-client token → provider → request logged (`api-smoke.py`). E2E gateway test 31/31 after fixes (`slim-edition-plan.md §16`).
- Enforced: model allow-list, aliases, max tokens, **one** monthly USD budget per tenant (`llm-gateway.md:52`).
- Fresh install on an empty DB via `install.sh` + `migrate.sh` (idempotent).
- Usage + summary API, Control Tower dashboard (U1–U3), SSO against a test Keycloak, single-company enforcement.
- Per-end-customer usage via `X-External-User` (enduser-e2e 14/14).

**Unfinished or broken:**
- **PII scan was never wired into the gateway** (`slim-edition-plan.md §9, §10`), although the compose header advertises it.
- Cost uses a static, stale rate card. Budgets are tenant-wide only, with a check-then-spend race (`llm-gateway.md` gaps 4–5).
- Policy schema much richer than what is enforced ("everything else is stored but not enforced", `llm-gateway.md:52`).
- Gateway SSRF via tenant-set `base_url` (gap 6). Tokens have no expiry or revoke flag (gap 10). Fail-open on DB errors.
- Auth gaps: logout not honoured at the bridge, ID token claims not validated, no brute-force protection, refresh token not rotated (`auth-and-roles.md:98-104`).
- MCP internal API unauthenticated (`mcp-service.md:72`).
- UI items U4/U5 (first-run checklist, Usage & Cost page, PII field), SSO test button, backup/upgrade scripts, image registry in CI.
- `docs/CURRENT.md`: 121 code findings backlog, "none fixed"; `docs-lint` CI "never run on GitHub".

## Worth learning from (ideas, not code)
- **Product shape of slim:** the Control Tower questions (who calls which model and what it costs, what got blocked, is it healthy, can I set a rule, can I connect an app in 2 minutes) (`slim-ui-design.md §1`).
- **One-command installer** with idempotent secrets and migrations, and the first admin password printed once.
- **Smoke tests that clean up after themselves**; a fake OpenAI-compatible upstream for E2E gateway tests.
- **Mock provider** so tests need no real key.
- Plain-language SSO setup UX (`slim-ui-design.md §10`), if SSO enters scope.
- Measured RAM per container recorded in the plan.

## Do differently this time
Source: `docs/lessons/*` + architecture "Known gaps".
1. **Integration tests against a real Postgres by default.** Mock-only tests hid NOT NULL, GRANT and ON CONFLICT bugs (`lessons/database-schema.md`).
2. **Tests must exercise shipped code**, including one real E2E smoke test per feature (`lessons/events-streams-ws.md:165-193`).
3. **CI is required, minimal and watched.** Legacy CI rotted silently (`lessons/testing-ci.md:10-32`). Frontend had no lint, build or tests in CI (`frontend.md`).
4. **"Running == built commit" check**, such as a build SHA on `/health`. Stale containers were the biggest time sink (`lessons/infra-docker.md`).
5. **Migration runner from day one.** Legacy had 125 hand-applied SQL files and no reliable fresh install until November.
6. **Fail closed.** Unknown kinds raise errors. Fail-open only as an explicit, logged decision (`lessons/guards-middleware.md:122`).
7. **Single-tenant data model.** No RLS layer, no tenant slug in URLs, unless the owner decides otherwise.
8. **Enforce what you store.** No policy fields that are saved but not enforced.
9. **One credential type per purpose and one role system.** Legacy had 4 credential types and 2 role systems.
10. **Redis only if needed, never for durable state.** Legacy used an LRU cache for durable state.
11. **A "known limitation" needs an owner and a verdict**, or it becomes a ticket.
12. **No secrets in the repo.** `CURRENT.md` records committed tokens (F-91, F-94, F-110) and a decision not to rotate them.
13. **Keep the frontend small.** The legacy frontend had ~39k lines, a 1,348-line hand-maintained types file, and many files over the 400-line rule.

## Candidate pieces to port later (each needs a justification + test + ADR)
| Piece | Why needed | Status |
|---|---|---|
| Installer flow (secrets once, idempotent re-run, ACME/cert/http) — idea only | v1 DoD requires one-command install | idea; rewrite |
| Fake OpenAI-compatible upstream for E2E tests — idea only | gateway E2E without real keys | idea; rewrite |
| OpenAI-style streaming usage handling (usage-after-finish chunk) | legacy recorded 0 tokens until fixed (F-141..145) | UNKNOWN; read code before deciding |
| Control Tower tile set and queries | v1 usage view | idea |
| OIDC SSO | only if PRODUCT.md puts SSO in v1 | UNKNOWN; hand-rolled with validation gaps, prefer a vetted library |
