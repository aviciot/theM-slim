---
name: them-save
description: Save progress at the end of a session. Updates STATE.md, task checkboxes and ADRs, commits on a branch, pushes, and opens or updates a PR so the state is on GitHub. Use before stopping work or before switching to a new session.
---
Goal: the next session, starting from GitHub alone, knows exactly where we stopped. `main` is protected, so everything goes through a branch and a PR.

1. **See what changed:** `git status`, `git branch --show-current`, `git diff`, `git log --oneline origin/main..HEAD`, and open PRs (`gh pr list`).
2. **Update `docs/STATE.md`:**
   - Last updated (date, by whom)
   - Where we are, Done, In progress
   - a single concrete Next step
   - Blockers
   - any open branch or PR, and what it holds
3. **Update `specs/*/tasks.md` checkboxes** to match reality. Tick a task only if its tests pass (run them). Untick anything that is not true.
4. **Record any new decision** as an ADR in `docs/decisions/`.
5. **Check before committing:**
   - no secrets in the diff (`.env`, keys, tokens, passwords);
   - docs changed together with the code they describe;
   - nothing unrelated staged.
   Stage files by name. Never use `git add -A` blindly.
6. **Commit and push:**
   - **On a work branch:** commit there, including unfinished code as `wip: <task> (<REQ-IDs>)` so it is not lost, then push.
   - **On `main`:** create `save/<YYYY-MM-DD>`, commit the state files there, then push.
   - Commit messages reference REQ-IDs where relevant.
7. **Open or update the PR:**
   - If the branch has no PR, create one (`gh pr create`). If the work is unfinished, open it as a **draft**.
   - The PR body says what is done, what is not, and the next step.
   - **Do not merge in this skill.** Merging follows the protocol in `CLAUDE.md` ("Merging a PR"): checks, then a pre-merge brief, then the owner's explicit yes.
8. **Report to the owner in plain words (max 6 lines):**
   - what was saved;
   - the PR link;
   - whether the PR is ready to merge or a draft;
   - the next step.
9. **End with the handoff block** (always, ready to copy):
   1. If the PR is ready: tell Claude "prepare the merge brief for #N" and answer it (Claude merges only after your yes).
   2. Close this session.
   3. Open a new session in the folder `C:\Users\acohen.SHIFT4CORP\Desktop\THEM\theM-slim` (not in `THEM`).
   4. Type `/them-resume`.
   5. Then send: `<one ready-to-paste prompt for the Next step in STATE.md>`.
