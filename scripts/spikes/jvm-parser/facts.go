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

// Extractor turns Java source into sorted, comparable fact lines.
type Extractor func(src []byte, s Settings) (facts []string, hasError bool, err error)
