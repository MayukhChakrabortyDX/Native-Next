package compiler

import (
	"fmt"
	"sort"
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// ServerAction describes an exported async function inside a `'use server'` module
// or an extracted inline `'use server'` closure inside a Server Component.
type ServerAction struct {
	ID         string // e.g. "act_a1b2c3"
	Name       string // exported JS function name
	SourceFile string // original file path
	BoundVars  []string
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

// ExtractInlineServerActions uses the official TypeScript/tsc AST to detect inline
// `"use server"` async functions nested inside Server Components, captures their
// closed-over variables from the enclosing component scope, hoists them as exported
// server endpoints, and replaces the inline declarations with `__nnServerAction(id, [bound...], hoisted)`.
func ExtractInlineServerActions(idPrefix, filename, src string) (actions []ServerAction, rewritten string, found bool) {
	sf := tsshim.ParseFile(filename, src)
	if sf == nil {
		return nil, src, false
	}
	dir := tsshim.Directive(sf)
	if dir == "use client" || dir == "use server" {
		return nil, src, false
	}

	var edits []tsshim.TextEdit
	var hoisted []string
	seq := 0

	for _, topFn := range tsshim.TopLevelFunctions(sf) {
		if topFn.Node == nil || topFn.BodyStart <= 0 || topFn.BodyEnd > len(src) {
			continue
		}
		// Collect enclosing function parameter & local variable names via AST.
		enclosingVars := map[string]string{}
		tsshim.ForEachNode(topFn.Node, func(n *tsshim.Node) bool {
			if n == nil {
				return true
			}
			switch n.Kind {
			case tsshim.KindParameter:
				pd := n.AsParameterDeclaration()
				if pd != nil && pd.Name() != nil {
					if pd.Name().Kind == tsshim.KindIdentifier {
						enclosingVars[pd.Name().Text()] = "param"
					} else {
						tsshim.ForEachNode(pd.Name(), func(cn *tsshim.Node) bool {
							if cn != nil && cn.Kind == tsshim.KindBindingElement {
								be := cn.AsBindingElement()
								if be != nil && be.Name() != nil && be.Name().Kind == tsshim.KindIdentifier {
									enclosingVars[be.Name().Text()] = "param"
								}
							}
							return true
						})
					}
				}
			case tsshim.KindVariableDeclaration:
				vd := n.AsVariableDeclaration()
				if vd != nil && vd.Name() != nil {
					if vd.Name().Kind == tsshim.KindIdentifier {
						enclosingVars[vd.Name().Text()] = "local"
					} else {
						tsshim.ForEachNode(vd.Name(), func(cn *tsshim.Node) bool {
							if cn != nil && cn.Kind == tsshim.KindBindingElement {
								be := cn.AsBindingElement()
								if be != nil && be.Name() != nil && be.Name().Kind == tsshim.KindIdentifier {
									enclosingVars[be.Name().Text()] = "local"
								}
							}
							return true
						})
					}
				}
			}
			return true
		})

		// Find nested `async function foo(...) { "use server"; ... }` OR anonymous
		// `async (...) => { "use server"; ... }` inside topFn.
		tsshim.ForEachNode(topFn.Node, func(n *tsshim.Node) bool {
			if n == nil || n == topFn.Node {
				return true
			}
			var body *tsshim.Node
			var params *tsshim.NodeList
			fnName := ""
			isDecl := false
			switch n.Kind {
			case tsshim.KindFunctionDeclaration:
				fd := n.AsFunctionDeclaration()
				if fd == nil || fd.Body == nil || fd.Name() == nil {
					return false
				}
				body = fd.Body
				params = fd.Parameters
				fnName = fd.Name().Text()
				isDecl = true
			case tsshim.KindArrowFunction:
				af := n.AsArrowFunction()
				if af == nil || af.Body == nil || af.Body.Kind != tsshim.KindBlock {
					return true
				}
				body = af.Body
				params = af.Parameters
				fnName = "arrow"
			case tsshim.KindFunctionExpression:
				fe := n.AsFunctionExpression()
				if fe == nil || fe.Body == nil {
					return true
				}
				body = fe.Body
				params = fe.Parameters
				if fe.Name() != nil {
					fnName = fe.Name().Text()
				} else {
					fnName = "fn"
				}
			default:
				return true
			}
			blk := body.AsBlock()
			if blk == nil || blk.Statements == nil || len(blk.Statements.Nodes) == 0 {
				return !isDecl
			}
			firstStmt := blk.Statements.Nodes[0]
			if firstStmt.Kind != tsshim.KindExpressionStatement {
				return !isDecl
			}
			expr := firstStmt.AsExpressionStatement().Expression
			if expr == nil || expr.Kind != tsshim.KindStringLiteral || expr.Text() != "use server" {
				return !isDecl
			}

			if isDecl {
				delete(enclosingVars, fnName)
			}

			// Exclude the inline function's own parameter names from bound closure vars.
			ownParams := map[string]bool{}
			var origParamTexts []string
			if params != nil {
				for _, p := range params.Nodes {
					ps := p.Pos()
					pe := p.End()
					if ps >= 0 && pe <= len(src) && ps < pe {
						origParamTexts = append(origParamTexts, strings.TrimSpace(src[ps:pe]))
					}
					tsshim.ForEachNode(p, func(pn *tsshim.Node) bool {
						if pn != nil && pn.Kind == tsshim.KindIdentifier {
							ownParams[pn.Text()] = true
						}
						return true
					})
				}
			}

			dirEnd := firstStmt.End()
			bodyEnd := body.End() - 1
			if dirEnd < 0 || bodyEnd < dirEnd || bodyEnd > len(src) {
				return false
			}
			innerBody := strings.TrimSpace(src[dirEnd:bodyEnd])

			// Filter enclosingVars to exclude ownParams.
			candidateScope := make(map[string]string, len(enclosingVars))
			for k, v := range enclosingVars {
				if !ownParams[k] {
					candidateScope[k] = v
				}
			}
			boundVars := tsshim.CollectExprDeps("(() => {\n"+innerBody+"\n})", candidateScope, nil)
			sort.Strings(boundVars)

			seq++
			hoistedName := fmt.Sprintf("__nn_inline_%d_%s", seq, fnName)
			id := fmt.Sprintf("%s_%s", idPrefix, hoistedName)

			var hoistedParams []string
			for _, bv := range boundVars {
				hoistedParams = append(hoistedParams, bv+": any")
			}
			hoistedParams = append(hoistedParams, origParamTexts...)

			hoisted = append(hoisted, fmt.Sprintf(
				"export async function %s(%s) {\n  %s\n}\n",
				hoistedName, strings.Join(hoistedParams, ", "), innerBody,
			))

			nStart := n.Pos()
			for nStart < len(src) && (src[nStart] == ' ' || src[nStart] == '\t' || src[nStart] == '\r' || src[nStart] == '\n') {
				nStart++
			}
			nEnd := n.End()
			var repl string
			if isDecl {
				repl = fmt.Sprintf("const %s = __nnServerAction(%q, [%s], %s);", fnName, id, strings.Join(boundVars, ", "), hoistedName)
			} else {
				repl = fmt.Sprintf("__nnServerAction(%q, [%s], %s)", id, strings.Join(boundVars, ", "), hoistedName)
			}
			edits = append(edits, tsshim.TextEdit{
				Start: nStart,
				End:   nEnd,
				Text:  repl,
			})
			actions = append(actions, ServerAction{
				ID:         id,
				Name:       hoistedName,
				SourceFile: filename,
				BoundVars:  boundVars,
			})
			return false
		})
	}

	if len(actions) == 0 {
		return nil, src, false
	}
	out := tsshim.ApplyEdits(src, edits)
	out = "import { __nnServerAction } from \"react\";\n" + out + "\n" + strings.Join(hoisted, "\n")
	return actions, out, true
}
