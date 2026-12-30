package buildcheck_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runTestsRanScript runs scripts/req-tests-ran.sh against one fixture
// directory under testdata/reqtestsran. Each fixture holds the test sources
// (sample_test.go) and the captured `go test -v` output (output.txt).
func runTestsRanScript(t *testing.T, fixture string) (string, bool) {
	t.Helper()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "buildcheck", "testdata", "reqtestsran", fixture)
	cmd := exec.CommandContext(context.Background(), "bash", filepath.Join(root, "scripts", "req-tests-ran.sh"),
		"--root", dir, filepath.Join(dir, "output.txt"))
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// Positive control. The fixture also declares an integration-tagged REQ test
// that is absent from the output: tagged tests are out of scope and must not
// be required.
func TestREQ070_TestsRanScriptPassesWhenAllRan(t *testing.T) {
	out, ok := runTestsRanScript(t, "ok")
	if !ok {
		t.Fatalf("REQ-070: script must pass when every REQ test ran and passed; output:\n%s", out)
	}
}

// TestREQ070_TestsRanScriptFailsWhenNotRunAndPassed: a REQ test that is
// missing from the output, skipped, or failed is reported by name; tests that
// did pass are not.
func TestREQ070_TestsRanScriptFailsWhenNotRunAndPassed(t *testing.T) {
	cases := []struct {
		fixture, name string
	}{
		{"missing", "TestREQ013_REQ014_Both"},
		{"skipped", "TestREQ002a_Child"},
		{"failed", "TestREQ002a_Child"},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			out, ok := runTestsRanScript(t, tc.fixture)
			if ok {
				t.Fatalf("REQ-070: script must fail; output:\n%s", out)
			}
			if !strings.Contains(out, tc.name) {
				t.Errorf("REQ-070: output must name %s:\n%s", tc.name, out)
			}
			if strings.Contains(out, "TestREQ001_Something") {
				t.Errorf("REQ-070: output must not name tests that passed:\n%s", out)
			}
		})
	}
}
