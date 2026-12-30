package buildcheck_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runCoverageScript runs scripts/req-coverage.sh against one fixture directory
// under testdata/reqcoverage and returns its combined output and whether it
// exited zero.
func runCoverageScript(t *testing.T, fixture string) (string, bool) {
	t.Helper()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "buildcheck", "testdata", "reqcoverage", fixture)
	cmd := exec.CommandContext(context.Background(), "bash", filepath.Join(root, "scripts", "req-coverage.sh"),
		"--spec", filepath.Join(dir, "spec.md"),
		"--allow", filepath.Join(dir, "req-uncovered.txt"),
		"--root", dir)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// Positive control: the failing cases below only mean something if the script
// also succeeds when every REQ is covered.
func TestREQ070_CoverageScriptPassesWhenAllCovered(t *testing.T) {
	out, ok := runCoverageScript(t, "ok")
	if !ok {
		t.Fatalf("REQ-070: script must pass on a fully covered fixture; output:\n%s", out)
	}
}

// TestREQ070_CoverageScriptFailsOnUncoveredREQ: a REQ with no test that is not
// in the allow-list fails the gate. REQ-002a is covered but REQ-002 is not:
// a sub-ID test name must not count as coverage of its parent.
func TestREQ070_CoverageScriptFailsOnUncoveredREQ(t *testing.T) {
	out, ok := runCoverageScript(t, "uncovered")
	if ok {
		t.Fatalf("REQ-070: script must fail on an uncovered REQ; output:\n%s", out)
	}
	if !strings.Contains(out, "REQ-002") {
		t.Errorf("REQ-070: output must name the uncovered REQ-002:\n%s", out)
	}
	if strings.Contains(out, "REQ-001") || strings.Contains(out, "REQ-002a") {
		t.Errorf("REQ-070: output must not name covered REQs:\n%s", out)
	}
	if strings.Contains(out, "REQ-003") {
		t.Errorf("REQ-070: a prose mention must not count as a spec requirement:\n%s", out)
	}
}

// TestREQ070_CoverageScriptFailsOnStaleAllowList: an allow-list entry that is
// now covered, or that is not in the spec at all, fails the gate.
func TestREQ070_CoverageScriptFailsOnStaleAllowList(t *testing.T) {
	cases := []struct {
		fixture, stale string
	}{
		{"stale_covered", "REQ-001"},
		{"stale_unknown", "REQ-099"},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			out, ok := runCoverageScript(t, tc.fixture)
			if ok {
				t.Fatalf("REQ-070: script must fail on a stale allow-list entry; output:\n%s", out)
			}
			if !strings.Contains(out, "stale") || !strings.Contains(out, tc.stale) {
				t.Errorf("REQ-070: output must report %s as stale:\n%s", tc.stale, out)
			}
		})
	}
}
