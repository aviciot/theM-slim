# ADR-0008: Development toolchain — WSL2 Debian, pinned Go and linter
- Status: proposed
- Date: 2026-12-30
- Related: REQ-070, `specs/001-core-gateway/tasks.md` T001/T002, ADR-0005, plan §0 UNKNOWN #9, plan §13 UNKNOWN #2

## Context
`plan.md` §0 listed the Windows dev shell (Git Bash or WSL2) as **UNKNOWN**. T001 could not
produce a `Makefile` without resolving it: the choice decides whether `Makefile` recipes and
`scripts/*.sh` are written for Windows or for Linux.

The owner's machine was surveyed on 2026-12-30:
- **Windows + Git Bash:** Go 1.27.5, git, Docker Desktop, node — but **no `make`** and no
  package manager (choco/scoop/winget) to install one.
- **WSL2 Debian 12 (bookworm):** `make` 4.3, gcc 12.2, git — but **no Go** and no `curl`.

Neither was complete. CI runs on Linux and the product ships as a Linux container, so the
local environment that matches both is the Linux one.

Two version traps were hit while setting this up, and both are the reason for the pins below:
1. `go install …/golangci-lint@latest` resolved to the stale **v1.64.8**, because the project
   moved to the `/v2` module path. v1 cannot read Go 1.27 export data
   (`export data version 5 is greater than maximum supported version 2`), so linting failed in
   a way that looked like a config error.
2. Debian's apt offers Go **1.19** (1.23 via backports) against the 1.27.5 the project needs.

## Decision
1. **The development environment is WSL2 Debian 12.** This resolves plan §0 / UNKNOWN #9.
   The Windows Go install is not used. Go commands run as
   `wsl -d Debian -- bash -c '…'` (`bash -c`, not `bash -lc`).
2. **Go is installed from the official go.dev tarball** into `/usr/local/go`, with its
   SHA-256 verified against the digest published by go.dev. Distro packages are not used.
3. **Versions are pinned, and the pin is the latest *stable* release verified at the time**
   (owner's standing rule, 2026-12-30). Verified on 2026-12-30: Go **1.27.5** and
   golangci-lint **v2.16.0** were both the newest stable releases.
   - `golangci-lint` is pinned in the `Makefile` via the **`/v2` module path**; `@latest` is
     never used.
   - `PG_IMAGE` is pinned to **`postgres:18.7-alpine`**, resolving plan §13 UNKNOWN #2.
     18.7 is the mature current line; 19.0 reached GA only on 2026-12-17 and is too new to be
     the product's only datastore. T002 must use this exact tag for the CI service container.
4. **Toolchain binaries are symlinked into `/usr/local/bin`.** `/etc/environment` is read only
   by PAM (login/su/cron) and `~/.bashrc` returns early for non-interactive shells, so neither
   makes `go` visible to `bash -c` — which is how Makefile recipes, CI-style scripts and agents
   invoke commands. `/usr/local/bin` is on the default PATH in every shell mode.
5. **`scripts/dev-setup.sh` reproduces and verifies this environment** on a fresh machine, and
   **never calls `sudo` itself**: it prints the root commands for a human to run. A
   non-interactive `sudo` blocks forever on the password prompt.
6. **The checksum pin is a constant, not an environment default.** An override requires the
   explicit `GO_SHA256_OVERRIDE` variable and prints a warning naming the reviewed pin, so an
   inherited or stale value cannot silently replace the security control. The script never
   unpacks an archive it has not verified.

## Alternatives considered
- **Windows + Git Bash, install GNU make.** Rejected: subtle Windows/Linux differences in shell
  scripts, paths and line endings that CI would not reproduce — the class of bug WSL avoids.
- **No `make` at all** (a `go run ./build` task runner). Rejected: T001 specifies a `Makefile`
  with named targets; changing that needs a `tasks.md` amendment, not a silent substitution.
- **Run the whole dev loop inside Docker.** Rejected for the inner loop: an image rebuild per
  change, and editor/`gopls`/debugger support needs extra devcontainer wiring, for no gain —
  WSL is already Linux. Investigated how the legacy repo worked: its `CLAUDE.md` ran
  `cd go && go test ./...` **locally**, and CI used `setup-go`, not Docker. Its speed came from
  the Go build cache and a vendored `vendor/` tree. Docker remains the deployment and
  integration-test substrate (`make db-up`, T005 compose, E2E).
- **`vendor/` as in legacy.** Rejected: `go.sum` plus a CI module cache gives the same
  reproducibility without inflating the repo.
- **Postgres 19.** Rejected: GA for ~2 weeks at time of writing. See Decision 3.
- **Postgres 17** (reviewer's suggestion). Rejected by the owner: it is behind current stable,
  and the standing rule is latest stable. The reviewer's substantive point — that dev and CI
  must not drift — is addressed by pinning an exact minor rather than by staying on 17.

## Consequences
- Local, CI and the production image all run the same Linux toolchain; "works on my machine"
  divergence is largely removed.
- Development requires WSL2. A contributor on macOS/Linux can follow `scripts/dev-setup.sh`
  with the WSL step skipped; this is untested.
- Pinned versions must be bumped deliberately. `Makefile`, `scripts/dev-setup.sh`, this ADR and
  T002's CI must be updated together — notably `GO_VERSION` **and** `GO_SHA256`, and `PG_IMAGE`
  in both the Makefile and CI.
- **Open:** Docker Desktop's WSL integration is not yet enabled for Debian, so `docker` is
  unavailable inside WSL. Required from T003 (`make db-up`) and T005. Owner action, GUI toggle.
- **Open:** WSL appends the entire Windows PATH (~100 entries) into Linux shells, so a bare
  `python3`, `node` or `git` can resolve to a Windows binary — a divergence CI would not
  reproduce. `appendWindowsPath = false` in `/etc/wsl.conf` would fix it; not applied, because
  it would stop Windows tools being run by bare name from inside WSL.
- `shellcheck` is not installed in the WSL image; T002 adds it to CI per plan §10.
