package compiler

import (
	"html"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// convertTSXNode converts an official Microsoft TypeScript/tsc JSX AST node
// directly into our IR jsxNode. Zero regexes, zero custom JSX lexing.
func convertTSXNode(sf *tsshim.SourceFile, n *tsshim.Node) *jsxNode {
	if n == nil {
		return nil
	}
	n = tsshim.UnwrapParens(n)
	switch n.Kind {
	case tsshim.KindJsxText:
		jt := n.AsJsxText()
		if jt.ContainsOnlyTriviaWhiteSpaces {
			return nil
		}
		// Preserve significant boundary spaces adjacent to JSX expressions (e.g. "Count: {n}")
		// and decode JSX HTML entities (e.g. "&apos;" -> "'") so <template> escaping never double-escapes.
		src := sf.Text()
		raw := normalizeJSXText(html.UnescapeString(src[n.Pos():n.End()]))
		if raw == "" {
			return nil
		}
		return &jsxNode{isText: true, text: raw}

	case tsshim.KindJsxExpression:
		jx := n.AsJsxExpression()
		if jx.Expression == nil {
			return nil
		}
		return &jsxNode{isExpr: true, expr: tsshim.NodeText(sf, jx.Expression)}

	case tsshim.KindJsxSelfClosingElement:
		el := n.AsJsxSelfClosingElement()
		node := &jsxNode{tag: tsshim.NodeText(sf, el.TagName)}
		for _, a := range tsshim.ExtractJsxAttrs(sf, el.Attributes) {
			node.attrs = append(node.attrs, jsxAttr{
				name:     a.Name,
				value:    a.Value,
				expr:     a.Expr,
				isExpr:   a.IsExpr,
				isBool:   a.IsBool,
				isSpread: a.IsSpread,
			})
		}
		return node

	case tsshim.KindJsxElement:
		el := n.AsJsxElement()
		op := el.OpeningElement.AsJsxOpeningElement()
		node := &jsxNode{tag: tsshim.NodeText(sf, op.TagName)}
		for _, a := range tsshim.ExtractJsxAttrs(sf, op.Attributes) {
			node.attrs = append(node.attrs, jsxAttr{
				name:     a.Name,
				value:    a.Value,
				expr:     a.Expr,
				isExpr:   a.IsExpr,
				isBool:   a.IsBool,
				isSpread: a.IsSpread,
			})
		}
		if el.Children != nil {
			for _, ch := range el.Children.Nodes {
				if cn := convertTSXNode(sf, ch); cn != nil {
					node.children = append(node.children, cn)
				}
			}
		}
		return node

	case tsshim.KindJsxFragment:
		fr := n.AsJsxFragment()
		node := &jsxNode{isFragment: true}
		if fr.Children != nil {
			for _, ch := range fr.Children.Nodes {
				if cn := convertTSXNode(sf, ch); cn != nil {
					node.children = append(node.children, cn)
				}
			}
		}
		return node
	}
	return nil
}

// findReturnedJSX finds the top-level JSX return node of a FunctionDeclaration using
// the official TypeScript/tsc AST.
func findReturnedJSX(sf *tsshim.SourceFile, fnNode *tsshim.Node) *jsxNode {
	if fnNode == nil || fnNode.Kind != tsshim.KindFunctionDeclaration {
		return nil
	}
	body := fnNode.AsFunctionDeclaration().Body
	if body == nil || body.AsBlock() == nil || body.AsBlock().Statements == nil {
		return nil
	}
	for _, stmt := range body.AsBlock().Statements.Nodes {
		if stmt.Kind == tsshim.KindReturnStatement {
			ret := stmt.AsReturnStatement()
			if ret.Expression != nil {
				return convertTSXNode(sf, ret.Expression)
			}
		}
	}
	return nil
}

// parseJSXViaAST parses a JSX snippet string using Microsoft's official TypeScript/tsc parser.
func parseJSXViaAST(src string) (*jsxNode, bool) {
	sf := tsshim.Parse("__nn_expr.tsx", src, tsshim.ScriptKindTSX)
	if sf == nil || sf.Statements == nil || len(sf.Statements.Nodes) == 0 {
		return nil, false
	}
	first := sf.Statements.Nodes[0]
	if first.Kind != tsshim.KindExpressionStatement {
		return nil, false
	}
	node := convertTSXNode(sf, first.AsExpressionStatement().Expression)
	return node, node != nil
}
