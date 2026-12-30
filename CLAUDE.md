# theM-slim — working rules for Claude

This is a NEW project, rebuilt from scratch in "slim" scope. The old repo (`../theM-legacy`) is READ-ONLY reference material.

Full process: `docs/PROCESS.md` (Hebrew overview for the owner: `docs/HOW_WE_WORK_HE.md`).

## Start of every session
1. Read `docs/STATE.md` (where we are, next step) and `docs/PRODUCT.md` (scope and non-goals).
2. Run `git status` and `git log --oneline -10`.
3. Report in 5 lines: what was done, what is in progress, the next step. Then wait for approval before changing code.
(Shortcut: the `/them-resume` skill does this. Do not confuse it with Claude Code's built-in `/resume`, which reopens an old conversation with its full history.)

## End of every session
Run the `/them-save` skill: update `docs/STATE.md`, the task checkboxes in `specs/*/tasks.md` and ADRs, then commit on a branch, push, and open or update a PR (draft if unfinished). Never merge without the owner.

## Suggest saving and a fresh session (proactively)
The owner should not have to remember this. **Suggest `/them-save` yourself** in one short line, without being asked, when any of these is true:
- a task or a PR was just merged and the next step is a new task;
- the session is long: many tool calls, many agent reports, or the context feels heavy;
- the owner says they are stopping, or a natural break is reached;
- before starting a large task (for example a whole wave of parallel tasks).
Do not suggest it in the middle of an unfinished change; finish or reach a safe point first.

After `/them-save` finishes, always end with this handoff block, filled in from `docs/STATE.md`:
1. Close this session.
2. Open a new session in the folder `C:\Users\acohen.SHIFT4CORP\Desktop\THEM\theM-slim` (not in `THEM`).
3. Type `/them-resume`.
4. Then send this prompt: `<one ready-to-paste prompt for the Next step in STATE.md, e.g. "Start T001 with the implementer agent.">`

## Scope discipline
- Anything listed under "Non-goals" in `docs/PRODUCT.md` is out of scope. If asked for it, say so and ask whether to change PRODUCT.md first.
- Do not add features, services, or dependencies that are not in an approved spec.
- If unsure, write "UNKNOWN" and ask. Never guess about the legacy repo or about requirements.

## Using the legacy repo
- Read only. Never copy whole folders or files.
- Before reusing a piece of legacy code: explain why it is needed now, simplify it if possible, write a test for it, and record it in `docs/decisions/` (what was copied, what was changed).
- Never copy `.env`, keys, tokens, or default passwords. Generate new secrets.

## Workflow (one feature at a time)
spec (`specs/NNN-name/spec.md`, with REQ-IDs) -> plan.md -> tasks.md -> implement -> test -> review -> PR.
- Every requirement has an ID (REQ-001...). Test names and commit/PR messages reference the ID.
- Every architectural decision gets a short ADR in `docs/decisions/`.
- Work on a branch, open a PR, never push to `main` directly.
- A task is "done" only when its tests pass in CI.

## Agents (in `.claude/agents/`)
architect (plan, ADR, read-mostly), implementer, tester, reviewer (incl. security), doc-keeper.
- Parallel work only between independent features, each in its own git worktree (`claude --worktree <name>`), each owning different files.
- Agent Teams are experimental: use them for review/research only. Source of truth for tasks is the repo (`tasks.md`), not any session state.

## Security
- No secrets in code, docs, or commits. Use environment variables / a secret manager.
- Do not install third-party plugins, skills, MCP servers, or hooks without showing me the source and getting approval.
- Do not run with permissions bypassed.

## Documentation rules
- Docs describe what the system IS (derived from code/specs/ADRs), not what we wish it were. Plans live in specs.
- Update docs in the same PR as the code change.
