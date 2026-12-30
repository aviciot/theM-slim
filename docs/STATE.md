# Project state

_Last updated: 2026-12-30 by claude_

## Where we are
Feature 1 (core gateway) is specified and planned. No application code yet. Implementation starts with T001.

## Done
- Repo on GitHub: https://github.com/aviciot/theM-slim (**public** since 2026-12-30, owner decision; can be made private later).
- `main` is protected: changes only through a PR, no force push, no deletion, applies to admins too. Required CI checks are **not** enabled yet (see Next step).
- Legacy repo read; findings in `docs/LEGACY_REFERENCE.md`.
- Scope and v1 feature order: `docs/PRODUCT.md`.
- Decisions: ADR-0001 restart, 0002 stack (Go + Postgres), 0003 SSO (generic OIDC, dev-only Keycloak), 0004 admin UI (React in Go, legacy Slim look).
- Feature 1 spec approved: `specs/001-core-gateway/spec.md` (REQ-001..REQ-071).
- Feature 1 plan approved: `specs/001-core-gateway/plan.md`, `tasks.md` (38 tasks; T001–T004 sequential, waves A–K, T036–T038 sequential). ADRs 0005–0007 (proposed). Owner accepted all recommended defaults in plan.md §14b.

## In progress
- Nothing.

## Next step (single, concrete)
Start **T001** (Go project skeleton) with the implementer agent, on its own branch, then a PR.
When **T002** (real CI) is merged, add its CI jobs as **required status checks** in the `main` branch protection.

## Blockers / open questions
- Dependabot is not enabled yet (plan §0). Enable it during T002.
- `Claude PR review` workflow fails until an `ANTHROPIC_API_KEY` repository secret exists. Owner decides whether to add it.
- Windows dev shell (Git Bash or WSL2) is UNKNOWN (plan §0).
- **Legacy repo security (not this repo, owner action):** `aviciot/theM` is public. It contains test gateway tokens and test user passwords (`test-runner/data/scenarios/*.json`, `test-runner/data/config.json`), a DB password default in `test-runner/docker-compose.yml`, Keycloak realm secrets (`keycloak/*-realm.json`), and placeholder defaults for DB password / `SECRET_KEY` / `JWT_SECRET` in `docker-compose.hetzner.yml`. Verify production sets real values; revoke the gateway clients and rotate anything reused.

## How to verify the current state
- No code yet. `git log --oneline -10`, the docs above, and `gh api repos/aviciot/theM-slim/branches/main/protection`.
