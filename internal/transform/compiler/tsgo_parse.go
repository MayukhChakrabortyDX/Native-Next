package compiler

import (
	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// ParseTSX parses any TypeScript/TSX/JS/JSX file using Microsoft's official
// native Go TypeScript AST (`github.com/microsoft/TypeScript/tsc/shim`).
func ParseTSX(filename, src string) *tsshim.SourceFile {
	return tsshim.ParseFile(filename, src)
}
