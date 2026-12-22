package compiler

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// Result holds the compiled JS module and metadata for one source file.
type Result struct {
	Code        string
	IsClient    bool
	IsServer    bool
	Title       string
	Description string
	Templates   int
	Signals     int
	Diagnostics []Diagnostic
}

// CompileFile transforms a Next.js TS/TSX/JS/JSX file into framework-less primitive TypeScript.
// User TypeScript annotations (parameter types, interfaces, generics) are preserved intact
// through lowering so strict `tsgo` checking validates the exact emitted `.ts` with zero false positives.
// Zero regexes, zero manual lexers/scanners, zero line-based heuristics.
func CompileFile(filename string, src string) Result {
	res := Result{}
	ext := strings.ToLower(filepath.Ext(filename))
	isJSXFile := ext == ".tsx" || ext == ".jsx"

	// Parse official TypeScript/tsc AST directly (preserving all user TS annotations).
	code := src
	sf := tsshim.ParseFile(filename, code)
	switch tsshim.Directive(sf) {
	case "use client":
		res.IsClient = true
	case "use server":
		res.IsServer = true
	}
	res.Title, res.Description = tsshim.Metadata(sf)

	// Track and strip directives/React imports; rewrite next/* imports via AST spans.
	helpers := map[string]bool{}
	var keptImports []string
	var reactImportsInfo []tsshim.ImportInfo
	var impEdits []tsshim.TextEdit

	if ds, de, ok := tsshim.DirectiveSpan(sf); ok {
		impEdits = append(impEdits, tsshim.TextEdit{Start: ds, End: de, Text: ""})
	}

	var valueUsed map[string]bool
	for _, imp := range tsshim.ExtractImports(sf) {
		if imp.IsSideOnly {
			continue
		}
		spec := imp.Specifier
		switch spec {
		case "react":
			reactImportsInfo = append(reactImportsInfo, imp)
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		case "react-dom", "react-dom/client":
			keptImports = append(keptImports, fmt.Sprintf(`import %s from "@native-next/react-compat";`, imp.ClauseText))
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		case "next":
			if !imp.IsTypeOnly {
				impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: formatTypeOnlyImport(imp)})
			}
		case "next/link":
			keptImports = append(keptImports, fmt.Sprintf(`import %s from "@native-next/next";`, rewriteDefaultOrNamed(imp, "Link")))
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		case "next/image":
			keptImports = append(keptImports, fmt.Sprintf(`import %s from "@native-next/next";`, rewriteDefaultOrNamed(imp, "Image")))
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		case "next/script":
			keptImports = append(keptImports, fmt.Sprintf(`import %s from "@native-next/next";`, rewriteDefaultOrNamed(imp, "Script")))
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		case "next/dynamic":
			keptImports = append(keptImports, fmt.Sprintf(`import %s from "@native-next/next";`, rewriteDefaultOrNamed(imp, "dynamic")))
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		case "next/font/local":
			keptImports = append(keptImports, fmt.Sprintf(`import %s from "@native-next/next";`, rewriteDefaultOrNamed(imp, "localFont")))
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		case "next/font/google":
			if len(imp.Named) > 0 {
				keptImports = append(keptImports, `import { googleFont as __nnGoogleFont } from "@native-next/next";`)
				for _, nb := range imp.Named {
					local := nb.Local
					if local == "" {
						local = nb.Imported
					}
					family := strings.ReplaceAll(nb.Imported, "_", " ")
					keptImports = append(keptImports, fmt.Sprintf(`const %s = (opts?: any) => __nnGoogleFont({ family: %q, ...(opts || {}) });`, local, family))
				}
			} else {
				keptImports = append(keptImports, fmt.Sprintf(`import %s from "@native-next/next";`, rewriteDefaultOrNamed(imp, "googleFont")))
			}
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		case "next/server", "next/cache", "next/headers":
			keptImports = append(keptImports, fmt.Sprintf(`import %s from "@native-next/server";`, imp.ClauseText))
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		case "next/navigation", "next/router":
			keptImports = append(keptImports, fmt.Sprintf(`import %s from "@native-next/next";`, imp.ClauseText))
			impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
		default:
			if strings.HasPrefix(spec, "next/") {
				if valueUsed == nil {
					valueUsed = collectValueReferencedIdents(sf)
				}
				if isTypeOnlyImport(imp, valueUsed) {
					if !imp.IsTypeOnly {
						impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: formatTypeOnlyImport(imp)})
					}
					continue
				}
				res.Diagnostics = append(res.Diagnostics, diagWarn("NN-W010", filename, 0, "import %q has no built-in shim yet; passing through", spec))
			}
		}
	}
	if len(impEdits) > 0 {
		code = tsshim.ApplyEdits(code, impEdits)
		sf = tsshim.ParseFile(filename, code)
	}

	// Check for unsupported React APIs via AST call expressions.
	tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
		if n.Kind == tsshim.KindCallExpression {
			callee := tsshim.UnwrapParens(n.AsCallExpression().Expression)
			if callee != nil && callee.Kind == tsshim.KindIdentifier && callee.Text() == "flushSync" {
				res.Diagnostics = append(res.Diagnostics, diagError("NN-E001", filename, 0, "unsupported React API %q in v0.1 compiler", "flushSync"))
			}
		}
		return true
	})

	var hoistedTemplates []string
	var out strings.Builder
	cursor := 0
	nodeCounter := 0
	tmplCounter := 0
	staticArrays := extractStaticArrays(code, map[string]string{})

	for _, fn := range tsshim.TopLevelFunctions(sf) {
		if !isComponentTag(fn.Name) {
			continue
		}
		if fn.Start < cursor || fn.BodyEnd >= len(code) {
			continue
		}
		body := code[fn.BodyStart+1 : fn.BodyEnd]
		if !tsshim.IsPureAOTComponent(body) {
			// Non-pure components (custom hooks, useContext, use(promise), useLayoutEffect,
			// useSearchParams, or early conditional returns) run under react_compat's live
			// `_currentInst` with in-place DOM morphing via `_nnH` (createElement).
			continue
		}
		if fn.IsConstArrow {
			// Only lower PascalCase const-arrow functions that actually return JSX or call hooks,
			// so non-component PascalCase helpers (e.g. `const ParseDate = (a, b) => { ... }`) are preserved untouched.
			_, _, _, retExpr, hasRet := tsshim.FindBodyReturn(body)
			hasJSX := false
			if hasRet {
				_, _, hasJSX = parseJSX(retExpr)
			}
			if !hasJSX && len(tsshim.FindTopLevelHooks(body)) == 0 {
				continue
			}
		}
		out.WriteString(code[cursor:fn.Start])

		propName, propsMap, propKeys, restProp := parseComponentProps(fn.ParamsText)

		var prefixParts []string
		if fn.IsExported {
			prefixParts = append(prefixParts, "export")
		}
		if fn.IsDefault && !fn.IsConstArrow {
			prefixParts = append(prefixParts, "default")
		}
		if fn.IsAsync && !fn.IsConstArrow {
			prefixParts = append(prefixParts, "async")
		}
		prefix := ""
		if len(prefixParts) > 0 {
			prefix = strings.Join(prefixParts, " ") + " "
		}

		compStatic := make(map[string][]staticItem, len(staticArrays))
		for k, v := range staticArrays {
			compStatic[k] = v
		}
		usesFrame := false
		propDecls := []string{}
		lctx := &lowerContext{
			helpers:      helpers,
			signals:      map[string]string{},
			memos:        map[string]bool{},
			staticArrays: compStatic,
			propName:     propName,
			propsMap:     propsMap,
			propKeys:     propKeys,
			localVars:    collectLocalVarDecls(body),
			nodeID:       &nodeCounter,
			tmplID:       &tmplCounter,
			file:         filename,
			diags:        &res.Diagnostics,
			usesFrame:    &usesFrame,
			propDecls:    &propDecls,
		}

		loweredBody := lowerComponentBody(body, lctx, restProp)
		hoistedTemplates = append(hoistedTemplates, lctx.templates...)
		res.Signals += len(lctx.signals)

		if fn.IsConstArrow {
			asyncPrefix := ""
			if fn.IsAsync {
				asyncPrefix = "async "
			}
			out.WriteString(fmt.Sprintf("%sconst %s = %s(%s: Record<string, any> = {}, $h?: Element | null) => {%s};\n(%s as any).__nnNative = true;", prefix, fn.Name, asyncPrefix, propName, loweredBody, fn.Name))
			if fn.StmtEnd > fn.BodyEnd && fn.StmtEnd <= len(code) {
				cursor = fn.StmtEnd
			} else {
				cursor = fn.BodyEnd + 1
			}
		} else {
			out.WriteString(fmt.Sprintf("%sfunction %s(%s: Record<string, any> = {}, $h?: Element | null) {%s}\n(%s as any).__nnNative = true;", prefix, fn.Name, propName, loweredBody, fn.Name))
			cursor = fn.BodyEnd + 1
		}
	}
	out.WriteString(code[cursor:])

	// Compat JSX pass: lower all remaining JSX syntax (inside non-pure compat components,
	// helper functions, arrow components, object properties, or ternary branches) into
	// standard React 19 `createElement` (`_nnH`) calls so compat components run under
	// a unified `_currentInst` and zero raw JSX survives into strict TypeScript output.
	finalBody := out.String()
	usedCompatJSX := false
	if isJSXFile {
		for pass := 0; pass < 8; pass++ {
			postSF := tsshim.Parse("stage_post.tsx", finalBody, tsshim.ScriptKindTSX)
			if postSF == nil {
				break
			}
			var edits []tsshim.TextEdit
			tsshim.ForEachNode(postSF.AsNode(), func(n *tsshim.Node) bool {
				switch n.Kind {
				case tsshim.KindJsxElement, tsshim.KindJsxSelfClosingElement, tsshim.KindJsxFragment:
					jNode := convertTSXNode(postSF, n)
					if jNode == nil {
						return false
					}
					start, end := tsshim.NodeSpan(postSF, n)
					if start < 0 || end > len(finalBody) || start >= end {
						return false
					}
					usedCompatJSX = true
					edits = append(edits, tsshim.TextEdit{Start: start, End: end, Text: emitCompatJSX(jNode)})
					return false
				}
				return true
			})
			if len(edits) == 0 {
				break
			}
			finalBody = tsshim.ApplyEdits(finalBody, edits)
		}
	}

	res.Templates = len(hoistedTemplates)

	// After all lowering passes, forward ONLY React imports that are still referenced
	// in finalBody (e.g. inside custom hooks like useAuth() or compat components).
	// Fully lowered Pure AOT components stay 100% zero-runtime with zero react-compat import.
	if usedCompatJSX {
		keptImports = append([]string{`import { createElement as _nnH, Fragment as _nnF } from "@native-next/react-compat";`}, keptImports...)
	}
	if len(reactImportsInfo) > 0 {
		stillUsed := collectReferencedIdents(finalBody)
		var reactImports []string
		for _, imp := range reactImportsInfo {
			if fwd := filterReactImport(imp, stillUsed); fwd != "" {
				if imp.IsTypeOnly {
					reactImports = append(reactImports, fmt.Sprintf(`import type %s from "@native-next/react-compat";`, fwd))
				} else {
					reactImports = append(reactImports, fmt.Sprintf(`import %s from "@native-next/react-compat";`, fwd))
				}
			}
		}
		if len(reactImports) > 0 {
			keptImports = append(reactImports, keptImports...)
		}
	}

	// Build final module header.
	var header strings.Builder
	if len(helpers) > 0 {
		names := make([]string, 0, len(helpers))
		for k := range helpers {
			names = append(names, k)
		}
		sort.Strings(names)
		header.WriteString(fmt.Sprintf("import { %s } from \"@native-next/runtime\";\n", strings.Join(names, ", ")))
	}
	for _, imp := range keptImports {
		header.WriteString(imp)
		header.WriteByte('\n')
	}
	if len(hoistedTemplates) > 0 {
		header.WriteByte('\n')
		for _, t := range hoistedTemplates {
			header.WriteString(t)
			header.WriteByte('\n')
		}
	}

	finalBody = strings.TrimSpace(finalBody)
	if header.Len() > 0 {
		res.Code = header.String() + "\n" + finalBody + "\n"
	} else {
		res.Code = finalBody + "\n"
	}

	// Post-transform TypeScript AST validation (strict ScriptKindTS, no JSX allowed).
	// Catches any malformed emitted code immediately at Stage 2 instead of leaking to bundling/runtime.
	tsName := strings.TrimSuffix(filename, filepath.Ext(filename)) + ".ts"
	for _, d := range tsshim.ParseTSDiagnostics(tsName, res.Code) {
		res.Diagnostics = append(res.Diagnostics, diagError("NN-E002", filename, d.Line, "transformed TypeScript syntax error: %s", d.Message))
	}
	return res
}

