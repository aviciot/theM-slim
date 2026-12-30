# Development environment

The build is standardised on **Linux** so local runs and CI behave identically.
On Windows, use **WSL2 (Debian)**; a Windows Go install is not used.

## Pinned versions

| Tool | Version | Where it is pinned |
|---|---|---|
| Go | 1.27.5 | `go.mod` (`go 1.27`), `scripts/dev-setup.sh` |
| golangci-lint | v2.16.0 | `Makefile` (`GOLANGCI_LINT_VERSION`), `scripts/dev-setup.sh` |

`golangci-lint` must be installed from the **`/v2` module path**
(`github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0`). `@latest`
resolves to a v1 release that cannot parse this repository's
`.golangci.yml`, which uses the v2 schema (`version: "2"`).

## One-time setup

```bash
bash scripts/dev-setup.sh
```

The script checks base packages, the Go toolchain and golangci-lint, then runs
the same verification CI runs: `go build`, `go vet`, `go test`, a `gofmt`
check and `golangci-lint run`.

It **never calls `sudo` itself**. When a step needs root it prints the exact
command for you to run and exits with status 2; re-run with `--verify`
afterwards. The Go tarball is downloaded over HTTPS and its **SHA-256 is
verified before it is unpacked**; if no checksum is pinned the script refuses
to unpack and prints the observed digest so you can compare it with the value
published on <https://go.dev/dl/>, then re-run with `GO_SHA256=<digest>`.

```bash
bash scripts/dev-setup.sh --verify   # verification steps only
```

## Running commands from Windows

Run every Go and `make` command through WSL, from the repository root:

```
wsl -d Debian -- bash -c 'cd /mnt/c/path/to/theM-slim && make test'
```

Use `bash -c`, not `bash -lc`: `go`, `gofmt` and `golangci-lint` are symlinked
into `/usr/local/bin` and resolve in non-login shells.

## Make targets

| Target | What it does |
|---|---|
| `make build` | Build `bin/themslim` with version and build SHA injected via `-ldflags` |
| `make test` | Unit tests with the race detector |
| `make test-integration` | Integration tests against a real Postgres (`REQUIRE_DB=1`) |
| `make lint` | `gofmt` check, `go vet`, pinned `golangci-lint` |
| `make docker` | Build the container image (the Dockerfile arrives in T005) |
| `make db-up` / `db-down` / `db-reset` | Local Postgres for integration tests |

Docker is not required for `build`, `test` or `lint`. It is required for
`db-up` and `docker`.

## Configuration

`internal/config` parses every environment variable in
`specs/001-core-gateway/plan.md` §5 and **fails closed**: the process refuses
to start if `MASTER_KEY` is missing or is not standard base64 of exactly 32
bytes (REQ-023), and if any limit is unparsable or not positive.

Generate a key for local use (never commit it):

```bash
openssl rand -base64 32
```
