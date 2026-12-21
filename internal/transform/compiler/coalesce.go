package compiler

import (
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// MaxCoalesceUses caps how many call sites a static component may be inlined into
// before keeping it as a separate component to preserve DRY and bundle size.
const MaxCoalesceUses = 2

// MaxCoalesceHTMLBytes caps the static HTML size eligible for coalescing.
const MaxCoalesceHTMLBytes = 512

// StaticComponent describes a pure-static, side-effect-free component eligible
// for template coalescing ("qualance") into its parent component's <template>.
type StaticComponent struct {
	Name  string
	Node  *jsxNode
	Props map[string]string
	Size  int
	Uses  int
}

var hookNames = map[string]bool{
	"useState": true, "useReducer": true, "useEffect": true, "useLayoutEffect": true,
	"useRef": true, "useMemo": true, "useCallback": true, "useContext": true,
	"useOptimistic": true, "useActionState": true, "useTransition": true,
}

func hasAnyHookCall(sf *tsshim.SourceFile) bool {
	found := false
	tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
		if found {
			return false
		}
		if n.Kind == tsshim.KindCallExpression {
			callee := tsshim.NodeText(sf, n.AsCallExpression().Expression)
			callee = strings.TrimPrefix(callee, "React.")
			if hookNames[callee] {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// AnalyzeStaticComponents scans source files using the official TypeScript/tsc AST
// and returns pure-static components eligible for coalescing within DRY budgets.
func AnalyzeStaticComponents(sources map[string]string) map[string]*StaticComponent {
	candidates := map[string]*StaticComponent{}
	parsed := make(map[string]*tsshim.SourceFile, len(sources))

	for path, src := range sources {
		sf := tsshim.ParseFile(path, src)
		parsed[path] = sf
		if hasAnyHookCall(sf) {
			continue
		}
		funcs := tsshim.TopLevelFunctions(sf)
		var comp *tsshim.FuncInfo
		for i := range funcs {
			if isComponentTag(funcs[i].Name) {
				comp = &funcs[i]
				break
			}
		}
		if comp == nil {
			continue
		}
		node := findReturnedJSX(sf, comp.Node)
		if node == nil || !canUnrollNode(node) {
			continue
		}
		propName, propsMap, propKeys, restProp := parseComponentProps(comp.ParamsText)
		if propName != "$p" || len(propKeys) > 0 || restProp != "" || hasNonPropExpr(node, propsMap) {
			continue
		}
		var sizeBuf strings.Builder
		renderStaticHTML(node, propsMap, &sizeBuf, true)
		size := sizeBuf.Len()
		if size > MaxCoalesceHTMLBytes {
			continue
		}
		candidates[comp.Name] = &StaticComponent{
			Name:  comp.Name,
			Node:  node,
			Props: propsMap,
			Size:  size,
		}
	}

	// Count call-site occurrences via official AST (never matches strings/comments).
	for _, sf := range parsed {
		tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
			if n.Kind == tsshim.KindJsxSelfClosingElement {
				tag := tsshim.NodeText(sf, n.AsJsxSelfClosingElement().TagName)
				if c, ok := candidates[tag]; ok {
					c.Uses++
				}
			} else if n.Kind == tsshim.KindJsxElement {
				tag := tsshim.NodeText(sf, n.AsJsxElement().OpeningElement.AsJsxOpeningElement().TagName)
				if c, ok := candidates[tag]; ok {
					c.Uses++
				}
			}
			return true
		})
	}

	for name, c := range candidates {
		if c.Uses == 0 || c.Uses > MaxCoalesceUses {
			delete(candidates, name)
		}
	}
	return candidates
}

// CoalesceJSX inlines eligible pure-static child component tags using official
// TypeScript/tsc AST spans (zero regexes, emits valid JSX `/>` for void tags).
func CoalesceJSX(filename, src string, candidates map[string]*StaticComponent) (string, int) {
	if len(candidates) == 0 {
		return src, 0
	}
	sf := tsshim.ParseFile(filename, src)
	imported := map[string]*StaticComponent{}
	for _, imp := range tsshim.ExtractImports(sf) {
		if !strings.HasPrefix(imp.Specifier, ".") {
			continue
		}
		localName := strings.Trim(imp.ClauseText, "{} ")
		if cand, ok := candidates[localName]; ok {
			imported[localName] = cand
		}
	}
	if len(imported) == 0 {
		return src, 0
	}

	var edits []tsshim.TextEdit
	tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
		if n.Kind != tsshim.KindJsxSelfClosingElement {
			return true
		}
		el := n.AsJsxSelfClosingElement()
		name := tsshim.NodeText(sf, el.TagName)
		cand, ok := imported[name]
		if !ok {
			return true
		}
		env := map[string]string{}
		for k, def := range cand.Props {
			env[k] = def
		}
		for _, a := range tsshim.ExtractJsxAttrs(sf, el.Attributes) {
			if a.IsExpr || a.IsSpread {
				return false
			}
			if a.IsBool {
				env[a.Name] = "true"
			} else {
				env[a.Name] = a.Value
			}
		}
		var buf strings.Builder
		renderStaticHTML(cand.Node, env, &buf, true)
		s, e := tsshim.NodeSpan(sf, n)
		edits = append(edits, tsshim.TextEdit{Start: s, End: e, Text: buf.String()})
		return false
	})

	if len(edits) == 0 {
		return src, 0
	}
	return tsshim.ApplyEdits(src, edits), len(edits)
}

func hasNonPropExpr(n *jsxNode, props map[string]string) bool {
	if n.isExpr {
		e := strings.TrimSpace(n.expr)
		if _, ok := props[e]; ok {
			return false
		}
		if _, ok := parseStaticScalar(e); ok {
			return false
		}
		return true
	}
	for _, a := range n.attrs {
		if a.isExpr {
			if _, ok := props[strings.TrimSpace(a.expr)]; !ok {
				return true
			}
		}
	}
	for _, ch := range n.children {
		if hasNonPropExpr(ch, props) {
			return true
		}
	}
	return false
}
