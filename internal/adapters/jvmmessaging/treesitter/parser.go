// Package treesitter is the Java parser build of the JVM messaging Extractor: it reads Java source with the pure-Go
// tree-sitter runtime github.com/odvcencio/gotreesitter and its Java grammar, so the binary still builds with
// CGO_ENABLED=0 (ADR-0005, docs/spikes/jvm-parser-build.md). It implements jvmmessaging.Parser.
package treesitter

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	gts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"

	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging"
)

// javaLanguage loads the Java grammar once; the grammar is read-only and shared by every Parser.
var javaLanguage = sync.OnceValue(grammars.JavaLanguage)

// Parser reads the facts of Java source files. Like every jvmmessaging.Parser it need not be safe for concurrent use.
type Parser struct {
	parser *gts.Parser
}

// New returns a Parser.
func New() *Parser { return &Parser{} }

// Parse implements jvmmessaging.Parser. A panic inside the tree-sitter runtime is returned as an error.
func (p *Parser) Parse(src []byte, annotations, publisherTypes []string) (file jvmmessaging.File, err error) {
	defer func() {
		if r := recover(); r != nil {
			file, err = jvmmessaging.File{}, fmt.Errorf("java parser failed: %v", r)
		}
	}()
	lang := javaLanguage()
	if p.parser == nil {
		p.parser = gts.NewParser(lang)
	}
	tree, err := p.parser.Parse(src)
	if err != nil {
		return jvmmessaging.File{}, fmt.Errorf("parse java: %w", err)
	}
	defer tree.Release()
	root := tree.RootNode()
	w := &walker{src: src, lang: lang, annotations: annotations, publishers: publisherTypes}
	w.walk(root)
	w.file.SyntaxError = root.HasError()
	return w.file, nil
}

// classScope is a type being walked: its dotted name, its type parameters and the fields it declares by name.
type classScope struct {
	name       string
	typeParams []string
	fields     map[string]string
}

type walker struct {
	src         []byte
	lang        *gts.Language
	annotations []string
	publishers  []string
	file        jvmmessaging.File
	classes     []classScope
	// method is the name of the method being walked, locals its parameters and local variables by name, and
	// methodTypeParams its type parameters.
	method           string
	locals           map[string]string
	methodTypeParams []string
}

func (w *walker) text(n *gts.Node) string {
	if n == nil {
		return ""
	}
	return n.Text(w.src)
}

func (w *walker) typ(n *gts.Node) string { return n.Type(w.lang) }

func (w *walker) field(n *gts.Node, name string) *gts.Node { return n.ChildByFieldName(name, w.lang) }

func (w *walker) line(n *gts.Node) int { return int(n.StartPoint().Row) + 1 }

// named returns the named children of n that are not comments.
func (w *walker) named(n *gts.Node) []*gts.Node {
	var out []*gts.Node
	for i := 0; n != nil && i < n.NamedChildCount(); i++ {
		if c := n.NamedChild(i); !strings.HasSuffix(w.typ(c), "comment") {
			out = append(out, c)
		}
	}
	return out
}

func (w *walker) className() string {
	if len(w.classes) == 0 {
		return ""
	}
	return w.classes[len(w.classes)-1].name
}

// typeDeclarations are the node kinds that declare a type.
var typeDeclarations = map[string]bool{
	"class_declaration": true, "record_declaration": true, "interface_declaration": true,
	"enum_declaration": true, "annotation_type_declaration": true,
}

func (w *walker) walk(n *gts.Node) {
	if typeDeclarations[w.typ(n)] {
		w.typeDecl(n)
		return
	}
	switch w.typ(n) {
	case "package_declaration":
		w.file.Package = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(w.text(n), "package"), ";"))
		return
	case "import_declaration":
		w.importDecl(n)
		return
	case "field_declaration":
		w.fieldDecl(n)
		return
	case "method_declaration", "constructor_declaration":
		w.methodDecl(n)
		return
	case "method_invocation":
		w.invocation(n)
	}
	w.walkChildren(n)
}

func (w *walker) walkChildren(n *gts.Node) {
	for i := 0; i < n.NamedChildCount(); i++ {
		w.walk(n.NamedChild(i))
	}
}