func lowerComponentBody(body string, lctx *lowerContext, restProp string) string {
	hooks := tsshim.FindTopLevelHooks(body)
	skipDecls := map[string]bool{"_c": true, "_cl": true, "_fx": true}
	if restProp != "" {
		skipDecls[restProp] = true
	}

	// Pass 1: register all state slots on the flat component frame `$` (numeric indices 0, 1, 2...).
	slotIdx := 0
	for _, h := range hooks {
		switch h.Hook {
		case "useState", "useReducer", "useOptimistic":
			if len(h.Bindings) >= 2 && h.Bindings[0] != "" {
				lctx.signals[h.Bindings[0]] = fmt.Sprintf("#%d", slotIdx)
				lctx.markFrame()
				slotIdx++
				skipDecls[h.Bindings[0]] = true
				if h.Bindings[1] != "" {
					skipDecls[h.Bindings[1]] = true
				}
			}
		case "useActionState":
			if len(h.Bindings) >= 2 && h.Bindings[0] != "" {
				lctx.signals[h.Bindings[0]] = fmt.Sprintf("#%d", slotIdx)
				lctx.markFrame()
				slotIdx++
				skipDecls[h.Bindings[0]] = true
				if h.Bindings[1] != "" {
					skipDecls[h.Bindings[1]] = true
				}
				if len(h.Bindings) >= 3 && h.Bindings[2] != "" {
					lctx.signals[h.Bindings[2]] = fmt.Sprintf("#%d", slotIdx)
					slotIdx++
					skipDecls[h.Bindings[2]] = true
				}
			}
		case "useEffect":
			lctx.markFrame()
		case "useMemo":
			if len(h.Bindings) >= 1 && h.Bindings[0] != "" && h.ArrowBody != "" {
				lctx.memos[h.Bindings[0]] = true
				skipDecls[h.Bindings[0]] = true
			}
		case "useCallback", "useRef", "useId", "useContext":
			if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
				skipDecls[h.Bindings[0]] = true
			}
		}
	}

	// Capture non-state static arrays declared inside the component body for unrolling.
	for k, v := range extractStaticArrays(body, lctx.signals) {
		lctx.staticArrays[k] = v
	}

	// Pass 2: build AST-span TextEdits for every top-level hook statement.
	var edits []tsshim.TextEdit
	for _, h := range hooks {
		repl, ok := lowerHookCall(h, lctx)
		if !ok {
			continue
		}
		edits = append(edits, tsshim.TextEdit{Start: h.Start, End: h.End, Text: repl})
	}
	body = tsshim.ApplyEdits(body, edits)

	// Pass 2.5: Auto-lower derived `const x = expr;` declarations that depend on any state
	// signal, memo, or prop into zero-overhead reactive getters `const x = () => (expr);` so
	// expressions like `const isComplete = code.length === 6;` or `const tokens = tokenize(code);`
	// stay reactive in setup-once AOT components (Principle of Templates).
	if len(lctx.signals) > 0 || len(lctx.memos) > 0 || len(lctx.propsMap) > 0 {
		depSignals := make(map[string]string, len(lctx.signals)+len(lctx.propsMap)+len(lctx.memos))
		for k, v := range lctx.signals {
			depSignals[k] = v
		}
		for k := range lctx.propsMap {
			if k != "children" {
				depSignals[k] = "prop"
			}
		}
		for k := range lctx.memos {
			depSignals[k] = "memo"
		}
		var derivedEdits []tsshim.TextEdit
		for _, dc := range tsshim.FindDerivedConsts(body) {
			if skipDecls[dc.Name] || lctx.signals[dc.Name] != "" || lctx.memos[dc.Name] {
				continue
			}
			if len(tsshim.CollectExprDeps(dc.Init, depSignals, lctx.memos)) == 0 {
				continue
			}
			rewritten := lctx.rewriteExpr(dc.Init)
			derivedEdits = append(derivedEdits, tsshim.TextEdit{
				Start: dc.Start,
				End:   dc.End,
				Text:  fmt.Sprintf("const %s = () => (%s);", dc.Name, rewritten),
			})
			lctx.memos[dc.Name] = true
			depSignals[dc.Name] = "memo"
			skipDecls[dc.Name] = true
		}
		if len(derivedEdits) > 0 {
			body = tsshim.ApplyEdits(body, derivedEdits)
		}
	}

	// Pass 3: lower top-level JSX return and rewrite body identifiers via real TSX AST.
	out := lowerReturnJSX(body, lctx, skipDecls)
	if restProp != "" {
		var omit []string
		for k := range lctx.propsMap {
			extKey := k
			if ek, ok := lctx.propKeys[k]; ok && ek != "" {
				extKey = ek
			}
			omit = append(omit, fmt.Sprintf("_k !== %q", extKey))
		}
		sort.Strings(omit)
		restDecl := fmt.Sprintf("const %s: Record<string, any> = {}; for (const _k in %s) ", restProp, lctx.propName)
		if len(omit) > 0 {
			restDecl += fmt.Sprintf("if (%s) ", strings.Join(omit, " && "))
		}
		restDecl += fmt.Sprintf("%s[_k] = %s[_k];\n", restProp, lctx.propName)
		out = restDecl + out
	}
	return out
}

