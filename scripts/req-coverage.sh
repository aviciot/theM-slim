#!/usr/bin/env bash
# REQ coverage gate (REQ-070, task T002).
#
# Every requirement ID defined in the spec must appear in at least one test
# declaration, unless it is listed in the allow-list. The allow-list is the
# list of requirements that are not covered YET; it only shrinks. The gate fails on:
#   1. a spec REQ with no test that is not in the allow-list (uncovered);
#   2. an allow-list entry that is now covered (stale: remove it);
#   3. an allow-list entry that is not defined in the spec (stale: typo/removed).
#
# Usage: scripts/req-coverage.sh [--spec FILE] [--allow FILE] [--root DIR]
#   --spec   spec file; IDs are the bold definitions, e.g. "- **REQ-021a** ..."
#   --allow  allow-list: one ID per line, '#' starts a comment
#   --root   directory searched for tests (default: repository root)
#
# What counts as a test: a declaration line (func Test..., it(/test(/describe(,
# t.Run(, def test_) in *_test.go, *.test.ts(x), *.spec.ts(x) or test_*.py; or
# any line of the step scripts (e2e-checks.sh, smoke.sh, test-install.sh,
# doccheck.sh), whose step names carry the ID. A REQ-ID in a comment or in
# prose does not count. "REQ-021" and "REQ021" both match; "REQ-021a" does not
# count as coverage of "REQ-021" (sub-IDs are separate requirements).
# Directories named testdata, node_modules, vendor and .git are skipped.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo="$(cd "$here/.." && pwd)"
spec="$repo/specs/001-core-gateway/spec.md"
allow="$repo/specs/001-core-gateway/req-uncovered.txt"
root="$repo"

while [ $# -gt 0 ]; do
	case "$1" in
	--spec) spec="${2:?--spec needs a value}"; shift 2 ;;
	--allow) allow="${2:?--allow needs a value}"; shift 2 ;;
	--root) root="${2:?--root needs a value}"; shift 2 ;;
	-h | --help) sed -n '2,22p' "$0"; exit 0 ;;
	*) echo "req-coverage: unknown argument: $1" >&2; exit 2 ;;
	esac
done

[ -f "$spec" ] || { echo "req-coverage: spec not found: $spec" >&2; exit 2; }
[ -f "$allow" ] || { echo "req-coverage: allow-list not found: $allow" >&2; exit 2; }
[ -d "$root" ] || { echo "req-coverage: root not found: $root" >&2; exit 2; }

# Spec requirement IDs: bold definitions only (prose mentions are ignored).
spec_ids="$(grep -oE '\*\*REQ-[0-9]+[a-z]?\*\*' "$spec" | tr -d '*' | sort -u || true)"
[ -n "$spec_ids" ] || { echo "req-coverage: no requirement IDs found in $spec" >&2; exit 2; }

# Allow-list IDs: strip comments and whitespace, drop blank lines.
allow_ids="$(sed -e 's/#.*//' -e 's/[[:space:]]//g' "$allow" | grep -v '^$' | sort -u || true)"

# Collect test text (declaration lines and step-script lines) once.
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
(
	cd "$root"
	prune=(-name .git -o -name testdata -o -name node_modules -o -name vendor)
	decl='^[[:space:]]*(func[[:space:]]+Test|(it|test|describe)(\.[a-z]+)?\(|t\.Run\(|def[[:space:]]+test_)'
	find . \( "${prune[@]}" \) -prune -o -type f \
		\( -name '*_test.go' -o -name '*.test.ts' -o -name '*.test.tsx' \
		-o -name '*.spec.ts' -o -name '*.spec.tsx' -o -name 'test_*.py' \) -print0 |
		xargs -0 -r grep -hE "$decl" || true
	find . \( "${prune[@]}" \) -prune -o -type f \
		\( -name 'e2e-checks.sh' -o -name 'smoke.sh' -o -name 'test-install.sh' -o -name 'doccheck.sh' \) -print0 |
		xargs -0 -r cat || true
) >"$tmp"

is_covered() { # $1 = REQ-021a
	local num="${1#REQ-}"
	grep -qE "REQ-?${num}([^0-9a-z]|$)" "$tmp"
}

contains() { # $1 = list, $2 = item
	grep -qxF -- "$2" <<<"$1"
}

fail=0
uncovered=""
stale=""

for id in $spec_ids; do
	if is_covered "$id"; then
		continue
	fi
	contains "$allow_ids" "$id" || uncovered+="$id"$'\n'
done

for id in $allow_ids; do
	if ! contains "$spec_ids" "$id"; then
		stale+="$id (stale allow-list entry: not defined in the spec)"$'\n'
	elif is_covered "$id"; then
		stale+="$id (stale allow-list entry: now covered by a test, remove it from the allow-list)"$'\n'
	fi
done

if [ -n "$uncovered" ]; then
	fail=1
	echo "req-coverage: FAIL: requirements with no test and not in the allow-list:" >&2
	printf '%s' "$uncovered" | sed 's/^/  /' >&2
	echo "  Add a test whose name contains the REQ-ID (for example TestREQ001_...)." >&2
fi
if [ -n "$stale" ]; then
	fail=1
	echo "req-coverage: FAIL: stale allow-list entries in $allow:" >&2
	printf '%s' "$stale" | sed 's/^/  /' >&2
fi

if [ "$fail" -ne 0 ]; then
	exit 1
fi
total="$(printf '%s\n' "$spec_ids" | wc -l | tr -d ' ')"
open="$(printf '%s\n' "$allow_ids" | grep -c . || true)"
echo "req-coverage: OK ($total requirements, $((total - open)) covered, $open allow-listed as not yet covered)"
