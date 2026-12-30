#!/usr/bin/env bash
# Set up and verify the theM-slim Go toolchain on a fresh WSL2 Debian (or any
# Debian/Ubuntu Linux).
#
# Design notes:
#   * Versions are pinned and the Go tarball is verified against a known
#     SHA-256 before anything is unpacked.
#   * The script never calls sudo itself. Steps needing root are printed for
#     you to run, so the script cannot silently depend on passwordless sudo
#     and cannot be used to smuggle a privileged command past review.
#   * Verification runs in a NON-login shell (bash -c, not bash -lc), because
#     that is what the Makefile and CI use.
#
# Usage:
#   bash scripts/dev-setup.sh           # check the environment, print what is missing
#   bash scripts/dev-setup.sh --verify  # only run the verification steps
set -euo pipefail

# --- pinned versions --------------------------------------------------------
GO_VERSION="1.27.5"
GO_TARBALL="go${GO_VERSION}.linux-amd64.tar.gz"
GO_URL="https://go.dev/dl/${GO_TARBALL}"
# SHA-256 published on https://go.dev/dl/ for the tarball above.
# Update both lines together when bumping GO_VERSION.
# The pin IS the security control: it is a constant, not an environment default,
# so a stale or hostile exported GO_SHA256 cannot silently replace it.
GO_SHA256_PINNED="174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91"
GO_SHA256="${GO_SHA256_PINNED}"
if [ -n "${GO_SHA256_OVERRIDE:-}" ]; then
  GO_SHA256="${GO_SHA256_OVERRIDE}"
fi

GOLANGCI_LINT_VERSION="v2.16.0"
GOLANGCI_LINT_PKG="github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_LINT_VERSION}"

GO_ROOT="/usr/local/go"
BIN_DIR="/usr/local/bin"

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

info() { printf '\033[36m==>\033[0m %s\n' "$*"; }
ok()   { printf '\033[32m OK\033[0m %s\n' "$*"; }
warn() { printf '\033[33m  !\033[0m %s\n' "$*"; }
die()  { printf '\033[31mERR\033[0m %s\n' "$*" >&2; exit 1; }

# root_step prints a command the user must run as root instead of running it.
root_step() {
  printf '\033[33m    sudo %s\033[0m\n' "$*"
}

need_root_steps=0

