package jvmparser

// Extractors lists the parser builds compiled in.
func Extractors() map[string]Extractor {
	return registered
}

var registered = map[string]Extractor{}
