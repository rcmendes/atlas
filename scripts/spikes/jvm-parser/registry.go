package jvmparser

import "strings"

// Extractors lists the parser builds compiled in.
func Extractors() map[string]Extractor {
	return registered
}

var registered = map[string]Extractor{}

// typeBase drops generic arguments: BaseHandler<String> -> BaseHandler.
func typeBase(t string) string {
	if i := strings.IndexByte(t, '<'); i >= 0 {
		return t[:i]
	}
	return t
}
