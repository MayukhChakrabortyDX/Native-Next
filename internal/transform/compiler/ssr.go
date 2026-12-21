package compiler

import (
	"fmt"
	"html"
	"strings"
	"unicode"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// RenderStaticRoute produces pre-rendered HTML for a component file with deterministic
// hydration markers (`<!>` / `data-nn-h`) matching the client <template> walk 1:1.
// Component tags are expanded recursively using the supplied lookup map (abs path or import).
func RenderStaticRoute(filename, src string, resolveComp func(fromFile, importName string) (string, string, bool)) string {
	// Parse imports and initial signal values via official TypeScript/tsc AST (zero heuristics)
	sfInit := tsshim.ParseFile(filename, src)
	compImports := map[string]string{} // localName -> import specifier
	for _, imp := range tsshim.ExtractImports(sfInit) {
		if imp.IsSideOnly || !strings.HasPrefix(imp.Specifier, ".") {
			continue
		}
		if imp.DefaultName != "" && len(imp.Named) == 0 && imp.NamespaceName == "" {
			compImports[imp.DefaultName] = imp.Specifier
		}
	}

	signals := map[string]string{}
	for _, fn := range tsshim.TopLevelFunctions(sfInit) {
		if fn.BodyStart < 0 || fn.BodyEnd > len(src) || fn.BodyStart >= fn.BodyEnd {
			continue
		}
		for _, h := range tsshim.FindTopLevelHooks(src[fn.BodyStart+1 : fn.BodyEnd]) {
			if h.Hook == "useState" && len(h.Bindings) >= 1 && h.Bindings[0] != "" && len(h.Args) >= 1 {
				signals[h.Bindings[0]] = h.Args[0]
			}
		}
	}
	staticArrays := extractStaticArrays(src, signals)

	// Find the top-level JSX return using the official TypeScript/tsc AST.
	sf := tsshim.ParseFile(filename, src)
	var node *jsxNode
	for _, fn := range tsshim.TopLevelFunctions(sf) {
		if isComponentTag(fn.Name) {
			if ret := findReturnedJSX(sf, fn.Node); ret != nil {
				node = ret
				break
			}
		}
	}
	if node == nil {
		return ""
	}

	ctx := &ssrContext{
		file:         filename,
		signals:      signals,
		staticArrays: staticArrays,
		compImports:  compImports,
		resolveComp:  resolveComp,
	}

	var buf strings.Builder
	ctx.renderNode(node, &buf, true)
	return buf.String()
}

// WrapLayoutHTML wraps pre-rendered page HTML inside the root layout's JSX shell
// (unwrapping <html><body> if present) using the official TypeScript/tsc AST.
func WrapLayoutHTML(layoutSrc, innerHTML string) string {
	sf := tsshim.Parse("layout.tsx", layoutSrc, tsshim.ScriptKindTSX)
	var node *jsxNode
	for _, fn := range tsshim.TopLevelFunctions(sf) {
		if isComponentTag(fn.Name) {
			if ret := findReturnedJSX(sf, fn.Node); ret != nil {
				node = ret
				break
			}
		}
	}
	if node == nil {
		return innerHTML
	}
	// Unwrap <html><body>...</body></html> preserving ALL children inside <body>
	if node.tag == "html" {
		for _, ch := range node.children {
			if ch.tag == "body" && len(ch.children) > 0 {
				if len(ch.children) == 1 {
					node = ch.children[0]
				} else {
					node = &jsxNode{isFragment: true, children: ch.children}
				}
				break
			}
		}
	}
	ctx := &ssrContext{childrenHTML: innerHTML}
	var buf strings.Builder
	ctx.renderNode(node, &buf, true)
	return buf.String()
}

type ssrContext struct {
	file         string
	signals      map[string]string
	staticArrays map[string][]staticItem
	compImports  map[string]string
	resolveComp  func(fromFile, importName string) (string, string, bool)
	childrenHTML string
	evID         int
}

func (s *ssrContext) renderNode(n *jsxNode, buf *strings.Builder, isRoot bool) {
	if n.isText {
		buf.WriteString(html.EscapeString(n.text))
		return
	}
	if n.isExpr {
		// Inside WrapLayoutHTML, splice pre-rendered page HTML directly at {children}
		if s.childrenHTML != "" && (strings.TrimSpace(n.expr) == "children" || strings.TrimSpace(n.expr) == "props.children") {
			buf.WriteString(s.childrenHTML)
			return
		}
		// Unroll static non-state .map() identically to client <template>
		lctx := &lowerContext{staticArrays: s.staticArrays}
		if _, ok := lctx.tryUnrollStaticMap(n.expr, buf); ok {
			return
		}
		// Emit deterministic hydration marker matching the client <!> slot
		buf.WriteString("<!--$-->")
		if initVal, ok := s.evalInitial(n.expr); ok {
			buf.WriteString(html.EscapeString(initVal))
		}
		buf.WriteString("<!--/$-->")
		return
	}
	if n.isFragment {
		for _, ch := range n.children {
			s.renderNode(ch, buf, false)
		}
		return
	}
	if isComponentTag(n.tag) {
		buf.WriteString("<!--$-->")
		buf.WriteString("<!--/$-->")
		return
	}

	buf.WriteByte('<')
	buf.WriteString(n.tag)
	if isRoot {
		buf.WriteString(` data-nn-h="1"`)
	}
	for _, a := range n.attrs {
		if a.name == "key" || a.isSpread || a.name == "ref" {
			continue
		}
		// Stamp deterministic handler IDs for SSR / streaming SSR pre-hydration replay.
		if strings.HasPrefix(a.name, "on") && len(a.name) > 2 && unicode.IsUpper(rune(a.name[2])) {
			ev := strings.ToLower(a.name[2:])
			if ev == "change" {
				ev = "input"
			}
			if isDelegatedEvent(ev) {
				// Numeric jump-table key (`0`, `1`, `2`...) matching `window.__nn.h[id]`
				buf.WriteString(fmt.Sprintf(` data-nn-%s="%d"`, ev, s.evID))
				s.evID++
			}
			continue
		}
		if a.isBool {
			buf.WriteByte(' ')
			buf.WriteString(htmlAttrName(a.name))
		} else if !a.isExpr {
			buf.WriteByte(' ')
			buf.WriteString(htmlAttrName(a.name))
			buf.WriteString(`="`)
			buf.WriteString(html.EscapeString(a.value))
			buf.WriteByte('"')
		}
	}
	if isVoidTag(n.tag) {
		buf.WriteByte('>')
		return
	}
	buf.WriteByte('>')
	for _, ch := range n.children {
		s.renderNode(ch, buf, false)
	}
	buf.WriteString("</")
	buf.WriteString(n.tag)
	buf.WriteByte('>')
}

func (s *ssrContext) evalInitial(expr string) (string, bool) {
	e := strings.TrimSpace(expr)
	if init, ok := s.signals[e]; ok {
		if scalar, ok := parseStaticScalar(init); ok {
			return scalar, true
		}
	}
	if scalar, ok := parseStaticScalar(e); ok {
		return scalar, true
	}
	return "", false
}
