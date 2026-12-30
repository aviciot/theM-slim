package buildcheck_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoRoot walks up from the test's working directory to the directory that
// holds go.mod, so the checks work from any package directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find the repository root (no go.mod found)")
		}
		dir = parent
	}
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// lines returns the non-empty, non-comment lines of a file, trimmed.
func lines(content string) []string {
	var out []string
	for _, l := range strings.Split(content, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		out = append(out, l)
	}
	return out
}

// TestREQ070_GitignoreCoversSecretFiles asserts .gitignore keeps secret-bearing
// and generated files out of git (REQ-070: ".env and secret files are
// git-ignored"), and covers the additions listed in plan §10.
func TestREQ070_GitignoreCoversSecretFiles(t *testing.T) {
	got := lines(readRepoFile(t, ".gitignore"))
	has := func(pattern string) bool {
		for _, l := range got {
			if l == pattern {
				return true
			}
		}
		return false
	}

	t.Run("secret files", func(t *testing.T) {
		// REQ-070: env files, generated secrets and key material never enter git.
		required := []string{
			".env",
			".env.*",
			"secrets*",
			"*.pem",
			"*.key",
		}
		for _, pattern := range required {
			if !has(pattern) {
				t.Errorf("REQ-070: .gitignore must ignore %q", pattern)
			}
		}
		// The example file must stay committed, or the install guide loses its
		// reference template.
		if !has("!.env.example") {
			t.Error("REQ-070: .gitignore must re-include !.env.example")
		}
	})

	t.Run("plan section 10 additions", func(t *testing.T) {
		required := []string{
			"internal/web/dist/*",
			"!internal/web/dist/.gitkeep",
			"web/node_modules/",
			"bin/",
			"coverage/",
			"playwright-report/",
			"test-results/",
		}
		for _, pattern := range required {
			if !has(pattern) {
				t.Errorf("plan §10: .gitignore must contain %q", pattern)
			}
		}
	})

	t.Run("no secret file is tracked", func(t *testing.T) {
		// A belt-and-braces check that the patterns above are actually doing
		// their job in this working tree.
		root := repoRoot(t)
		for _, name := range []string{".env", "secrets", "secrets.env", "master.key", "server.pem"} {
			if _, err := os.Stat(filepath.Join(root, name)); err == nil {
				t.Errorf("REQ-070: %s exists in the repository root; it must never be committed", name)
			}
		}
	})
}

// TestMakefileHasRequiredTargets asserts the Makefile exposes every
// target T001 owes the rest of the pipeline, so CI (T002) and the later tasks
// can call them (REQ-070: vet, lint and tests run on every PR).
func TestMakefileHasRequiredTargets(t *testing.T) {
	content := readRepoFile(t, "Makefile")

	required := []string{
		"build",
		"test",
		"test-integration",
		"lint",
		"docker",
		"db-up",
		"db-down",
		"db-reset",
	}
	for _, target := range required {
		re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(target) + `:`)
		if !re.MatchString(content) {
			t.Errorf("REQ-070: Makefile must define the %q target", target)
		}
		// Every target must also be declared .PHONY: none of them produces a
		// file of its own name, and a stray file would silently skip the target.
		if !regexp.MustCompile(`\.PHONY:[^\n]*\b` + regexp.QuoteMeta(target) + `\b`).MatchString(content) {
			t.Errorf("REQ-070: Makefile target %q must be listed in .PHONY", target)
		}
	}

	t.Run("lint runs vet and golangci-lint", func(t *testing.T) {
		if !strings.Contains(content, "go vet") {
			t.Error("REQ-070: make lint must run go vet")
		}
		if !strings.Contains(content, "golangci-lint") {
			t.Error("REQ-070: make lint must run golangci-lint")
		}
	})

	t.Run("linter version is pinned", func(t *testing.T) {
		// An unpinned @latest resolves to a different major version over time
		// and breaks CI reproducibility.
		if strings.Contains(content, "golangci-lint@latest") {
			t.Error("REQ-070: the golangci-lint version must be pinned, not @latest")
		}
		re := regexp.MustCompile(`GOLANGCI_LINT_VERSION\s*\?=\s*v\d+\.\d+\.\d+`)
		if !re.MatchString(content) {
			t.Error("REQ-070: Makefile must pin GOLANGCI_LINT_VERSION to an exact vX.Y.Z")
		}
		// The v2 module path is required: the v1 path cannot parse the v2 config.
		if !strings.Contains(content, "golangci-lint/v2/cmd/golangci-lint") {
			t.Error("REQ-070: the pinned install must use the /v2 module path")
		}
	})

	t.Run("build injects version ldflags", func(t *testing.T) {
		for _, want := range []string{"-ldflags", "version.Version=", "version.BuildSHA="} {
			if !strings.Contains(content, want) {
				t.Errorf("Makefile build must inject %s via ldflags", want)
			}
		}
	})
}

// TestGolangciConfigIsV2 asserts the lint configuration uses the v2
// schema, which is the only one golangci-lint v2.x can load.
func TestGolangciConfigIsV2(t *testing.T) {
	content := readRepoFile(t, ".golangci.yml")
	if !regexp.MustCompile(`(?m)^version:\s*"?2"?\s*$`).MatchString(content) {
		t.Error(`REQ-070: .golangci.yml must start with version: "2" (golangci-lint v2 schema)`)
	}
	// v1-only top-level keys would make a v2 binary fail to load the file.
	for _, legacy := range []string{"\nrun:\n  skip-dirs", "\nlinters-settings:", "\nservice:"} {
		if strings.Contains(content, legacy) {
			t.Errorf("REQ-070: .golangci.yml contains the v1-only key %q", strings.TrimSpace(legacy))
		}
	}
}
