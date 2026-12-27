package compiler

import (
	"fmt"
	"sort"
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// InlineCustomHooks hygienically macro-expands eligible same-file custom hooks (`use[A-Z]*`)
// into calling component bodies (and composing custom hooks, up to 4 fixpoint passes) before
// Bitmask AOT compilation.
func InlineCustomHooks(filename, src string) (string, bool) {
	return InlineCustomHooksWithExternal(filename, src, nil)
}

// InlineCustomHooksWithExternal extends InlineCustomHooks with cross-file exported custom
// hook definitions resolved from local project imports.
func InlineCustomHooksWithExternal(filename, src string, externalDefs map[string]*tsshim.CustomHookDef) (string, bool) {
	cur := src
	anyChanged := false
	seq := 0

	for pass := 0; pass < 4; pass++ {
		sf := tsshim.ParseFile(filename, cur)
		if sf == nil {
			break
		}
		defs := tsshim.ExtractCustomHookDefs(sf, cur)
		if len(externalDefs) > 0 {
			if defs == nil {
				defs = map[string]*tsshim.CustomHookDef{}
			}
			for k, v := range externalDefs {
				if _, shadowed := defs[k]; !shadowed {
					defs[k] = v
				}
			}
		}
		if len(defs) == 0 {
			break
		}

		defNames := make(map[string]bool, len(defs))
		for k := range defs {
			defNames[k] = true
		}

		var edits []tsshim.TextEdit
		for _, fn := range tsshim.TopLevelFunctions(sf) {
			if fn.BodyStart <= 0 || fn.BodyEnd > len(cur) {
				continue
			}
			// Only inline into React components or other custom hooks.
			isHook := len(fn.Name) > 3 && strings.HasPrefix(fn.Name, "use") && fn.Name[3] >= 'A' && fn.Name[3] <= 'Z'
			if !isComponentTag(fn.Name) && !isHook {
				continue
			}
			bodyOff := fn.BodyStart + 1
			body := cur[bodyOff:fn.BodyEnd]
			hooks := tsshim.FindTopLevelCustomHooks(body, defNames)
			if len(hooks) == 0 {
				continue
			}

			for _, h := range hooks {
				def, ok := defs[h.Hook]
				if !ok || def == nil {
					continue
				}
				// Guard against direct self-recursion.
				if h.Hook == fn.Name {
					continue
				}
				// Skip rest destructuring on object returns for safety (falls back to Compat).
				if h.ObjRest != "" {
					continue
				}
				expanded, ok := expandCustomHookCall(def, h, seq)
				if !ok {
					continue
				}
				seq++
				edits = append(edits, tsshim.TextEdit{
					Start: bodyOff + h.Start,
					End:   bodyOff + h.End,
					Text:  expanded,
				})
			}
		}

		if len(edits) == 0 {
			break
		}
		cur = tsshim.ApplyEdits(cur, edits)
		anyChanged = true
	}

	return cur, anyChanged
}

func expandCustomHookCall(def *tsshim.CustomHookDef, call tsshim.HookCall, seq int) (string, bool) {
	prefix := fmt.Sprintf("_h%d_", seq)
	renameMap := make(map[string]string, len(def.LocalDecls)+len(def.Params))
	var preamble []string

	// 1. Bind parameters: substitute immutable params directly with caller's live argument
	// expression so reactive state/props passed into the hook keep live Bitmask tracking!
	for i, p := range def.Params {
		argExpr := "undefined"
		if i < len(call.Args) && strings.TrimSpace(call.Args[i]) != "" {
			argExpr = strings.TrimSpace(call.Args[i])
		} else if p.DefaultExpr != "" {
			argExpr = p.DefaultExpr
		}
		if def.MutatedParams[p.Name] {
			rn := prefix + p.Name
			renameMap[p.Name] = rn
			preamble = append(preamble, fmt.Sprintf("let %s = (%s);", rn, argExpr))
		} else if i < len(call.Args) && strings.TrimSpace(call.Args[i]) != "" && p.DefaultExpr != "" && !isNonFunctionLiteral(argExpr) {
			// Preserve JS default-parameter semantics when caller passes a dynamic arg that might be undefined.
			renameMap[p.Name] = fmt.Sprintf("((%s) === undefined ? (%s) : (%s))", argExpr, p.DefaultExpr, argExpr)
		} else if isNonFunctionLiteral(argExpr) {
			renameMap[p.Name] = argExpr
		} else {
			renameMap[p.Name] = fmt.Sprintf("(%s)", argExpr)
		}
	}

	// 2. Default hygienic rename for all local declarations in the hook body.
	for name := range def.LocalDecls {
		renameMap[name] = prefix + name
	}

	// 3. Map return value directly onto the caller's bindings when possible (zero-alias!).
	var epilogue []string
	claimedLocals := map[string]bool{}

	hasObjBindings := len(call.ObjBindings) > 0
	hasBindings := len(call.Bindings) > 0

	if hasObjBindings {
		if def.ReturnObj == nil {
			// Support `const { a, b } = useSidebar()` when hook returns an identifier (`return context;`).
			if def.ReturnExpr == "" || !def.LocalDecls[def.ReturnExpr] {
				return "", false
			}
			for _, ob := range call.ObjBindings {
				epilogue = append(epilogue, fmt.Sprintf("__EXPR__%s__SEP__(%s).%s__DEF__%s", ob.Local, def.ReturnExpr, ob.Key, ob.Default))
			}
		} else {
			for _, ob := range call.ObjBindings {
				rawExpr, exists := def.ReturnObj[ob.Key]
				if !exists {
					if ob.Default != "" {
						epilogue = append(epilogue, fmt.Sprintf("const %s = (%s);", ob.Local, ob.Default))
						continue
					}
					epilogue = append(epilogue, fmt.Sprintf("const %s = undefined;", ob.Local))
					continue
				}
				// Direct zero-alias binding if the property maps to a local declaration & no default override.
				if ob.Default == "" && def.LocalDecls[rawExpr] && !claimedLocals[rawExpr] {
					renameMap[rawExpr] = ob.Local
					claimedLocals[rawExpr] = true
				} else {
					// Defer expression emission until after renameMap is finalized.
					epilogue = append(epilogue, fmt.Sprintf("__EXPR__%s__SEP__%s__DEF__%s", ob.Local, rawExpr, ob.Default))
				}
			}
		}
	} else if hasBindings && len(call.Bindings) > 1 {
		// Array/tuple destructuring: `const [a, b] = useHook(...)`
		if def.ReturnArr == nil {
			return "", false
		}
		for i, bName := range call.Bindings {
			if bName == "" {
				continue
			}
			if i >= len(def.ReturnArr) {
				epilogue = append(epilogue, fmt.Sprintf("const %s = undefined;", bName))
				continue
			}
			rawExpr := def.ReturnArr[i]
			if def.LocalDecls[rawExpr] && !claimedLocals[rawExpr] {
				renameMap[rawExpr] = bName
				claimedLocals[rawExpr] = true
			} else {
				epilogue = append(epilogue, fmt.Sprintf("__EXPR__%s__SEP__%s__DEF__", bName, rawExpr))
			}
		}
	} else if hasBindings && len(call.Bindings) == 1 && call.Bindings[0] != "" {
		bName := call.Bindings[0]
		if def.ReturnExpr == "" {
			epilogue = append(epilogue, fmt.Sprintf("const %s = undefined;", bName))
		} else if def.LocalDecls[def.ReturnExpr] && !claimedLocals[def.ReturnExpr] {
			renameMap[def.ReturnExpr] = bName
			claimedLocals[def.ReturnExpr] = true
		} else {
			epilogue = append(epilogue, fmt.Sprintf("__EXPR__%s__SEP__%s__DEF__", bName, def.ReturnExpr))
		}
	}

	// 4. Alpha-rename the hook body statements via the official tsgo AST and wrap
	// any top-level guard `throw` statements into synchronous IIFEs so IsPureAOTComponent accepts them.
	renamedBody := tsshim.WrapTopLevelThrows(tsshim.AlphaRenameBlock(def.BodyBeforeReturn, renameMap))

	// 5. Finalize any computed return-value bindings using `useMemo` so they stay reactive in Bitmask AOT.
	var finalEpilogue []string
	if len(epilogue) > 0 {
		// Collect all renamed local decls in deterministic order to form a sound dep list for computed return exprs.
		var allLocalSyms = make(map[string]string, len(def.LocalDecls))
		for orig := range def.LocalDecls {
			allLocalSyms[renameMap[orig]] = "local"
		}
		for _, line := range epilogue {
			if !strings.HasPrefix(line, "__EXPR__") {
				finalEpilogue = append(finalEpilogue, line)
				continue
			}
			rest := strings.TrimPrefix(line, "__EXPR__")
			sepIdx := strings.Index(rest, "__SEP__")
			defIdx := strings.Index(rest, "__DEF__")
			localName := rest[:sepIdx]
			rawExpr := rest[sepIdx+7 : defIdx]
			defVal := rest[defIdx+7:]
			renExpr := strings.TrimSpace(tsshim.AlphaRenameBlock(rawExpr, renameMap))
			if defVal != "" {
				renExpr = fmt.Sprintf("((%s) === undefined ? (%s) : (%s))", renExpr, defVal, renExpr)
			}
			// Emit plain derived consts when the expression only accesses a local hook binding;
			// Tier 1 FindDerivedConsts lowers them reactively, and Compat needs no extra `useMemo` import.
			if def.ReturnObj == nil {
				finalEpilogue = append(finalEpilogue, fmt.Sprintf("const %s = (%s);", localName, renExpr))
				continue
			}
			deps := tsshim.CollectExprDeps(renExpr, allLocalSyms, nil)
			sort.Strings(deps)
			if len(deps) > 0 {
				finalEpilogue = append(finalEpilogue, fmt.Sprintf("const %s = useMemo(() => (%s), [%s]);", localName, renExpr, strings.Join(deps, ", ")))
			} else {
				finalEpilogue = append(finalEpilogue, fmt.Sprintf("const %s = (%s);", localName, renExpr))
			}
		}
	}

	var parts []string
	if len(preamble) > 0 {
		parts = append(parts, strings.Join(preamble, "\n"))
	}
	if strings.TrimSpace(renamedBody) != "" {
		parts = append(parts, renamedBody)
	}
	if len(finalEpilogue) > 0 {
		parts = append(parts, strings.Join(finalEpilogue, "\n"))
	}
	return strings.Join(parts, "\n"), true
}
