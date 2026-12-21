package compiler

import (
	"fmt"
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// ServerAction describes an exported async function inside a `'use server'` module.
type ServerAction struct {
	ID         string // e.g. "act_a1b2c3"
	Name       string // exported JS function name
	SourceFile string // original file path
}

// ExtractServerActions uses the official TypeScript/tsc AST to detect `'use server'`
// modules and extract exported async functions, emitting zero-runtime RPC client stubs.
func ExtractServerActions(idPrefix, filename, src string) (actions []ServerAction, clientStub string, isServerModule bool) {
	sf := tsshim.ParseFile(filename, src)
	if tsshim.Directive(sf) != "use server" {
		return nil, "", false
	}

	var b strings.Builder
	b.WriteString("// Auto-generated Native Next Server Action RPC client stubs (zero server code leaked)\n")
	for _, fn := range tsshim.TopLevelFunctions(sf) {
		if !fn.IsExported || !fn.IsAsync {
			continue
		}
		id := fmt.Sprintf("%s_%s", idPrefix, fn.Name)
		actions = append(actions, ServerAction{
			ID:         id,
			Name:       fn.Name,
			SourceFile: filename,
		})
		exportKW := "export async function"
		if fn.IsDefault {
			exportKW = "export default async function"
		}
		b.WriteString(fmt.Sprintf(
			"%s %s(...args: any[]) {\n"+
				"  const res = await fetch(\"/_nn_action/%s\", {\n"+
				"    method: \"POST\",\n"+
				"    headers: { \"content-type\": \"application/json\" },\n"+
				"    body: JSON.stringify(args),\n"+
				"  });\n"+
				"  if (!res.ok) throw new Error(await res.text());\n"+
				"  return res.json();\n"+
				"}\n",
			exportKW, fn.Name, id,
		))
	}
	return actions, b.String(), true
}
