package compiler

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

type staticItem = tsshim.StaticArrayItem

// extractStaticArrays extracts non-state `const name = [...]` literals using
// Microsoft's official TypeScript/tsc AST (zero regexes, zero manual parsing).
func extractStaticArrays(src string, signals map[string]string) map[string][]staticItem {
	sf := tsshim.ParseFile("__nn_arr.tsx", src)
	return tsshim.ExtractStaticArrays(sf, signals)
}

func parseStaticScalar(s string) (string, bool) {
	_, n := tsshim.ParseExpr(s)
	if n == nil {
		return "", false
	}
	switch n.Kind {
	case tsshim.KindStringLiteral, tsshim.KindNumericLiteral:
		return n.Text(), true
	case tsshim.KindTrueKeyword:
		return "true", true
	case tsshim.KindFalseKeyword:
		return "false", true
	}
	return "", false
}

// tryUnrollStaticMap checks if `expr` is a `.map()` over a non-state static array
// using the official TypeScript/tsc AST. Unrolls every iteration directly into static HTML
// and returns (emittedDOMChildCount, ok) so sibling childNodes[idx] indices never drift.
func (c *lowerContext) tryUnrollStaticMap(expr string, htmlBuf *strings.Builder) (int, bool) {
	mc, ok := tsshim.ParseMapCall(expr)
	if !ok {
		return 0, false
	}

	var items []staticItem
	_, arrNode := tsshim.ParseExpr(mc.ArrayExpr)
	if parsed, ok := tsshim.ExtractStaticArrayLiteralNode(arrNode); ok {
		items = parsed
	} else if known, ok := c.staticArrays[strings.TrimSpace(mc.ArrayExpr)]; ok {
		items = known
	} else {
		return 0, false
	}

	node, _, ok := parseJSX(mc.BodyText)
	if !ok || !canUnrollNode(node) {
		return 0, false
	}

	for i, it := range items {
		env := map[string]string{}
		if it.IsObj {
			for k, v := range it.Fields {
				env[mc.ItemParam+"."+k] = v
			}
		} else {
			env[mc.ItemParam] = it.Scalar
		}
		if mc.IdxParam != "" {
			env[mc.IdxParam] = fmt.Sprintf("%d", i)
		}
		if !allExprsResolvable(node, env) {
			return 0, false
		}
	}

	for i, it := range items {
		env := map[string]string{}
		if it.IsObj {
			for k, v := range it.Fields {
				env[mc.ItemParam+"."+k] = v
			}
		} else {
			env[mc.ItemParam] = it.Scalar
		}
		if mc.IdxParam != "" {
			env[mc.IdxParam] = fmt.Sprintf("%d", i)
		}
		renderStaticHTML(node, env, htmlBuf, false)
	}
	perItem := 1
	if node.isFragment {
		perItem = len(node.children)
	}
	return len(items) * perItem, true
}

func allExprsResolvable(n *jsxNode, env map[string]string) bool {
	if n.isExpr {
		_, ok := evalStaticExpr(n.expr, env)
		return ok
	}
	for _, a := range n.attrs {
		if a.isExpr {
			if _, ok := evalStaticExpr(a.expr, env); !ok {
				return false
			}
		}
	}
	for _, ch := range n.children {
		if !allExprsResolvable(ch, env) {
			return false
		}
	}
	return true
}

func canUnrollNode(n *jsxNode) bool {
	if n.isText || n.isExpr {
		return true
	}
	if n.isFragment || isComponentTag(n.tag) {
		return false
	}
	for _, a := range n.attrs {
		if a.isSpread || strings.HasPrefix(a.name, "on") || a.name == "ref" {
			return false
		}
	}
	for _, ch := range n.children {
		if !canUnrollNode(ch) {
			return false
		}
	}
	return true
}

func renderStaticHTML(n *jsxNode, env map[string]string, buf *strings.Builder, jsxMode bool) {
	if n.isText {
		buf.WriteString(html.EscapeString(n.text))
		return
	}
	if n.isExpr {
		val, _ := evalStaticExpr(n.expr, env)
		buf.WriteString(html.EscapeString(val))
		return
	}
	buf.WriteByte('<')
	buf.WriteString(n.tag)
	for _, a := range n.attrs {
		if a.name == "key" {
			continue
		}
		if a.isBool {
			buf.WriteByte(' ')
			buf.WriteString(htmlAttrName(a.name))
		} else if a.isExpr {
			val, _ := evalStaticExpr(a.expr, env)
			buf.WriteByte(' ')
			buf.WriteString(htmlAttrName(a.name))
			buf.WriteString(`="`)
			buf.WriteString(html.EscapeString(val))
			buf.WriteByte('"')
		} else {
			buf.WriteByte(' ')
			buf.WriteString(htmlAttrName(a.name))
			buf.WriteString(`="`)
			buf.WriteString(html.EscapeString(a.value))
			buf.WriteByte('"')
		}
	}
	if isVoidTag(n.tag) {
		if jsxMode {
			buf.WriteString(" />")
		} else {
			buf.WriteByte('>')
		}
		return
	}
	buf.WriteByte('>')
	for _, ch := range n.children {
		renderStaticHTML(ch, env, buf, jsxMode)
	}
	buf.WriteString("</")
	buf.WriteString(n.tag)
	buf.WriteByte('>')
}

func evalStaticExpr(expr string, env map[string]string) (string, bool) {
	e := strings.TrimSpace(expr)
	if v, ok := env[e]; ok {
		return v, true
	}
	sf, n := tsshim.ParseExpr(e)
	if n == nil {
		return "", false
	}
	switch n.Kind {
	case tsshim.KindStringLiteral, tsshim.KindNumericLiteral:
		return n.Text(), true
	case tsshim.KindTrueKeyword:
		return "true", true
	case tsshim.KindFalseKeyword:
		return "false", true
	case tsshim.KindBinaryExpression:
		be := n.AsBinaryExpression()
		if be.OperatorToken != nil && tsshim.NodeText(sf, be.OperatorToken) == "+" {
			lv, ok1 := evalStaticExpr(tsshim.NodeText(sf, be.Left), env)
			rv, ok2 := evalStaticExpr(tsshim.NodeText(sf, be.Right), env)
			if ok1 && ok2 {
				if ln, err1 := strconv.Atoi(lv); err1 == nil {
					if rn, err2 := strconv.Atoi(rv); err2 == nil {
						return strconv.Itoa(ln + rn), true
					}
				}
			}
		}
	}
	return "", false
}