func (w *walker) importDecl(n *gts.Node) {
	body := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(w.text(n), "import"), ";"))
	if strings.HasPrefix(body, "static ") || strings.HasPrefix(body, "static\t") || strings.HasPrefix(body, "static\n") {
		return
	}
	w.file.Imports = append(w.file.Imports, strings.Join(strings.Fields(body), ""))
}

func (w *walker) typeDecl(n *gts.Node) {
	name := w.text(w.field(n, "name"))
	if len(w.classes) > 0 {
		name = w.className() + "." + name
	}
	w.file.Types = append(w.file.Types, name)
	if sc := w.field(n, "superclass"); sc != nil {
		if kids := w.named(sc); len(kids) > 0 {
			if w.file.Extends == nil {
				w.file.Extends = map[string]string{}
			}
			w.file.Extends[name] = w.text(kids[0])
		}
	}
	scope := classScope{name: name, typeParams: w.typeParams(w.field(n, "type_parameters")), fields: map[string]string{}}
	body := w.field(n, "body")
	for _, m := range w.named(body) {
		if w.typ(m) != "field_declaration" {
			continue
		}
		t := w.text(w.field(m, "type"))
		for _, d := range w.declarators(m) {
			scope.fields[w.text(w.field(d, "name"))] = t
		}
	}
	w.classes = append(w.classes, scope)
	savedMethod, savedLocals, savedParams := w.method, w.locals, w.methodTypeParams
	w.method, w.locals, w.methodTypeParams = "", nil, nil
	if body != nil {
		w.walkChildren(body)
	}
	w.method, w.locals, w.methodTypeParams = savedMethod, savedLocals, savedParams
	w.classes = w.classes[:len(w.classes)-1]
}

// declarators returns the variable_declarator children of a field or local variable declaration.
func (w *walker) declarators(n *gts.Node) []*gts.Node {
	var out []*gts.Node
	for _, c := range w.named(n) {
		if w.typ(c) == "variable_declarator" {
			out = append(out, c)
		}
	}
	return out
}

func (w *walker) typeParams(n *gts.Node) []string {
	var out []string
	for _, p := range w.named(n) {
		if w.typ(p) != "type_parameter" {
			continue
		}
		if kids := w.named(p); len(kids) > 0 {
			out = append(out, w.text(kids[0]))
		}
	}
	return out
}

func (w *walker) fieldDecl(n *gts.Node) {
	if len(w.classes) > 0 && matchesType(w.text(w.field(n, "type")), w.publishers) {
		for _, d := range w.declarators(n) {
			w.file.PublisherFields = append(w.file.PublisherFields, jvmmessaging.PublisherField{Class: w.className(), Name: w.text(w.field(d, "name"))})
		}
	}
	w.walkChildren(n)
}

func (w *walker) methodDecl(n *gts.Node) {
	name := w.text(w.field(n, "name"))
	savedMethod, savedLocals, savedParams := w.method, w.locals, w.methodTypeParams
	w.method, w.methodTypeParams = name, w.typeParams(w.field(n, "type_parameters"))
	w.locals = map[string]string{}
	for k, v := range savedLocals {
		w.locals[k] = v
	}
	w.collectLocals(n)
	if w.typ(n) == "method_declaration" {
		w.listeners(n)
	}
	w.walkChildren(n)
	w.method, w.locals, w.methodTypeParams = savedMethod, savedLocals, savedParams
}

// collectLocals records the declared type of every local binding under n, without entering nested types: parameters
// (including typed lambda and catch parameters), local variables, enhanced-for variables, try-with-resources
// resources and instanceof pattern variables. A binding with no declared type (an untyped lambda parameter, a `var`
// without an object creation initialiser) is recorded with an empty type, so it still hides a field of its name and
// is not taken for an inherited one.
func (w *walker) collectLocals(n *gts.Node) {
	for _, c := range w.named(n) {
		if typeDeclarations[w.typ(c)] {
			continue
		}
		switch w.typ(c) {
		case "formal_parameter":
			w.locals[w.text(w.field(c, "name"))] = w.text(w.field(c, "type"))
		case "local_variable_declaration":
			t := w.text(w.field(c, "type"))
			for _, d := range w.declarators(c) {
				w.bind(w.field(d, "name"), t, w.field(d, "value"))
			}
		case "enhanced_for_statement", "resource":
			w.bind(w.field(c, "name"), w.text(w.field(c, "type")), w.field(c, "value"))
		case "catch_formal_parameter":
			w.bind(w.field(c, "name"), "", nil)
		case "instanceof_expression":
			w.bind(w.field(c, "name"), w.text(w.field(c, "right")), nil)
		case "lambda_expression":
			if ps := w.field(c, "parameters"); ps != nil && w.typ(ps) == "identifier" {
				w.bind(ps, "", nil)
			}
		case "inferred_parameters":
			for _, p := range w.named(c) {
				w.bind(p, "", nil)
			}
		}
		w.collectLocals(c)
	}
}