func lowerHookCall(h tsshim.HookCall, lctx *lowerContext) (string, bool) {
	switch h.Hook {
	case "useState":
		if len(h.Bindings) < 2 || h.Bindings[0] == "" || h.Bindings[1] == "" {
			return "", false
		}
		init := "undefined"
		if len(h.Args) >= 1 && strings.TrimSpace(h.Args[0]) != "" {
			init = lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))
			if h.FirstArgIsFunc {
				init = fmt.Sprintf("(%s)()", init)
			}
		}
		sig, setter := h.Bindings[0], h.Bindings[1]
		idx := strings.TrimPrefix(lctx.signals[sig], "#")
		lctx.use("$f")
		lctx.use("$g")
		lctx.use("$s")
		lctx.use("$d")
		return fmt.Sprintf(
			"$.v[%s] = %s; const %s: { (_n: (_p: any) => any): void; (_n: any): void } = (_n: any): void => $s($, %s, _n);",
			idx, init, setter, idx,
		), true

	case "useReducer":
		if len(h.Bindings) < 2 || len(h.Args) < 2 || h.Bindings[0] == "" || h.Bindings[1] == "" {
			return "", false
		}
		sig, dispatch := h.Bindings[0], h.Bindings[1]
		idx := strings.TrimPrefix(lctx.signals[sig], "#")
		reducer, init := lctx.rewriteExpr(strings.TrimSpace(h.Args[0])), lctx.rewriteExpr(strings.TrimSpace(h.Args[1]))
		lctx.use("$f")
		lctx.use("$g")
		lctx.use("$s")
		lctx.use("$d")
		return fmt.Sprintf(
			"$.v[%s] = %s; const %s = (_a: any): void => $s($, %s, (%s)($g($, %s), _a));",
			idx, init, dispatch, idx, reducer, idx,
		), true

	case "useId":
		if len(h.Bindings) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		lctx.idCounter++
		return fmt.Sprintf("const %s = \":nn%d:\";", h.Bindings[0], lctx.idCounter), true

	case "useContext":
		if len(h.Bindings) < 1 || len(h.Args) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		return fmt.Sprintf("const %s = (%s)._value;", h.Bindings[0], strings.TrimSpace(h.Args[0])), true

	case "useOptimistic":
		if len(h.Bindings) < 2 || len(h.Args) < 1 || h.Bindings[0] == "" || h.Bindings[1] == "" {
			return "", false
		}
		sig, setter := h.Bindings[0], h.Bindings[1]
		idx := strings.TrimPrefix(lctx.signals[sig], "#")
		base := lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))
		lctx.use("$f")
		lctx.use("$g")
		lctx.use("$s")
		lctx.use("$d")
		return fmt.Sprintf(
			"$.v[%s] = %s; const %s = (_n: any): void => $s($, %s, _n);",
			idx, base, setter, idx,
		), true

	case "useActionState":
		if len(h.Bindings) < 2 || len(h.Args) < 2 || h.Bindings[0] == "" || h.Bindings[1] == "" {
			return "", false
		}
		sig, formAction := h.Bindings[0], h.Bindings[1]
		idx := strings.TrimPrefix(lctx.signals[sig], "#")
		pendingVar := ""
		if len(h.Bindings) >= 3 {
			pendingVar = h.Bindings[2]
		}
		actionFn, init := strings.TrimSpace(h.Args[0]), strings.TrimSpace(h.Args[1])
		lctx.use("$f")
		lctx.use("$g")
		lctx.use("$s")
		lctx.use("$d")
		pendInit, pendStart, pendEnd := "", "", "catch (_e) { throw _e; }"
		if pendingVar != "" {
			pIdx := strings.TrimPrefix(lctx.signals[pendingVar], "#")
			pendInit = fmt.Sprintf("$.v[%s] = false; ", pIdx)
			pendStart = fmt.Sprintf("$s($, %s, true); ", pIdx)
			pendEnd = fmt.Sprintf("finally { $s($, %s, false); }", pIdx)
		}
		return fmt.Sprintf(
			"$.v[%s] = %s; %sconst %s = async (_arg: any): Promise<void> => { %stry { $s($, %s, await (%s)($g($, %s), _arg)); } %s };",
			idx, init, pendInit, formAction, pendStart, idx, actionFn, idx, pendEnd,
		), true

	case "useRef":
		if len(h.Bindings) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		init := "undefined"
		if len(h.Args) >= 1 && strings.TrimSpace(h.Args[0]) != "" {
			init = lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))
		}
		return fmt.Sprintf("const %s: { current: any } = { current: %s };", h.Bindings[0], init), true

	case "useMemo":
		if len(h.Bindings) < 1 || h.Bindings[0] == "" || h.ArrowBody == "" {
			return "", false
		}
		if h.IsBlock {
			eff := tsshim.RewriteBodyIdentifiers(h.ArrowBody, lctx.signals, lctx.memos, lctx.propsMap, lctx.propName, nil, lctx.propKeys)
			return fmt.Sprintf("const %s = () => {\n%s\n};", h.Bindings[0], eff), true
		}
		expr := lctx.rewriteExpr(strings.TrimSpace(h.ArrowBody))
		return fmt.Sprintf("const %s = () => (%s);", h.Bindings[0], expr), true

	case "useCallback":
		if len(h.Bindings) < 1 || len(h.Args) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		return fmt.Sprintf("const %s = %s;", h.Bindings[0], lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))), true

	case "useEffect":
		if len(h.Args) < 1 || !h.IsBlock {
			return "", false
		}
		effBody := tsshim.RewriteBodyIdentifiers(h.ArrowBody, lctx.signals, lctx.memos, lctx.propsMap, lctx.propName, nil, lctx.propKeys)
		deps := lctx.collectDeps(h.ArrowBody)
		subDeps := deps
		if h.HasDeps {
			declared := make(map[string]bool, len(h.DepNames))
			subDeps = nil
			for _, name := range h.DepNames {
				declared[name] = true
				if _, isSig := lctx.signals[name]; isSig {
					subDeps = append(subDeps, name)
				}
			}
			if lctx.diags != nil {
				for _, d := range deps {
					if !declared[d] {
						*lctx.diags = append(*lctx.diags, diagWarn("NN-W001", lctx.file, 0, "useEffect references signal %q not listed in dependency array", d))
					}
				}
			}
		}
		lctx.use("$f")
		lctx.use("$d")
		var effStmt string
		if len(subDeps) == 0 {
			effStmt = fmt.Sprintf("{ const _cl = (() => {\n%s\n})(); if (typeof _cl === \"function\") $.c.push(_cl); }", effBody)
		} else {
			lctx.use("$e")
			var slotList []string
			for _, d := range subDeps {
				if sv := lctx.signals[d]; strings.HasPrefix(sv, "#") {
					slotList = append(slotList, sv[1:])
				}
			}
			effStmt = fmt.Sprintf("$e($, [%s], () => {\n%s\n});", strings.Join(slotList, ", "), effBody)
		}
		lctx.effects = append(lctx.effects, effStmt)
		return "", true
	}
	return "", false
}

