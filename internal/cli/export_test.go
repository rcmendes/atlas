package cli

import (
	"io"

	"github.com/rcmendes/atlas/internal/bootstrap"
	"github.com/rcmendes/atlas/internal/ports"
)

// WithExtractors adds extractors to the scan until the returned func is called.
func WithExtractors(extra ...ports.Extractor) func() {
	old := extractors
	extractors = func() []ports.Extractor { return append(old(), extra...) }
	return func() { extractors = old }
}

// WithGitHubCreator replaces GitHub repository creation until the returned func is called.
func WithGitHubCreator(fake func(ownerName string) (string, error)) func() {
	old := ghCreateRepo
	ghCreateRepo = fake
	return func() { ghCreateRepo = old }
}

// WithRunCmd replaces time-boxed external commands until the returned func is called.
func WithRunCmd(fake func(name string, args ...string) error) func() {
	old := runCmd
	runCmd = fake
	return func() { runCmd = old }
}

// WriteWorkspaceYAML is the workspace.yaml step of setup: from the clones under root, or,
// with root "", for the one Repository at repo into its .atlas folder.
func WriteWorkspaceYAML(root, ws, repo string, stdout io.Writer) error {
	if root == "" {
		r, err := bootstrap.UpdateRepository(repo, ws)
		return reportWrite(stdout, r, err)
	}
	r, err := bootstrap.Update(root, ws)
	return reportWrite(stdout, r, err)
}

// ScanDeps is the wiring of the scan use case, for tests of what the composition root connects.
var ScanDeps = scanDeps