// bind records a local by name. A `var` takes the type of an object creation initialiser, else it has none.
func (w *walker) bind(name *gts.Node, t string, value *gts.Node) {
	if name == nil {
		return
	}
	if t == "var" {
		t = ""
		if value != nil && w.typ(value) == "object_creation_expression" {
			t = w.exprType(value)
		}
	}
	w.locals[w.text(name)] = t
}

func (w *walker) allTypeParams() []string {
	var out []string
	for _, c := range w.classes {
		out = append(out, c.typeParams...)
	}
	return append(out, w.methodTypeParams...)
}

func (w *walker) listeners(m *gts.Node) {
	for _, mods := range w.named(m) {
		if w.typ(mods) != "modifiers" {
			continue
		}
		for _, a := range w.named(mods) {
			if t := w.typ(a); t != "annotation" && t != "marker_annotation" {
				continue
			}
			name := w.text(w.field(a, "name"))
			if !matchesType(name, w.annotations) {
				continue
			}
			w.file.Listeners = append(w.file.Listeners, jvmmessaging.Listener{Class: w.className(), Method: w.method, Annotation: name,
				Args: w.annotationArgs(w.field(a, "arguments")), Params: w.paramTypes(w.field(m, "parameters")),
				TypeParams: w.allTypeParams(), Line: w.line(a)})
		}
	}
}

func (w *walker) paramTypes(ps *gts.Node) []string {
	var out []string
	for _, p := range w.named(ps) {
		if w.typ(p) == "formal_parameter" {
			out = append(out, w.text(w.field(p, "type")))
		}
	}
	return out
}

// annotationArgs reads the string-literal arguments by attribute name; a lone unnamed argument is "value".
func (w *walker) annotationArgs(list *gts.Node) map[string][]string {
	args := map[string][]string{}
	add := func(key string, v *gts.Node) {
		if lits := w.stringLiterals(v); len(lits) > 0 {
			args[key] = append(args[key], lits...)
		}
	}
	for _, a := range w.named(list) {
		if w.typ(a) == "element_value_pair" {
			add(w.text(w.field(a, "key")), w.field(a, "value"))
		} else {
			add("value", a)
		}
	}
	if len(args) == 0 {
		return nil
	}
	return args
}

// stringLiterals returns the values of a string literal, or of the string literals in an array initialiser.
func (w *walker) stringLiterals(n *gts.Node) []string {
	switch {
	case n == nil:
		return nil
	case w.typ(n) == "string_literal":
		if v, ok := w.literalValue(n); ok {
			return []string{v}
		}
	case w.typ(n) == "element_value_array_initializer":
		var out []string
		for _, c := range w.named(n) {
			out = append(out, w.stringLiterals(c)...)
		}
		return out
	}
	return nil
}

// literalValue returns the value of a plain string literal; a text block has no value here.
func (w *walker) literalValue(n *gts.Node) (string, bool) {
	raw := w.text(n)
	if strings.HasPrefix(raw, `"""`) {
		return "", false
	}
	if v, err := strconv.Unquote(raw); err == nil {
		return v, true
	}
	if len(raw) >= 2 {
		return raw[1 : len(raw)-1], true
	}
	return "", false
}

