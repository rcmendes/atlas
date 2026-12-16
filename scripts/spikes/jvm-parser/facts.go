// Package jvmparser is a throwaway spike harness: it extracts the facts the JVM messaging
// Extractor needs from Java source, so parser builds can be compared on the same fixtures.
package jvmparser

// Settings are the Extractor settings the spike stands in for: the annotation that marks a
// listener and the publisher method name. Neutral names only.
type Settings struct {
	ListenerAnnotation string
	PublishMethod      string
}

// DefaultSettings are the settings the fixtures use.
var DefaultSettings = Settings{ListenerAnnotation: "Listen", PublishMethod: "send"}

// JavaParser is the seam between the JVM messaging Extractor and a parser build. It turns
// Java source bytes into the sorted fact lines the shared fixture test compares, and says
// whether the source had a syntax error. Any implementation must pass TestFixtureFacts.
type JavaParser interface {
	Parse(src []byte, s Settings) (facts []string, hasSyntaxError bool, err error)
}

// ParserFunc adapts a function to JavaParser.
type ParserFunc func(src []byte, s Settings) ([]string, bool, error)

// Parse calls f.
func (f ParserFunc) Parse(src []byte, s Settings) ([]string, bool, error) { return f(src, s) }
