// Package buildinfo holds the release version and commit stamped into the
// binary at build time, with a fallback to the module build information.
package buildinfo

import "runtime/debug"

// Version and Commit are set at build time:
//
//	go build -ldflags "-X github.com/rcmendes/atlas/internal/buildinfo.Version=v0.1.0 -X github.com/rcmendes/atlas/internal/buildinfo.Commit=$(git rev-parse HEAD)"
//
// Release tarballs and the install script rely on them; "dev" marks a build
// straight from a checkout.
var (
	Version = "dev"
	Commit  = ""
)

// Resolve returns the effective version and commit: the stamped values when
// present, the VCS revision recorded by the go tool for `go install` builds,
// or "dev" with no commit otherwise.
func Resolve() (version, commit string) {
	version, commit = Version, Commit
	if commit == "" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			for _, s := range bi.Settings {
				if s.Key == "vcs.revision" {
					commit = s.Value
				}
			}
		}
	}
	return version, commit
}