// invocation records a call on a receiver of a configured publisher type, or on a name the class does not declare.
func (w *walker) invocation(n *gts.Node) {
	if len(w.publishers) == 0 || len(w.classes) == 0 {
		return
	}
	obj := w.field(n, "object")
	if obj == nil {
		return
	}
	var recv string
	switch w.typ(obj) {
	case "identifier":
		recv = w.text(obj)
	case "field_access":
		if w.typ(w.field(obj, "object")) != "this" {
			return
		}
		recv = w.text(w.field(obj, "field"))
	default:
		return
	}
	args := w.named(w.field(n, "arguments"))
	if recv == "" || len(args) == 0 {
		return
	}
	site := jvmmessaging.PublishSite{Class: w.className(), Method: w.method, TypeParams: w.allTypeParams(), Line: w.line(n)}
	declared, ok := w.lookup(recv, w.typ(obj) == "field_access")
	switch {
	case ok && matchesType(declared, w.publishers):
		site.Publisher = declared
	case ok:
		return
	case recv[0] >= 'A' && recv[0] <= 'Z', !hasSuperclass(w.file, w.className()):
		return // a type name (a static call), or a class with no superclass to inherit a publisher from
	default:
		site.Receiver = recv
	}
	payload := len(args) - 1
	for i := len(args) - 1; i >= 0; i-- {
		if w.typ(args[i]) != "string_literal" {
			payload = i
			break
		}
	}
	// prefer the last argument whose type the source shows over a headers map, a flag or a topic constant after it
	for i := len(args) - 1; i >= 0; i-- {
		if !literalTypes[w.typ(args[i])] && w.exprType(args[i]) != "" {
			payload = i
			break
		}
	}
	site.Payload = w.exprType(args[payload])
	for i, a := range args {
		if i == payload || w.typ(a) != "string_literal" {
			continue
		}
		if v, ok := w.literalValue(a); ok {
			site.Topics = append(site.Topics, v)
		}
	}
	w.file.Publishes = append(w.file.Publishes, site)
}

// lookup finds the declared type of a name: a parameter or local first (unless the name is reached through this),
// then the fields of the enclosing types, innermost first.
func (w *walker) lookup(name string, fieldOnly bool) (string, bool) {
	if !fieldOnly {
		if t, ok := w.locals[name]; ok {
			return t, true
		}
	}
	for i := len(w.classes) - 1; i >= 0; i-- {
		if t, ok := w.classes[i].fields[name]; ok {
			return t, true
		}
	}
	return "", false
}

// exprType returns the type of an expression as far as its form tells: a string literal, an object creation, a cast,
// or a name that is declared. It returns "" otherwise, for example for the result of a call.
func (w *walker) exprType(n *gts.Node) string {
	switch w.typ(n) {
	case "string_literal":
		return "String"
	case "object_creation_expression":
		return strings.TrimSuffix(w.text(w.field(n, "type")), "<>")
	case "cast_expression":
		return w.text(w.field(n, "type"))
	case "identifier":
		t, _ := w.lookup(w.text(n), false)
		return t
	case "method_invocation":
		return w.builtType(n)
	}
	return ""
}

// literalTypes are the node types of Java literals, none of which is a message payload.
var literalTypes = map[string]bool{
	"string_literal": true, "text_block": true, "character_literal": true, "true": true, "false": true, "null_literal": true,
	"decimal_integer_literal": true, "hex_integer_literal": true, "octal_integer_literal": true, "binary_integer_literal": true,
	"decimal_floating_point_literal": true, "hex_floating_point_literal": true,
}

// builtType returns X for a builder chain X.newBuilder()....build(), the form Avro and protobuf messages are made in.
// shortcut: by the method names alone; any other call has no type here.
func (w *walker) builtType(n *gts.Node) string {
	if w.text(w.field(n, "name")) != "build" {
		return ""
	}
	for cur := w.field(n, "object"); cur != nil && w.typ(cur) == "method_invocation"; cur = w.field(cur, "object") {
		if w.text(w.field(cur, "name")) != "newBuilder" {
			continue
		}
		obj := w.field(cur, "object")
		if obj == nil {
			return ""
		}
		switch w.typ(obj) {
		case "identifier", "field_access", "scoped_identifier":
			return w.text(obj)
		}
		return ""
	}
	return ""
}

// matchesType says whether a type or annotation name as written is one of names, by its simple name or as written.
// Generic arguments are ignored.
func matchesType(written string, names []string) bool {
	if i := strings.IndexByte(written, '<'); i >= 0 {
		written = written[:i]
	}
	written = strings.TrimSpace(written)
	for _, n := range names {
		if written == n || simple(written) == n || written == simple(n) {
			return true
		}
	}
	return false
}

func simple(name string) string {
	return name[strings.LastIndexByte(name, '.')+1:]
}

// hasSuperclass says whether the file declares class with an extends clause.
func hasSuperclass(f jvmmessaging.File, class string) bool {
	_, ok := f.Extends[class]
	return ok
}
