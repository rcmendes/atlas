package jvmparser

import (
	"sort"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	java "github.com/tree-sitter/tree-sitter-java/bindings/go"
)

func init() { registered["tree-sitter-cgo"] = extractTreeSitterCgo }

func extractTreeSitterCgo(src []byte, s Settings) ([]string, bool, error) {
	p := sitter.NewParser()
	defer p.Close()
	if err := p.SetLanguage(sitter.NewLanguage(java.Language())); err != nil {
		return nil, false, err
	}
	tree := p.Parse(src, nil)
	defer tree.Close()
	root := tree.RootNode()
	w := &tsWalker{src: src, s: s}
	w.walk(root, nil, "")
	sort.Strings(w.facts)
	return w.facts, root.HasError(), nil
}

type tsWalker struct {
	src   []byte
	s     Settings
	facts []string
}

func (w *tsWalker) text(n *sitter.Node) string { return n.Utf8Text(w.src) }

func (w *tsWalker) add(f string) { w.facts = append(w.facts, f) }

func (w *tsWalker) walk(n *sitter.Node, classes []string, method string) {
	switch n.Kind() {
	case "package_declaration":
		w.add("package " + strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(w.text(n), "package"), ";")))
		return
	case "import_declaration":
		w.add("import " + strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(w.text(n), "import"), ";")))
		return
	case "class_declaration", "record_declaration", "interface_declaration", "enum_declaration":
		name := w.text(n.ChildByFieldName("name"))
		classes = append(append([]string(nil), classes...), name)
		if sc := n.ChildByFieldName("superclass"); sc != nil {
			w.add("extends " + strings.Join(classes, ".") + " " + typeBase(w.text(sc.NamedChild(0))))
		}
	case "field_declaration":
		if len(classes) > 0 {
			t := w.text(n.ChildByFieldName("type"))
			if d := n.ChildByFieldName("declarator"); d != nil {
				w.add("field " + strings.Join(classes, ".") + "." + w.text(d.ChildByFieldName("name")) + " " + t)
			}
		}
	case "method_declaration":
		method = w.text(n.ChildByFieldName("name"))
		if w.hasAnnotation(n) {
			var types []string
			if ps := n.ChildByFieldName("parameters"); ps != nil {
				for i := uint(0); i < ps.NamedChildCount(); i++ {
					if pn := ps.NamedChild(i); pn.Kind() == "formal_parameter" {
						types = append(types, w.text(pn.ChildByFieldName("type")))
					}
				}
			}
			w.add("listener " + strings.Join(classes, ".") + "." + method + " (" + strings.Join(types, ",") + ")")
		}
	case "method_invocation":
		if w.text(n.ChildByFieldName("name")) == w.s.PublishMethod && n.ChildByFieldName("object") != nil {
			if args := n.ChildByFieldName("arguments"); args != nil && args.NamedChildCount() > 0 {
				last := args.NamedChild(args.NamedChildCount() - 1)
				arg := w.text(last)
				if last.Kind() == "object_creation_expression" {
					arg = "new " + w.text(last.ChildByFieldName("type"))
				}
				w.add("send " + strings.Join(classes, ".") + "." + method + " " + w.text(n.ChildByFieldName("object")) + "." + w.s.PublishMethod + " arg=" + arg)
			}
		}
	}
	for i := uint(0); i < n.NamedChildCount(); i++ {
		w.walk(n.NamedChild(i), classes, method)
	}
}

func (w *tsWalker) hasAnnotation(m *sitter.Node) bool {
	for i := uint(0); i < m.NamedChildCount(); i++ {
		mods := m.NamedChild(i)
		if mods.Kind() != "modifiers" {
			continue
		}
		for j := uint(0); j < mods.NamedChildCount(); j++ {
			a := mods.NamedChild(j)
			if a.Kind() == "annotation" || a.Kind() == "marker_annotation" {
				if w.text(a.ChildByFieldName("name")) == w.s.ListenerAnnotation {
					return true
				}
			}
		}
	}
	return false
}

// typeBase drops generic arguments: BaseHandler<String> -> BaseHandler.
func typeBase(t string) string {
	if i := strings.IndexByte(t, '<'); i >= 0 {
		return t[:i]
	}
	return t
}