func lowerReturnJSX(body string, lctx *lowerContext, skipDecls map[string]bool) string {
	frameDecl := ""
	kwStart, _, _, exprText, ok := tsshim.FindBodyReturn(body)
	if !ok {
		if lctx.usesFrame != nil && *lctx.usesFrame {
			lctx.use("$f")
			frameDecl = "const $: any = $f();\n"
		}
		return frameDecl + tsshim.RewriteBodyIdentifiers(body, lctx.signals, lctx.memos, lctx.propsMap, lctx.propName, skipDecls, lctx.propKeys)
	}
	node, _, ok := parseJSX(exprText)
	if !ok {
		if lctx.usesFrame != nil && *lctx.usesFrame {
			lctx.use("$f")
			frameDecl = "const $: any = $f();\n"
		}
		return frameDecl + tsshim.RewriteBodyIdentifiers(body, lctx.signals, lctx.memos, lctx.propsMap, lctx.propName, skipDecls, lctx.propKeys)
	}

	rootVar := lctx.emitRoot(node)
	if lctx.usesFrame != nil && *lctx.usesFrame {
		lctx.use("$f")
		frameDecl = "const $: any = $f();\n"
	}
	var setupParts []string
	if lctx.propDecls != nil && len(*lctx.propDecls) > 0 {
		setupParts = append(setupParts, *lctx.propDecls...)
	}
	setupParts = append(setupParts, lctx.bindings...)
	if len(lctx.effects) > 0 {
		setupParts = append(setupParts, fmt.Sprintf("queueMicrotask(() => { if (!$._disposed) { %s } });", strings.Join(lctx.effects, "\n  ")))
	}
	setup := strings.Join(setupParts, "\n  ")

	// Rewrite signal/memo/prop identifier reads across the ENTIRE prefix using the official
	// TypeScript/tsc AST — zero line splitting, zero heuristics, 100% scope-aware.
	prefix := tsshim.RewriteBodyIdentifiers(body[:kwStart], lctx.signals, lctx.memos, lctx.propsMap, lctx.propName, skipDecls, lctx.propKeys)

	return fmt.Sprintf("%s%s\n  %s\n  return %s;\n", frameDecl, prefix, setup, rootVar)
}

