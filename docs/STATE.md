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

- Admin UI decided: React embedded in the Go binary (`docs/decisions/0004-admin-ui.md`). Budget: monthly USD per client.

- Spec for feature 1 written and reviewed by the reviewer agent: `specs/001-core-gateway/spec.md` (approved when its PR is merged).

- Plan for feature 1 written by the architect agent and reviewed by the reviewer agent (12 findings applied): `specs/001-core-gateway/plan.md`, `tasks.md` (38 tasks, waves A–K), ADRs 0005–0007 (proposed). Approved when its PR is merged.

## Next step (single, concrete)
After the plan PR is merged: owner answers the OWNER DECISIONS at the end of `plan.md` and does the "§0 before implementation" checklist (branch protection, Dependabot). Then start T001 with the implementer agent.

## Blockers / open questions
- CI test step fails on purpose until the Go project exists (replace it in feature 001).
- The `Claude PR review` workflow fails: no `ANTHROPIC_API_KEY` secret in GitHub yet. Decide whether to add it.
- Security (legacy repo, not this one): legacy `docs/CURRENT.md` records committed tokens (F-91/F-94/F-110) that were never revoked, and the legacy repo could be cloned without login. Owner to revoke them.

## How to verify the current state
- No code yet. `git log --oneline` and the docs above.
