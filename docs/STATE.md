# Project state

_Last updated: 2026-12-30 by claude_

## Where we are
Feature 1 (core gateway) is specified and planned. **T001 (Go skeleton) is merged. T002 (real CI) is
implemented, reviewed and green on CI**, on branch `feat/t002-real-ci`, PR #14 awaiting the owner's merge.
Next task is T003 (`internal/db`).

## Done
- Repo on GitHub: https://github.com/aviciot/theM-slim (**public** since 2026-12-30, owner decision; can be made private later).
- `main` is protected: changes only through a PR, no force push, no deletion, applies to admins too. Required CI checks are **not** enabled yet (see Next step).
- Legacy repo read; findings in `docs/LEGACY_REFERENCE.md`.
- Scope and v1 feature order: `docs/PRODUCT.md`.
- Decisions: ADR-0001 restart, 0002 stack (Go + Postgres), 0003 SSO (generic OIDC, dev-only Keycloak), 0004 admin UI (React in Go, legacy Slim look), **0008 dev toolchain (WSL2 Debian, pinned Go 1.27.5 / golangci-lint v2.16.0 / postgres 18.7)**.
- Feature 1 spec approved: `specs/001-core-gateway/spec.md` (REQ-001..REQ-071).
- Feature 1 plan approved: `specs/001-core-gateway/plan.md`, `tasks.md` (38 tasks). ADRs 0005–0007 (proposed).
- **Dev environment built and verified (2026-12-30):** WSL2 Debian 12 with Go 1.27.5, golangci-lint v2.16.0, make, gcc, shellcheck 0.11.0, and Docker (Desktop WSL integration enabled; `make db-up`/`db-down` verified against PostgreSQL 18.7). Reproducible via `scripts/dev-setup.sh`; documented in `docs/DEV_SETUP.md`.
- **T002 done (2/38) once PR #14 merges:** real CI (see PR #14).
- **T001 done (1/38):** `go.mod` (zero dependencies), `cmd/themslim` dispatch, `internal/config` (all 18 plan §5 vars, fails closed on `MASTER_KEY`), `internal/version` (ldflags), `Makefile`, `.golangci.yml`, `.editorconfig`, `.gitattributes`, `.gitignore`. Reviewed by the reviewer agent: no blocking findings; all 5 should-fix items fixed.

## In progress
- **PR #14 (T002)** is open and awaiting the owner's merge (see "Open branch / PR").

## Next step (single, concrete)
Merge PR #14, add its four jobs (`go`, `go-integration`, `secret-scan`, `req-coverage`) as **required status checks** on `main` (owner action), then start **T003** (`internal/db`: pgx pool, goose migrations, testdb helper) with the implementer agent, on its own branch. `req-uncovered.txt` must shrink as tests for new REQs land (the gate fails on stale entries).

## Open branch / PR
- Branch `feat/t002-real-ci`, PR #14: CI jobs, Dependabot, `.gitleaks.toml`, `scripts/req-coverage.sh` + tests, `req-uncovered.txt` (58 REQ-IDs). Reviewer: no blocking findings. CI green: go, go-integration, secret-scan, req-coverage. T001's tests passed at package level in CI (not checked by test name; CI runs without `-v`).
- Still open from review: CI cache key uses `go.mod` until `go.sum` exists; no ADR yet for CI tool pins/checksum policy; no check that `GO_VERSION`/golangci-lint in CI match the Makefile; `claude-review.yml` actions are not SHA-pinned.

## Blockers / open questions
- ~~Docker Desktop WSL integration~~ — **done 2026-12-30.** `docker` works inside Debian; verified end to end: `make db-up` pulled `postgres:18.7-alpine`, came up healthy, reported **PostgreSQL 18.7**, `gen_random_uuid()` works (plan §4 needs it as a core function), and `make db-down` cleaned up. T003 and T005 are unblocked.
- Dependabot config added in T002 (not live until merged). It will log errors for `/web` and `/deploy` until T010 and T005 create them. It does not track the curl-installed gitleaks/shellcheck pins, `GOVULNCHECK_VERSION` or the CI `postgres:` image: bump those by hand.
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
go test -race -count=1 ./...         # 3 packages ok
make lint                            # 0 issues
make build && ./bin/themslim version # prints version + build SHA
```
Plus `git log --oneline -10`, `gh pr list`, and `gh api repos/aviciot/theM-slim/branches/main/protection`.
