# Project state

_Last updated: 2026-12-30 by claude_

## Where we are
Feature 1 (core gateway) is specified and planned. **T001 (Go skeleton) is implemented, reviewed
and green locally**, on branch `feat/t001-go-skeleton` with an open PR. Next task is T002 (real CI).

## Done
- Repo on GitHub: https://github.com/aviciot/theM-slim (**public** since 2026-12-30, owner decision; can be made private later).
- `main` is protected: changes only through a PR, no force push, no deletion, applies to admins too. Required CI checks are **not** enabled yet (see Next step).
- Legacy repo read; findings in `docs/LEGACY_REFERENCE.md`.
- Scope and v1 feature order: `docs/PRODUCT.md`.
- Decisions: ADR-0001 restart, 0002 stack (Go + Postgres), 0003 SSO (generic OIDC, dev-only Keycloak), 0004 admin UI (React in Go, legacy Slim look), **0008 dev toolchain (WSL2 Debian, pinned Go 1.27.5 / golangci-lint v2.16.0 / postgres 18.7)**.
- Feature 1 spec approved: `specs/001-core-gateway/spec.md` (REQ-001..REQ-071).
- Feature 1 plan approved: `specs/001-core-gateway/plan.md`, `tasks.md` (38 tasks). ADRs 0005–0007 (proposed).
- **Dev environment built and verified (2026-12-30):** WSL2 Debian 12 with Go 1.27.5, golangci-lint v2.16.0, make, gcc, shellcheck 0.11.0, and Docker (Desktop WSL integration enabled; `make db-up`/`db-down` verified against PostgreSQL 18.7). Reproducible via `scripts/dev-setup.sh`; documented in `docs/DEV_SETUP.md`.
- **T001 done (1/38):** `go.mod` (zero dependencies), `cmd/themslim` dispatch, `internal/config` (all 18 plan §5 vars, fails closed on `MASTER_KEY`), `internal/version` (ldflags), `Makefile`, `.golangci.yml`, `.editorconfig`, `.gitattributes`, `.gitignore`. Reviewed by the reviewer agent: no blocking findings; all 5 should-fix items fixed.

## In progress
- **PR for T001** is open and awaiting the owner's merge (see "Open branch / PR" below).

## Next step (single, concrete)
Merge the T001 PR, then start **T002** (real CI) with the implementer agent, on its own branch.
T002 must:
- use **`postgres:18.7-alpine`** for the CI service container — the exact tag pinned in the `Makefile` (ADR-0008), so local and CI cannot drift;
- seed `specs/001-core-gateway/req-uncovered.txt` with all REQ-IDs **minus** REQ-013, REQ-014, REQ-015, REQ-023, REQ-070 (already covered by T001), or the coverage gate fails;
- confirm T001's four named tests pass on CI's first green run (see the caveat in `tasks.md`);
- add `shellcheck` to the `secret-scan` job (plan §10); it is not installed in WSL.
When T002 is merged, add its CI jobs as **required status checks** in the `main` branch protection.

## Open branch / PR
- Branch `feat/t001-go-skeleton` — holds all of T001 plus the dev-environment work (`scripts/dev-setup.sh`, `docs/DEV_SETUP.md`, ADR-0008, `.gitattributes`).
- Verified locally before commit: `go test -race -count=1 ./...` all pass, `make lint` 0 issues, `shellcheck` clean, `make build` injects the real build SHA.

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
