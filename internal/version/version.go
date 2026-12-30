// Package version holds build metadata injected at link time.
//
// Both values are set with -ldflags, for example:
//
//	go build -ldflags "-X github.com/aviciot/theM-slim/internal/version.Version=v0.1.0 \
//	                   -X github.com/aviciot/theM-slim/internal/version.BuildSHA=$(git rev-parse HEAD)"
//
// They are deliberately plain vars (not consts) so the linker can replace them.
package version

// Version is the human-readable release version. "dev" in unlinked builds.
var Version = "dev"

// BuildSHA is the git commit the binary was built from. "unknown" in unlinked builds.
var BuildSHA = "unknown"

// Info returns the pair as a single string, e.g. "v0.1.0 (abc1234)".
func Info() string {
	return Version + " (" + BuildSHA + ")"
}
