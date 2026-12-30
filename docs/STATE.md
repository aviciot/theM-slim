# Project state

_Last updated: 2026-12-30 by claude_

## Where we are
Feature 1 (core gateway) is specified and planned. **T004 (HTTP server) is implemented and reviewed, in a PR waiting for CI (not ticked until CI is green).** T001 (Go skeleton), T002 (real CI) and T003 (`internal/db`, #19, `71f6e5c`) are merged to `main` (3 of 38 tasks), CI on `main` is green.** After T004 merges, next is T005 (container v1).

## Done
- **T004 implemented, awaiting CI (not yet 4/38):** `internal/httpx` (request ID always server-generated, panic recovery that skips the error body once headers are written, access log without query string, `/healthz`, `/readyz` DB ping with generic 503 body, `/version`), `internal/logx` (JSON slog; redaction by whole word, known compounds and secret-named groups), `serve` now listens and shuts down gracefully (30 s), `themslim healthcheck` (GET `/readyz` on `LISTEN_ADDR`, no proxy, no redirects; malformed address fails). REQ-062 and REQ-064 removed from `req-uncovered.txt` (8 covered, 55 allow-listed). Reviewer: no blocking findings; should-fix items fixed. Integration tests ran locally against Postgres 18.7 via the Windows docker client; CI has not run yet. Left open (nits): 30 s shutdown vs 10 min streams; no `ReadTimeout` (T006+ handlers need `MaxBytesReader`/deadlines); 404/405 are plain text until T006 defines the error schema; `/readyz` does not check migrations (spec silent; `serve` migrates before listening). Security headers, trusted-proxy IP and no-store middleware (plan §1 `httpx`) are not done.
- **T003 done (3/38), merged in #19 (2026-12-30):** `internal/db` (pgx v5.14.1, goose v3.30.2, strict-order migrations, embedded `00001_init.sql` that checks `gen_random_uuid`), `internal/testutil/testdb` (template DB per test binary; skips only when `TEST_DATABASE_URL` is unset, `REQUIRE_DB=1` makes that a failure, a set-but-unusable URL always fails), `serve` subcommand (migrates, exits non-zero on failure, then, until T004, returned 0). REQ-061 removed from `req-uncovered.txt` (6 covered, 57 allow-listed). 13 `TestREQ061_*` tests pass in CI (`go-integration`, Postgres 18.7). Reviewer: no blocking findings; all should-fix and nits fixed. **High-risk flag:** touches `.github/` (only `cache-dependency-path` go.mod → go.sum, two places).
- Not verified: `testdb` against a Postgres that is up but rejects credentials; `make db-up` itself (see blockers).
- Repo on GitHub: https://github.com/aviciot/theM-slim (**public** since 2026-12-30, owner decision; can be made private later).
- `main` is protected: changes only through a PR, no force push, no deletion, applies to admins too. **Required status checks (set 2026-12-30):** `go (lint, test, govulncheck)`, `go-integration (Postgres)`, `secret-scan (gitleaks, shellcheck, .gitignore)`, `req-coverage (enforcing)`. If a job is renamed, update the protection or merges block. "Branch must be up to date" is not required.
- **Merge protocol (PR #16, `CLAUDE.md` "Merging a PR"):** Claude may merge (`--squash`) only after checking by command, sending the owner a plain-words brief, and getting an explicit yes for that PR. Never bypasses protection. A PR changing that protocol is merged only on the owner's explicit yes.
- **CI proves tests ran (PR #15):** `scripts/req-tests-ran.sh` fails CI if a `TestREQ*` test was missing, skipped or failed (integration-tagged tests excluded; `go-integration` covers them). Limits: matched by name without package; top-level tests only.
- Legacy repo read; findings in `docs/LEGACY_REFERENCE.md`.
- Scope and v1 feature order: `docs/PRODUCT.md`.
- Decisions: ADR-0001 restart, 0002 stack (Go + Postgres), 0003 SSO (generic OIDC, dev-only Keycloak), 0004 admin UI (React in Go, legacy Slim look), **0008 dev toolchain (WSL2 Debian, pinned Go 1.27.5 / golangci-lint v2.16.0 / postgres 18.7)**.
- Feature 1 spec approved: `specs/001-core-gateway/spec.md` (REQ-001..REQ-071).
- Feature 1 plan approved: `specs/001-core-gateway/plan.md`, `tasks.md` (38 tasks). ADRs 0005–0007 (proposed).
- **Dev environment built and verified (2026-12-30):** WSL2 Debian 12 with Go 1.27.5, golangci-lint v2.16.0, make, gcc, shellcheck 0.11.0, and Docker (Desktop WSL integration enabled; `make db-up`/`db-down` verified against PostgreSQL 18.7). Reproducible via `scripts/dev-setup.sh`; documented in `docs/DEV_SETUP.md`.
- **T002 done (2/38), merged in #14 (2026-12-30):** jobs `go`, `go-integration` (`postgres:18.7-alpine`), `secret-scan`, `req-coverage` (allow-list `specs/001-core-gateway/req-uncovered.txt`, 58 REQ-IDs, must shrink as tests land), Dependabot, `.gitleaks.toml`, SHA-pinned actions. Reviewer: no blocking findings. T001's tests confirmed in CI.
- **T001 done (1/38):** `go.mod` (zero dependencies), `cmd/themslim` dispatch, `internal/config` (all 18 plan §5 vars, fails closed on `MASTER_KEY`), `internal/version` (ldflags), `Makefile`, `.golangci.yml`, `.editorconfig`, `.gitattributes`, `.gitignore`. Reviewed by the reviewer agent: no blocking findings; all 5 should-fix items fixed.

## In progress
- T004: PR open, waiting for CI and the merge brief.

## Next step (single, concrete)
Get the T004 PR through CI and merge it per the protocol (brief and owner's yes). Then start **T005** (container v1, uses `themslim healthcheck`) with the implementer agent.

## Open branch / PR
- T004 PR (branch `feat/t004-http-server`, contains docs PR #20's commit: merge #20 first). Open: Dependabot PR #17 (`actions/checkout` 4 → 7, touches `.github/`, high-risk under the merge protocol; needs its own brief and yes).
- Open items left from the T002 review: ~~CI cache key~~ (switched to `go.sum` in the T003 PR); no ADR yet for CI tool pins/checksum policy; no check that `GO_VERSION`/golangci-lint in CI match the Makefile; `claude-review.yml` actions are not SHA-pinned.

## Blockers / open questions
- ~~Docker Desktop WSL integration~~ — **done 2026-12-30.** `docker` works inside Debian; verified end to end: `make db-up` pulled `postgres:18.7-alpine`, came up healthy, reported **PostgreSQL 18.7**, `gen_random_uuid()` works (plan §4 needs it as a core function), and `make db-down` cleaned up. T003 and T005 are unblocked.
- **Docker not reachable from WSL Debian (seen 2026-12-30, after the earlier verification).** `docker` was "not found" inside Debian, so `make db-up` failed; T003 integration tests ran against the same image via the Windows docker client. Re-check Docker Desktop WSL integration before relying on `make db-up`.
- Dependabot is live (T002). It logs errors for `/web` and `/deploy` until T010 and T005 create them. It does not track the curl-installed gitleaks/shellcheck pins, `GOVULNCHECK_VERSION` or the CI `postgres:` image: bump those by hand.
- `Claude PR review` workflow fails until an `ANTHROPIC_API_KEY` repository secret exists. Owner decides whether to add it.
- **`plan.md` still needs amending** for three UNKNOWNs that T001 resolved (ADR-0008 records them, the plan does not yet): #2 Postgres major → **18.7**; #8 HKDF → **stdlib `crypto/hkdf`** in Go 1.27, so no `x/crypto` for T007; #9 dev shell → **WSL2 Debian**.
- WSL appends the whole Windows PATH (~100 entries) into Linux shells, so a bare `python3`/`node`/`git` can resolve to a Windows binary — a divergence CI would not reproduce. `appendWindowsPath = false` in `/etc/wsl.conf` would fix it; not applied (it would stop running Windows tools by bare name from WSL).
- Reviewer nits deliberately left open: `DATABASE_URL` is required but never parsed (`internal/config/config.go`); `TRUSTED_PROXIES` silently masks host bits; some Makefile text assertions in `internal/buildcheck` are over-fitted.
- **Legacy repo security (not this repo, owner action):** `aviciot/theM` is public. It contains test gateway tokens and test user passwords (`test-runner/data/scenarios/*.json`, `test-runner/data/config.json`), a DB password default in `test-runner/docker-compose.yml`, Keycloak realm secrets (`keycloak/*-realm.json`), and placeholder defaults for DB password / `SECRET_KEY` / `JWT_SECRET` in `docker-compose.hetzner.yml`. Verify production sets real values; revoke the gateway clients and rotate anything reused.

## How to verify the current state
From WSL (`wsl -d Debian -- bash -c '...'`, see `docs/DEV_SETUP.md`):
```
cd /mnt/c/Users/acohen.SHIFT4CORP/Desktop/THEM/theM-slim
bash scripts/dev-setup.sh --verify   # toolchain
go test -race -count=1 ./...         # cmd/themslim, internal/{buildcheck,config,db,httpx,logx,testutil/testdb} ok
bash scripts/req-coverage.sh         # OK (63 requirements, 8 covered, 55 allow-listed)
make lint                            # 0 issues
make build && ./bin/themslim version # prints version + build SHA
```
Plus `git log --oneline -10`, `gh pr list`, and `gh api repos/aviciot/theM-slim/branches/main/protection`.