// parseComponentProps delegates destructured parameter parsing to the official TypeScript/tsc AST.
func parseComponentProps(raw string) (string, map[string]string, map[string]string, string) {
	return tsshim.ParseObjectBindingParams(raw)
}

func rewriteDefaultOrNamed(imp tsshim.ImportInfo, target string) string {
	if len(imp.Named) > 0 || imp.NamespaceName != "" {
		return imp.ClauseText
	}
	if imp.DefaultName == "" || imp.DefaultName == target {
		return fmt.Sprintf("{ %s }", target)
	}
	return fmt.Sprintf("{ %s as %s }", target, imp.DefaultName)
}

// collectLocalVarDecls returns all VariableDeclaration identifier names in code via official AST
// so JSX tags referencing local string variables (e.g. `const Tag = "h2"; <Tag />`) emit `dynTag(Tag, ...)`.
func collectLocalVarDecls(code string) map[string]bool {
	out := map[string]bool{}
	sf := tsshim.Parse("locals.tsx", "function _(){"+code+"}", tsshim.ScriptKindTSX)
	if sf == nil {
		return out
	}
	tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
		if n.Kind == tsshim.KindVariableDeclaration {
			vd := n.AsVariableDeclaration()
			if vd.Name() != nil && vd.Name().Kind == tsshim.KindIdentifier {
				out[vd.Name().Text()] = true
			}
		}
		return true
	})
	return out
}

