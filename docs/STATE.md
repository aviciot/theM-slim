# Project state

_Last updated: 2026-12-29 by claude_

## Where we are
Scope decided. No code yet.

## Done
- Repo set up on GitHub (private), full skeleton merged (PR #1).
- Legacy repo read; findings in `docs/LEGACY_REFERENCE.md`.
- Scope and v1 feature order decided: `docs/PRODUCT.md`.
- Stack decided: Go + PostgreSQL, one service, one Docker server (`docs/decisions/0002-stack.md`).
- Monitoring decided (basic); SSO = generic OIDC, tested with a dev-only Keycloak (`docs/decisions/0003-sso-oidc-test-idp.md`).

## In progress
- Nothing in progress.

## Next step (single, concrete)
1. Answer the 2 remaining open questions in `docs/PRODUCT.md` (admin UI technology, budget model).
2. Then write `specs/001-core-gateway/spec.md` with REQ-IDs. The owner approves it before planning.

## Blockers / open questions
- CI test step fails on purpose until the Go project exists (replace it in feature 001).
- The `Claude PR review` workflow fails: no `ANTHROPIC_API_KEY` secret in GitHub yet. Decide whether to add it.
- Security (legacy repo, not this one): legacy `docs/CURRENT.md` records committed tokens (F-91/F-94/F-110) that were never revoked, and the legacy repo could be cloned without login. Owner to revoke them.

## How to verify the current state
- No code yet. `git log --oneline` and the docs above.
