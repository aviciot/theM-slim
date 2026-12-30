#!/usr/bin/env bash
# REQ tests-ran gate (REQ-070).
#
# scripts/req-coverage.sh proves a REQ test is DECLARED. This proves it RAN:
# every test declared as func TestREQ<id>... in the repository must appear in
# the output of `go test -v` as "--- PASS". A test that is missing from the
# output, skipped, or failed makes the gate fail.
#
# Usage: scripts/req-tests-ran.sh [--root DIR] GO_TEST_V_OUTPUT_FILE
#   --root   directory searched for declarations (default: repository root)
#
# Scope, same as req-coverage.sh: *_test.go files, skipping directories named
# testdata, node_modules, vendor and .git. Test files with a //go:build line
# (the integration tests) are NOT required here: `go test ./...` does not
# compile them, so they cannot appear in its output. They are run by the
# go-integration job. Subtests (indented "--- PASS" lines) are ignored; only
# the top-level test has to pass. Names are matched without the package, so
# the same test name in two packages must not be skipped in one of them.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$here/.." && pwd)"
output=""

while [ $# -gt 0 ]; do
	case "$1" in
	--root) root="${2:?--root needs a value}"; shift 2 ;;
	-h | --help) sed -n '2,19p' "$0"; exit 0 ;;
	-*) echo "req-tests-ran: unknown argument: $1" >&2; exit 2 ;;
	*) output="$1"; shift ;;
	esac
done

[ -n "$output" ] || { echo "req-tests-ran: missing go test output file" >&2; exit 2; }
[ -f "$output" ] || { echo "req-tests-ran: output file not found: $output" >&2; exit 2; }
[ -d "$root" ] || { echo "req-tests-ran: root not found: $root" >&2; exit 2; }

# Declared REQ tests in files that are compiled without build tags.
declared="$(
	cd "$root"
	find . \( -name .git -o -name testdata -o -name node_modules -o -name vendor \) -prune \
		-o -type f -name '*_test.go' -print0 |
		while IFS= read -r -d '' f; do
			# Tagged files (//go:build) are not compiled by a plain `go test`.
			grep -q '^//go:build' "$f" || grep -hoE '^func[[:space:]]+TestREQ[0-9][A-Za-z0-9_]*' "$f" || true
		done | sed 's/^func[[:space:]]*//' | sort -u
)"
[ -n "$declared" ] || { echo "req-tests-ran: no TestREQ declarations found under $root" >&2; exit 2; }

# Top-level results only: they start in column 0 ("--- PASS: Name (0.00s)").
passed="$(sed -nE 's/^--- PASS: ([^ ]+) .*/\1/p' "$output" | sort -u)"
notpassed="$(sed -nE 's/^--- (SKIP|FAIL): ([^ ]+) .*/\2/p' "$output" | sort -u)"

fail=0
total=0
for name in $declared; do
	total=$((total + 1))
	if grep -qxF -- "$name" <<<"$notpassed"; then
		echo "req-tests-ran: FAIL: $name was skipped or failed" >&2
		fail=1
	elif ! grep -qxF -- "$name" <<<"$passed"; then
		echo "req-tests-ran: FAIL: $name is declared but did not run (not in the test output)" >&2
		fail=1
	fi
done

[ "$fail" -eq 0 ] || exit 1
echo "req-tests-ran: OK ($total REQ tests ran and passed)"
