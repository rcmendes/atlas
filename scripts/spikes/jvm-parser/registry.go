package jvmparser

import "strings"

var registered = map[string]JavaParser{}

// Register adds a parser build under a name. Each build registers itself from init, behind
// its own build tag. It panics on a nil parser or a name registered twice.
func Register(name string, p JavaParser) {
	if p == nil {
		panic("jvmparser: Register of nil parser " + name)
	}
	if _, dup := registered[name]; dup {
		panic("jvmparser: parser registered twice: " + name)
	}
	registered[name] = p
}

// Parsers lists the parser builds compiled in.
func Parsers() map[string]JavaParser {
	return registered
}

// typeBase drops generic arguments: BaseHandler<String> -> BaseHandler.
func typeBase(t string) string {
	if i := strings.IndexByte(t, '<'); i >= 0 {
		return t[:i]
	}
	return t
}
