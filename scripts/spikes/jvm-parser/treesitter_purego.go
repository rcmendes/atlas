package jvmparser

import (
	"sort"
	"strings"

	gts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

func init() { Register("gotreesitter-purego", ParserFunc(extractGoTreeSitter)) }

func extractGoTreeSitter(src []byte, s Settings) ([]string, bool, error) {
	lang := grammars.JavaLanguage()
	tree, err := gts.NewParser(lang).Parse(src)
	if err != nil {
		return nil, false, err
	}
	root := tree.RootNode()
	w := &gtsWalker{src: src, s: s, lang: lang}
	w.walk(root, nil, "")
	sort.Strings(w.facts)
	return w.facts, root.HasError(), nil
}

type gtsWalker struct {
	src   []byte
	s     Settings
	lang  *gts.Language
	facts []string
}

func (w *gtsWalker) text(n *gts.Node) string {
	if n == nil {
		return ""
	}
	return n.Text(w.src)
}

func (w *gtsWalker) add(f string) { w.facts = append(w.facts, f) }

func (w *gtsWalker) field(n *gts.Node, name string) *gts.Node {
	return n.ChildByFieldName(name, w.lang)
}

func (w *gtsWalker) walk(n *gts.Node, classes []string, method string) {
	switch n.Type(w.lang) {
	case "package_declaration":
		w.add("package " + strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(w.text(n), "package"), ";")))
		return
	case "import_declaration":
		w.add("import " + strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(w.text(n), "import"), ";")))
		return
	case "class_declaration", "record_declaration", "interface_declaration", "enum_declaration":
		name := w.text(w.field(n, "name"))
		classes = append(append([]string(nil), classes...), name)
		if sc := w.field(n, "superclass"); sc != nil {
			w.add("extends " + strings.Join(classes, ".") + " " + typeBase(w.text(sc.NamedChild(0))))
		}
	case "field_declaration":
		if len(classes) > 0 {
			t := w.text(w.field(n, "type"))
			if d := w.field(n, "declarator"); d != nil {
				w.add("field " + strings.Join(classes, ".") + "." + w.text(w.field(d, "name")) + " " + t)
			}
		}
	case "method_declaration":
		method = w.text(w.field(n, "name"))
		if w.hasAnnotation(n) {
			var types []string
			if ps := w.field(n, "parameters"); ps != nil {
				for i := 0; i < ps.NamedChildCount(); i++ {
					if pn := ps.NamedChild(i); pn.Type(w.lang) == "formal_parameter" {
						types = append(types, w.text(w.field(pn, "type")))
					}
				}
			}
			w.add("listener " + strings.Join(classes, ".") + "." + method + " (" + strings.Join(types, ",") + ")")
		}
	case "method_invocation":
		if w.text(w.field(n, "name")) == w.s.PublishMethod && w.field(n, "object") != nil {
			if args := w.field(n, "arguments"); args != nil && args.NamedChildCount() > 0 {
				last := args.NamedChild(args.NamedChildCount() - 1)
				arg := w.text(last)
				if last.Type(w.lang) == "object_creation_expression" {
					arg = "new " + w.text(w.field(last, "type"))
				}
				w.add("send " + strings.Join(classes, ".") + "." + method + " " + w.text(w.field(n, "object")) + "." + w.s.PublishMethod + " arg=" + arg)
			}
		}
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		w.walk(n.NamedChild(i), classes, method)
	}
}

func (w *gtsWalker) hasAnnotation(m *gts.Node) bool {
	for i := 0; i < m.NamedChildCount(); i++ {
		mods := m.NamedChild(i)
		if mods.Type(w.lang) != "modifiers" {
			continue
		}
		for j := 0; j < mods.NamedChildCount(); j++ {
			a := mods.NamedChild(j)
			if t := a.Type(w.lang); t == "annotation" || t == "marker_annotation" {
				if w.text(w.field(a, "name")) == w.s.ListenerAnnotation {
					return true
				}
			}
		}
	}
	return false
}
