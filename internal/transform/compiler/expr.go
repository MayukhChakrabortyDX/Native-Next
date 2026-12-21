package compiler

import (
	"unicode"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// rewriteExpr rewrites bare signal/memo/prop identifier reads using Microsoft's
// official TypeScript/tsc AST. Automatically handles comments, strings, template
// literals, shorthand `{ count }`, member access `obj.count`, and shadowed params.
func (c *lowerContext) rewriteExpr(expr string) string {
	return tsshim.RewriteExprIdentifiers(expr, c.signals, c.memos, c.propsMap, c.propName, c.propKeys)
}

// collectDeps returns deduplicated signal names referenced by expr using the
// official TypeScript/tsc AST.
func (c *lowerContext) collectDeps(expr string) []string {
	return tsshim.CollectExprDeps(expr, c.signals, c.memos)
}

func isIdentPart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '$'
}

func lastNonWSByte(s string, before int) byte {
	for i := before - 1; i >= 0; i-- {
		if !unicode.IsSpace(rune(s[i])) {
			return s[i]
		}
	}
	return 0
}