// collectReferencedIdents returns all identifier names present in code via official AST.
func collectReferencedIdents(code string) map[string]bool {
	used := map[string]bool{}
	sf := tsshim.Parse("refs.tsx", code, tsshim.ScriptKindTSX)
	if sf == nil {
		return used
	}
	tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
		if n.Kind == tsshim.KindIdentifier {
			used[n.Text()] = true
		}
		return true
	})
	return used
}

// filterReactImport builds a clean import clause from structured AST ImportInfo,
// keeping only specifiers still referenced in the lowered module body.
func filterReactImport(imp tsshim.ImportInfo, stillUsed map[string]bool) string {
	var parts []string
	if imp.DefaultName != "" && stillUsed[imp.DefaultName] {
		parts = append(parts, imp.DefaultName)
	}
	if imp.NamespaceName != "" && stillUsed[imp.NamespaceName] {
		parts = append(parts, "* as "+imp.NamespaceName)
	}
	if len(imp.Named) > 0 {
		var kept []string
		for _, spec := range imp.Named {
			if !stillUsed[spec.Local] {
				continue
			}
			prefix := ""
			if spec.IsTypeOnly && !imp.IsTypeOnly {
				prefix = "type "
			}
			if spec.Imported == spec.Local {
				kept = append(kept, prefix+spec.Local)
			} else {
				kept = append(kept, prefix+spec.Imported+" as "+spec.Local)
			}
		}
		if len(kept) > 0 {
			parts = append(parts, "{ "+strings.Join(kept, ", ")+" }")
		}
	}
	return strings.Join(parts, ", ")
}

