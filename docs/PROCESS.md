# Process (for Claude and humans)

Human-facing Hebrew version: docs/HOW_WE_WORK_HE.md. Keep both consistent.

## Resumability
State lives in the repo: docs/STATE.md and specs/*/tasks.md. Session start: /them-resume (a new session; not the built-in /resume, which reopens an old conversation). Session end: /them-save (updates state, commits on a branch, pushes, opens or updates a PR; does not merge). Merging is a separate step: Claude checks the PR, sends the owner a short plain-words brief, and merges only after the owner's explicit yes (see CLAUDE.md, "Merging a PR"). A task is checked only when its tests pass.

## Scope control
docs/PRODUCT.md defines scope and non-goals. No feature, service, or dependency outside an approved spec. One feature at a time.

## Traceability
Chain: REQ-ID (spec.md) -> ADR (docs/decisions) -> task (tasks.md) -> commit/PR -> test.
- Test names, commit messages, and PR descriptions reference REQ-IDs.
- The PR template requires REQ-IDs, ADR link, and tests.
- Planned: a CI check that reports requirements without tests and tests without requirements.

## Feature lifecycle (stop for human approval at steps 1 and 2)
1. spec.md  2. plan.md + tasks.md  3. implement one task at a time with tests  4. tester + reviewer  5. PR, green CI, merge  6. /them-save

## Agents
architect, implementer, tester, reviewer, doc-keeper (see .claude/agents/).
- Default: subagents in one session.
- Parallel: only independent features, each in its own git worktree, each owning different files, max 3-5.
- Agent Teams: experimental; review/research only. Task truth stays in tasks.md.

## Documentation
Docs describe what the system IS, derived from code, specs, ADRs. Update docs in the same PR as the change. Legacy repo is read-only; reuse requires justification, simplification, a test, and an ADR.

## Definition of done (per task)
Tests pass in CI, REQ-IDs referenced, docs/STATE updated, reviewer verdict PASS, no secrets, within scope.