# ---------------------------------------------------------------------------
# 1. Base packages
# ---------------------------------------------------------------------------
check_packages() {
  info "Checking base packages"
  local missing=()
  for pkg_cmd in "git:git" "make:make" "gcc:gcc" "curl:curl" "sha256sum:coreutils" "tar:tar"; do
    local cmd="${pkg_cmd%%:*}" pkg="${pkg_cmd##*:}"
    if ! command -v "$cmd" >/dev/null 2>&1; then
      missing+=("$pkg")
    fi
  done
  if [ ${#missing[@]} -gt 0 ]; then
    warn "Missing packages: ${missing[*]}"
    echo "    Run:"
    root_step "apt-get update && apt-get install -y ${missing[*]}"
    need_root_steps=1
  else
    ok "git, make, gcc, curl, coreutils, tar present"
  fi
}

# ---------------------------------------------------------------------------
# 2. Go toolchain, verified by SHA-256
# ---------------------------------------------------------------------------
installed_go_version() {
  if [ -x "${GO_ROOT}/bin/go" ]; then
    "${GO_ROOT}/bin/go" version 2>/dev/null | awk '{print $3}' | sed 's/^go//'
  fi
}

check_go() {
  info "Checking Go ${GO_VERSION}"
  local have
  have="$(installed_go_version || true)"
  if [ "$have" = "$GO_VERSION" ]; then
    ok "Go ${GO_VERSION} installed at ${GO_ROOT}"
  else
    if [ -n "$have" ]; then
      warn "Found Go ${have} at ${GO_ROOT}, want ${GO_VERSION}"
    else
      warn "Go is not installed at ${GO_ROOT}"
    fi
    download_and_verify_go
    echo "    Then run:"
    root_step "rm -rf ${GO_ROOT} && tar -C /usr/local -xzf ${DOWNLOAD_PATH}"
    need_root_steps=1
  fi

  # Symlinks make go/gofmt resolve in non-login shells, where /etc/profile.d
  # is not sourced. This is what lets `bash -c 'go build'` work.
  for tool in go gofmt; do
    if [ -x "${BIN_DIR}/${tool}" ] || command -v "$tool" >/dev/null 2>&1; then
      ok "${tool} resolves on PATH"
    else
      warn "${tool} is not on PATH in a non-login shell"
      echo "    Run:"
      root_step "ln -sf ${GO_ROOT}/bin/${tool} ${BIN_DIR}/${tool}"
      need_root_steps=1
    fi
  done
}

DOWNLOAD_PATH=""
download_and_verify_go() {
  local tmp
  tmp="$(mktemp -d)"
  DOWNLOAD_PATH="${tmp}/${GO_TARBALL}"

  info "Downloading ${GO_URL}"
  curl -fsSL -o "${DOWNLOAD_PATH}" "${GO_URL}" || die "download failed"

  local actual
  actual="$(sha256sum "${DOWNLOAD_PATH}" | awk '{print $1}')"

  if [ -z "${GO_SHA256}" ]; then
    # Fail closed: never unpack an unverified archive. The checksum is published
    # next to the download on https://go.dev/dl/.
    die "No checksum pinned for ${GO_TARBALL}.
    Downloaded file: ${DOWNLOAD_PATH}
    Its SHA-256:     ${actual}
    Compare it with the value published on https://go.dev/dl/ and then re-run:
      GO_SHA256_OVERRIDE=<published-sha256> bash scripts/dev-setup.sh
    or pin GO_SHA256 in this script."
  fi

  if [ "${GO_SHA256}" != "${GO_SHA256_PINNED}" ]; then
    warn "GO_SHA256_OVERRIDE is set: verifying against an UNREVIEWED checksum."
    warn "  reviewed pin: ${GO_SHA256_PINNED}"
    warn "  override:     ${GO_SHA256}"
  fi

  if [ "${actual}" != "${GO_SHA256}" ]; then
    rm -f "${DOWNLOAD_PATH}"
    die "SHA-256 mismatch for ${GO_TARBALL}: got ${actual}, expected ${GO_SHA256}. Archive deleted."
  fi
  ok "SHA-256 verified: ${actual}"
}

# ---------------------------------------------------------------------------
# 3. golangci-lint (pinned, v2 module path)
# ---------------------------------------------------------------------------
check_golangci_lint() {
  info "Checking golangci-lint ${GOLANGCI_LINT_VERSION}"
  local have=""
  if command -v golangci-lint >/dev/null 2>&1; then
    have="v$(golangci-lint version 2>/dev/null | sed -n 's/.*has version \([0-9.]*\).*/\1/p')"
  fi
  if [ "$have" = "$GOLANGCI_LINT_VERSION" ]; then
    ok "golangci-lint ${GOLANGCI_LINT_VERSION} on PATH"
    return
  fi
  if [ -n "$have" ] && [ "$have" != "v" ]; then
    warn "Found golangci-lint ${have}, want ${GOLANGCI_LINT_VERSION}"
  else
    warn "golangci-lint is not on PATH"
  fi
  info "Installing into \$(go env GOPATH)/bin"
  # The /v2 module path is required: the v1 path installs a binary that cannot
  # parse the version: "2" config, and @latest still resolves to v1.
  go install "${GOLANGCI_LINT_PKG}" || die "go install ${GOLANGCI_LINT_PKG} failed"
  local gobin
  gobin="$(go env GOPATH)/bin"
  ok "Installed ${gobin}/golangci-lint"
  if ! command -v golangci-lint >/dev/null 2>&1; then
    warn "It is not on PATH in a non-login shell. Run:"
    root_step "ln -sf ${gobin}/golangci-lint ${BIN_DIR}/golangci-lint"
    need_root_steps=1
  fi
}

# ---------------------------------------------------------------------------
# 4. Verification — exactly what CI runs, in a non-login shell
# ---------------------------------------------------------------------------
verify() {
  info "Verifying the toolchain in ${REPO_ROOT}"
  command -v go >/dev/null 2>&1 || die "go is not on PATH; finish the steps above first"

  local failed=0
  run_step "go version"        bash -c "cd '${REPO_ROOT}' && go version"            || failed=1
  run_step "go build ./..."    bash -c "cd '${REPO_ROOT}' && go build ./..."        || failed=1
  run_step "go vet ./..."      bash -c "cd '${REPO_ROOT}' && go vet ./..."          || failed=1
  run_step "go test ./..."     bash -c "cd '${REPO_ROOT}' && go test ./..."         || failed=1
  run_step "gofmt check"       bash -c "cd '${REPO_ROOT}' && test -z \"\$(gofmt -l .)\"" || failed=1
  if command -v golangci-lint >/dev/null 2>&1; then
    run_step "golangci-lint run" bash -c "cd '${REPO_ROOT}' && golangci-lint run ./..." || failed=1
  else
    warn "Skipping golangci-lint (not on PATH)"
  fi

  if [ "$failed" -ne 0 ]; then
    die "Verification failed; see the output above."
  fi
  ok "Toolchain verified"
}

run_step() {
  local label="$1"; shift
  printf '    %-22s' "${label}"
  if output="$("$@" 2>&1)"; then
    printf '\033[32mpass\033[0m\n'
    return 0
  fi
  printf '\033[31mFAIL\033[0m\n'
  printf '%s\n' "${output}" | sed 's/^/      /'
  return 1
}

# ---------------------------------------------------------------------------
main() {
  case "${1:-}" in
    --verify)
      verify
      return
      ;;
    -h|--help)
      sed -n '2,20p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
      return
      ;;
  esac

  check_packages
  check_go
  if command -v go >/dev/null 2>&1; then
    check_golangci_lint
  else
    warn "Skipping golangci-lint until Go is installed"
    need_root_steps=1
  fi

  if [ "$need_root_steps" -ne 0 ]; then
    echo
    warn "Run the sudo commands printed above, then re-run: bash scripts/dev-setup.sh --verify"
    exit 2
  fi

  echo
  verify
  echo
  ok "Environment ready. Useful commands: make build | make test | make lint"
}

main "$@"
