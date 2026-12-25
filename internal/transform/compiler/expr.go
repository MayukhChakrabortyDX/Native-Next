package compiler

import (
	"unicode"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// rewriteExpr rewrites bare signal/memo/prop identifier reads using Microsoft's
// official TypeScript/tsc AST. Automatically handles comments, strings, template
// literals, shorthand `{ count }`, member access `obj.count`, and shadowed params.
func (c *lowerContext) rewriteExpr(expr string) string {
	return tsshim.RewriteExprIdentifiers(expr, c.rewriteSignalsForAST(), c.memos, c.propsMap, c.propName, c.propKeys)
}

// collectDeps returns deduplicated signal names referenced by expr using the
// official TypeScript/tsc AST.
func (c *lowerContext) collectDeps(expr string) []string {
	return tsshim.CollectExprDeps(expr, c.signals, c.memos)
}

func isIdentPart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '$'
}

func isValidIdent(s string) bool {
	if len(s) == 0 {
		return false
	}
	b0 := s[0]
	if !((b0 >= 'a' && b0 <= 'z') || (b0 >= 'A' && b0 <= 'Z') || b0 == '_' || b0 == '$') {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isIdentPart(s[i]) {
			return false
		}
	}
	return true
}

func lastNonWSByte(s string, before int) byte {
	for i := before - 1; i >= 0; i-- {
		if !unicode.IsSpace(rune(s[i])) {
			return s[i]
		}
	}
	return 0
}
