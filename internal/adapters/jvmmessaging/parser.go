package jvmmessaging

// Parser reads the facts of one Java source file. The Extractor depends only on this interface, so the parser build
// (ADR-0005, docs/spikes/jvm-parser-build.md: gotreesitter, since ISSUES-47) is injected and can be replaced.
// A Parser need not be safe for concurrent use: the Extractor builds one per Extract call.
type Parser interface {
	// Parse returns the facts of src. Only a listener whose annotation is one of annotations is reported; an
	// annotation matches by its simple name or its qualified name as written. Only a publish site is reported
	// whose receiver's declared type is one of publisherTypes, matched the same way. A source with a syntax error returns
	// the facts it could read with SyntaxError set; a failure to parse at all is returned as an error, never a panic.
	Parse(src []byte, annotations, publisherTypes []string) (File, error)
}

// File holds what the Extractor needs from one Java source file, as written in the source.
type File struct {
	// Package is the declared package, empty for the default package.
	Package string
	// Imports are the single-type and wildcard imports as written ("a.b.C", "a.b.*"); static imports are left out.
	Imports []string
	// Types are the types the file declares, nested ones joined with dots ("Outer", "Outer.Inner").
	Types []string
	// Extends maps a declared type to the name of its superclass as written ("Base", "Base<T>", "a.b.Base"); a type
	// with no extends clause is absent.
	Extends   map[string]string
	Listeners []Listener
	// PublisherFields are the fields the file declares whose type is a configured publisher type.
	PublisherFields []PublisherField
	// Publishes are the calls on a receiver of a configured publisher type.
	Publishes   []PublishSite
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

// PublisherField is a field whose declared type is a configured publisher type.
type PublisherField struct {
	// Class is the declaring class, nested ones joined with dots; Name is the field name.
	Class, Name string
}

// PublishSite is a call on a receiver whose declared type is a configured publisher type, such as a template that
// sends a message to a broker.
type PublishSite struct {
	// Class is the declaring class, nested ones joined with dots; Method is the calling method.
	Class, Method string
	// Publisher is the receiver's declared type as written. It is empty for a call on a simple-name receiver that
	// the calling class does not declare (no field, parameter or local of that name): the receiver may be a field
	// inherited from a superclass, and Receiver names it.
	Publisher string
	// Receiver is the receiver's name when Publisher is empty.
	Receiver string
	// Payload is the type of the message the call sends, as written, generic arguments kept. It is empty when the
	// parser could not tell the type, for example a payload built by a call it cannot follow.
	Payload string
	// TypeParams are the type parameter names in scope (class and method), so a payload named T is not a type.
	TypeParams []string
	// Topics are the string-literal Topic arguments of the call; arguments that are not literals are left out.
	Topics []string
	// Line is the 1-based line of the call.
	Line int
}
