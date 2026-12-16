package jvmmessaging

import (
	"slices"
	"strings"
)

// javaLang holds the names a Java file may use without importing them; none is a Message type.
var javaLang = map[string]bool{
	"boolean": true, "byte": true, "char": true, "short": true, "int": true, "long": true, "float": true, "double": true,
	"String": true, "Object": true, "Integer": true, "Long": true, "Short": true, "Byte": true, "Boolean": true,
	"Character": true, "Double": true, "Float": true, "Number": true, "CharSequence": true, "Void": true,
}

// payloadType picks the payload type of a listener as written: the first parameter, and for a wrapper with
// generic arguments (Record<K, V>, List<V>) its last type argument. ok is false when there is no parameter.
// shortcut: the first parameter is the payload and a wrapper carries it as its last type argument; a listener
// with another shape resolves to the wrong type or an Unresolved use.
func payloadType(params []string) (string, bool) {
	if len(params) == 0 {
		return "", false
	}
	t := strings.TrimSpace(params[0])
	for {
		open := strings.Index(t, "<")
		if open < 0 || !strings.HasSuffix(t, ">") {
			break
		}
		args := splitArgs(t[open+1 : len(t)-1])
		if len(args) == 0 {
			break
		}
		t = strings.TrimSpace(args[len(args)-1])
		t = strings.TrimPrefix(strings.TrimPrefix(t, "? extends "), "? super ")
	}
	return t, true
}

// splitArgs splits generic arguments at top-level commas.
func splitArgs(s string) []string {
	var out []string
	depth, from := 0, 0
	for i, r := range s {
		switch r {
		case '<':
			depth++
		case '>':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[from:i])
				from = i + 1
			}
		}
	}
	return append(out, s[from:])
}

// resolution is what a payload type came to.
type resolution int

const (
	// notMessage: a primitive, a java.lang type, a map or an array of those; the listener is untyped.
	notMessage resolution = iota
	resolved
	unresolved
)

// resolve turns a payload type as written into a qualified name from its own file's package and imports only:
// an explicit import wins, a type the file declares resolves in the file's package, a qualified name is itself, and
// a bare name is in the file's package only when the file has no wildcard import (else it could come from there).
func resolve(f File, class string, typeParams []string, written string) (string, resolution) {
	t := strings.TrimSpace(strings.TrimSuffix(written, "[]"))
	if i := strings.Index(t, "<"); i >= 0 { // a generic type that is not a wrapper we unwrap: use its raw type
		t = strings.TrimSpace(t[:i])
	}
	if t == "" {
		return written, unresolved
	}
	first, rest, nested := strings.Cut(t, ".")
	if slices.Contains(typeParams, t) {
		return t, unresolved
	}
	qualify := func(base string) string {
		if nested {
			return base + "." + rest
		}
		return base
	}
	// A declared type, then an explicit import, win over the defaults of the language.
	for scope := class; ; {
		name := t
		if scope != "" {
			name = scope + "." + t
		}
		if slices.Contains(f.Types, name) {
			return join(f.Package, name), resolved
		}
		if scope == "" {
			break
		}
		scope, _, _ = cutLast(scope)
	}
	for _, imp := range f.Imports {
		if strings.HasSuffix(imp, ".*") {
			continue
		}
		if imp == first || strings.HasSuffix(imp, "."+first) {
			return qualify(imp), resolved
		}
	}
	if javaLang[t] || strings.HasPrefix(t, "java.lang.") {
		return t, notMessage
	}
	if nested && first != "" && first[0] >= 'a' && first[0] <= 'z' { // a package-qualified name
		return t, resolved
	}
	for _, imp := range f.Imports {
		if strings.HasSuffix(imp, ".*") {
			return t, unresolved
		}
	}
	return join(f.Package, t), resolved
}

func join(pkg, name string) string {
	if pkg == "" {
		return name
	}
	return pkg + "." + name
}

// cutLast splits "A.B.C" into "A.B" and "C".
func cutLast(s string) (string, string, bool) {
	i := strings.LastIndex(s, ".")
	if i < 0 {
		return "", s, false
	}
	return s[:i], s[i+1:], true
}
