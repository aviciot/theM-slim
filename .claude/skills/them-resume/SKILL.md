---
name: them-resume
description: Resume work at the start of a session. Reads STATE.md, open tasks, and recent git history, then reports where we stopped and the proposed next step. Use when starting or returning to the project.
---
1. Read docs/STATE.md, docs/PRODUCT.md, and any specs/*/tasks.md with unchecked tasks.
2. Run `git status`, `git branch --show-current`, and `git log --oneline -10`.
3. Check that STATE.md matches reality (uncommitted changes, branches, failing tests). Note any mismatch.
4. Report in at most 8 lines: done, in progress, next step, blockers, mismatches.
5. Do NOT change code until the user confirms the next step.