// collectValueReferencedIdents returns identifiers referenced in non-type (runtime value)
// positions using the official TypeScript AST. Type annotations, generic type arguments/parameters,
// type/interface declarations, `implements` clauses, JSDoc, type-only exports, and non-computed
// member/property names are excluded so type-only imports are accurately identified without regexes.
func collectValueReferencedIdents(sf *tsshim.SourceFile) map[string]bool {
	used := map[string]bool{}
	if sf == nil {
		return used
	}
	var walk func(n *tsshim.Node)
	walk = func(n *tsshim.Node) {
		if n == nil {
			return
		}
		ks := n.KindString()
		switch ks {
		case "KindImportDeclaration",
			"KindImportEqualsDeclaration",
			"KindInterfaceDeclaration",
			"KindTypeAliasDeclaration",
			"KindTypeParameter",
			"KindPropertySignature",
			"KindMethodSignature",
			"KindCallSignature",
			"KindConstructSignature",
			"KindIndexSignature",
			"KindTypeReference",
			"KindTypeQuery",
			"KindTypePredicate",
			"KindTypeLiteral",
			"KindFunctionType",
			"KindConstructorType",
			"KindArrayType",
			"KindTupleType",
			"KindOptionalType",
			"KindRestType",
			"KindUnionType",
			"KindIntersectionType",
			"KindConditionalType",
			"KindInferType",
			"KindParenthesizedType",
			"KindTypeOperator",
			"KindIndexedAccessType",
			"KindMappedType",
			"KindLiteralType",
			"KindNamedTupleMember",
			"KindTemplateLiteralType",
			"KindTemplateLiteralTypeSpan",
			"KindImportType",
			"KindThisType":
			return
		}
		if strings.HasPrefix(ks, "KindJSDoc") {
			return
		}
		if ks == "KindExportDeclaration" && n.IsTypeOnly() {
			return
		}
		if ks == "KindExportSpecifier" {
			if !n.IsTypeOnly() {
				if nm := n.PropertyNameOrName(); nm != nil && nm.KindString() == "KindIdentifier" {
					used[nm.Text()] = true
				}
			}
			return
		}
		if ks == "KindHeritageClause" && n.AsHeritageClause().Token.String() == "KindImplementsKeyword" {
			return
		}
		if ks == "KindIdentifier" {
			used[n.Text()] = true
			return
		}

		var skipType, skipTypeArgs, skipTypeParams bool
		var skipChild *tsshim.Node
		switch ks {
		case "KindVariableDeclaration":
			skipType = true
			if nm := n.AsVariableDeclaration().Name(); nm != nil && nm.KindString() == "KindIdentifier" {
				skipChild = nm
			}
		case "KindParameter":
			skipType = true
			if nm := n.AsParameterDeclaration().Name(); nm != nil && nm.KindString() == "KindIdentifier" {
				skipChild = nm
			}
		case "KindPropertyDeclaration":
			skipType = true
			if nm := n.AsPropertyDeclaration().Name(); nm != nil && nm.KindString() != "KindComputedPropertyName" {
				skipChild = nm
			}
		case "KindMethodDeclaration":
			skipType = true
			skipTypeParams = true
			if nm := n.AsMethodDeclaration().Name(); nm != nil && nm.KindString() != "KindComputedPropertyName" {
				skipChild = nm
			}
		case "KindGetAccessor":
			skipType = true
			skipTypeParams = true
			if nm := n.AsGetAccessorDeclaration().Name(); nm != nil && nm.KindString() != "KindComputedPropertyName" {
				skipChild = nm
			}
		case "KindSetAccessor":
			skipType = true
			skipTypeParams = true
			if nm := n.AsSetAccessorDeclaration().Name(); nm != nil && nm.KindString() != "KindComputedPropertyName" {
				skipChild = nm
			}
		case "KindFunctionDeclaration":
			skipType = true
			skipTypeParams = true
			skipChild = n.AsFunctionDeclaration().Name()
		case "KindFunctionExpression":
			skipType = true
			skipTypeParams = true
			skipChild = n.AsFunctionExpression().Name()
		case "KindArrowFunction", "KindConstructor":
			skipType = true
			skipTypeParams = true
		case "KindClassDeclaration":
			skipTypeParams = true
			skipChild = n.AsClassDeclaration().Name()
		case "KindClassExpression":
			skipTypeParams = true
			skipChild = n.AsClassExpression().Name()
		case "KindAsExpression", "KindSatisfiesExpression", "KindTypeAssertionExpression":
			skipType = true
		case "KindCallExpression", "KindNewExpression", "KindTaggedTemplateExpression",
			"KindExpressionWithTypeArguments", "KindJsxOpeningElement", "KindJsxSelfClosingElement":
			skipTypeArgs = true
		case "KindPropertyAccessExpression":
			skipChild = n.AsPropertyAccessExpression().Name()
		case "KindPropertyAssignment":
			if nm := n.AsPropertyAssignment().Name(); nm != nil && nm.KindString() != "KindComputedPropertyName" {
				skipChild = nm
			}
		}

		var skipTypeNode *tsshim.Node
		if skipType {
			skipTypeNode = n.Type()
		}
		var skipTypeArgsSet map[*tsshim.Node]bool
		if skipTypeArgs {
			if args := n.TypeArguments(); len(args) > 0 {
				skipTypeArgsSet = make(map[*tsshim.Node]bool, len(args))
				for _, a := range args {
					skipTypeArgsSet[a] = true
				}
			}
		}
		var skipTypeParamsSet map[*tsshim.Node]bool
		if skipTypeParams {
			if params := n.TypeParameters(); len(params) > 0 {
				skipTypeParamsSet = make(map[*tsshim.Node]bool, len(params))
				for _, p := range params {
					skipTypeParamsSet[p] = true
				}
			}
		}

		n.ForEachChild(func(child *tsshim.Node) bool {
			if child == skipChild || child == skipTypeNode {
				return false
			}
			if skipTypeArgsSet != nil && skipTypeArgsSet[child] {
				return false
			}
			if skipTypeParamsSet != nil && skipTypeParamsSet[child] {
				return false
			}
			walk(child)
			return false
		})
	}
	walk(sf.AsNode())
	return used
}

