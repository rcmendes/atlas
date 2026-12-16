package jvmmessaging

// Parser reads the facts of one Java source file. The Extractor depends only on this interface, so the parser build
// (ADR-0005, docs/spikes/jvm-parser-build.md: ANTLR, chosen by the user) is injected and can be replaced.
// A Parser need not be safe for concurrent use: the Extractor builds one per Extract call.
type Parser interface {
	// Parse returns the facts of src. Only a listener whose annotation is one of annotations is reported; an
	// annotation matches by its simple name or its qualified name as written. A source with a syntax error returns
	// the facts it could read with SyntaxError set; a failure to parse at all is returned as an error, never a panic.
	Parse(src []byte, annotations []string) (File, error)
}

// File holds what the Extractor needs from one Java source file, as written in the source.
type File struct {
	// Package is the declared package, empty for the default package.
	Package string
	// Imports are the single-type and wildcard imports as written ("a.b.C", "a.b.*"); static imports are left out.
	Imports []string
	// Types are the types the file declares, nested ones joined with dots ("Outer", "Outer.Inner").
	Types       []string
	Listeners   []Listener
	SyntaxError bool
}

// Listener is a method carrying a configured listener annotation.
type Listener struct {
	// Class is the declaring class, nested ones joined with dots.
	Class, Method string
	// Annotation is the annotation name as written.
	Annotation string
	// Args holds the annotation's string-literal arguments by attribute name; a lone unnamed argument is "value".
	// Arguments that are not string literals (constants, expressions) are left out.
	Args map[string][]string
	// Params are the parameter types as written, generic arguments kept, without modifiers or annotations.
	Params []string
	// TypeParams are the type parameter names in scope (class and method), so a payload named T is not a type.
	TypeParams []string
	// Line is the 1-based line of the annotation.
	Line int
}
