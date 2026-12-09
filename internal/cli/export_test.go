package cli

import "github.com/apoema/atlas/internal/ports"

// WithExtractors adds extractors to the scan until the returned func is called.
func WithExtractors(extra ...ports.Extractor) func() {
	old := extractors
	extractors = func() []ports.Extractor { return append(old(), extra...) }
	return func() { extractors = old }
}
