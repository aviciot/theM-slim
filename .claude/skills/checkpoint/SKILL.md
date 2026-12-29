---
name: checkpoint
description: Save progress at the end of a session. Updates STATE.md and task checkboxes and proposes a commit. Use before stopping work.
---
1. Review what changed this session (`git diff`, `git status`).
2. Update docs/STATE.md: Last updated, Done, In progress, a single concrete Next step, Blockers.
3. Tick or untick tasks in the relevant specs/*/tasks.md to match reality (only tick if tests pass).
4. Record any new decision as an ADR in docs/decisions/.
5. Propose a commit message that references REQ-IDs. Do not push to main.