// isTypeOnlyImport reports whether none of imp's non-type-only bindings are referenced in
// runtime value positions in the module.
func isTypeOnlyImport(imp tsshim.ImportInfo, valueUsed map[string]bool) bool {
	if imp.IsTypeOnly {
		return true
	}
	if imp.DefaultName != "" && valueUsed[imp.DefaultName] {
		return false
	}
	if imp.NamespaceName != "" && valueUsed[imp.NamespaceName] {
		return false
	}
	for _, spec := range imp.Named {
		if !spec.IsTypeOnly && valueUsed[spec.Local] {
			return false
		}
	}
	return true
}

// formatTypeOnlyImport rewrites an ImportInfo into valid TypeScript `import type` statement(s),
// avoiding TS1363 (default + named) and TS2207 (nested `type` modifier).
func formatTypeOnlyImport(imp tsshim.ImportInfo) string {
	var lines []string
	if imp.DefaultName != "" {
		lines = append(lines, fmt.Sprintf("import type %s from %q;", imp.DefaultName, imp.Specifier))
	}
	if imp.NamespaceName != "" {
		lines = append(lines, fmt.Sprintf("import type * as %s from %q;", imp.NamespaceName, imp.Specifier))
	}
	if len(imp.Named) > 0 {
		parts := make([]string, 0, len(imp.Named))
		for _, sp := range imp.Named {
			if sp.Imported == sp.Local {
				parts = append(parts, sp.Local)
			} else {
				parts = append(parts, sp.Imported+" as "+sp.Local)
			}
		}
		lines = append(lines, fmt.Sprintf("import type { %s } from %q;", strings.Join(parts, ", "), imp.Specifier))
	}
	return strings.Join(lines, "\n")
}
