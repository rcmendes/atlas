package cli

import (
	"fmt"
	"io"

	"github.com/rcmendes/atlas/internal/buildinfo"
)

// version prints the release version and commit stamped into the binary.
func version(stdout io.Writer) {
	v, commit := buildinfo.Resolve()
	if commit == "" {
		fmt.Fprintf(stdout, "atlas %s\n", v)
		return
	}
	fmt.Fprintf(stdout, "atlas %s (%s)\n", v, shortSHA(commit))
}

// shortSHA trims a commit SHA for display, keeping full SHAs unambiguous.
func shortSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}
