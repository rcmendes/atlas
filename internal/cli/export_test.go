package cli

import "github.com/rcmendes/atlas/internal/ports"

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
