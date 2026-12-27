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
	return CompileFileWithHooks(filename, src, nil)
}

// CompileFileWithHooks transforms a Next.js TS/TSX/JS/JSX file with optional cross-file
// exported custom hook definitions resolved from local project imports.
func CompileFileWithHooks(filename string, src string, externalHooks map[string]*tsshim.CustomHookDef) Result {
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
	nextHelpers := map[string]bool{}
	var keptImports []string
	var reactImportsInfo []tsshim.ImportInfo
	var lucideImportsInfo []tsshim.ImportInfo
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
		case "lucide-react":
			if !imp.IsTypeOnly && len(imp.Named) > 0 && imp.DefaultName == "" && imp.NamespaceName == "" {
				lucideImportsInfo = append(lucideImportsInfo, imp)
				impEdits = append(impEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
			}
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
	lucideIcons := resolveLucideImports(filename, lucideImportsInfo)

	// Hygienically inline eligible same-file and cross-file custom hooks into component bodies
	// so their built-in hooks fuse directly into the caller's Bitmask AOT frame (zero Compat bailout).
	if inlined, changed := InlineCustomHooksWithExternal(filename, code, externalHooks); changed {
		code = inlined
		sf = tsshim.ParseFile(filename, code)
	}

	// Normalize trailing early conditional returns (`if (c) return <A />; return <B />;`)
	// into a single ternary return so guarded components compile to Pure Bitmask AOT.
	if normalized, changed := tsshim.NormalizeEarlyReturns(filename, code); changed {
		code = normalized
		sf = tsshim.ParseFile(filename, code)
	}

	// Lower AST-proven `use(Ctx)` (both top-level and conditional ternary) into `useContext(Ctx)`
	// so Context readers compile to Pure Bitmask AOT while `use(Promise)` stays safely in Compat.
	if normalized, changed := tsshim.NormalizeProvenUseContext(filename, code); changed {
		code = normalized
		sf = tsshim.ParseFile(filename, code)
	}

	// Optimize `cn("base", className)` -> `(className ? cn("base", className) : "base")`
	// for a 5.0x empty-className fast path while preserving 100% twMerge conflict resolution.
	if optimized, changed := OptimizeCNCalls(filename, code); changed {
		code = optimized
		sf = tsshim.ParseFile(filename, code)
	}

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
			// Non-pure components (un-inlined external custom hooks, use(promise), non-trailing
			// early returns, or render-time throws) run under react_compat's live `_currentInst`
			// with in-place DOM morphing via `_nnH` (createElement).
			continue
		}
		if fn.IsConstArrow {
			// Only lower PascalCase const-arrow functions that actually return JSX or call hooks,
			// so non-component PascalCase helpers (e.g. `const ParseDate = (a, b) => { ... }`) are preserved untouched.
			_, _, _, retExpr, hasRet := tsshim.FindBodyReturn(body)
			hasJSX := false
			if hasRet {
				_, _, hasJSX = parseJSX(retExpr)
				if !hasJSX && isConditionalExpr(retExpr) {
					hasJSX = true
				}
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
		propBits := map[string]int{}
		if len(propsMap) > 0 {
			pKeys := make([]string, 0, len(propsMap))
			for k := range propsMap {
				if k != "children" {
					pKeys = append(pKeys, k)
				}
			}
			sort.Strings(pKeys)
			for i, k := range pKeys {
				if i < 30 {
					propBits[k] = 1 << i
				}
			}
		}
		lctx := &lowerContext{
			helpers:      helpers,
			nextHelpers:  nextHelpers,
			signals:      map[string]string{},
			memos:        map[string]bool{},
			refs:         map[string]bool{},
			staticArrays: compStatic,
			propName:     propName,
			propsMap:     propsMap,
			propKeys:     propKeys,
			propBits:     propBits,
			nextPropBit:  len(propBits),
			localVars:    collectLocalVarDecls(body),
			lucideIcons:  lucideIcons,
			nodeID:       &nodeCounter,
			tmplID:       &tmplCounter,
			file:         filename,
			diags:        &res.Diagnostics,
			usesFrame:    &usesFrame,
			propDecls:    &propDecls,
			bit: &bitState{
				slotByName: map[string]int{},
				memoMasks:  map[string]int{},
			},
		}

		loweredBody := lowerComponentBody(body, lctx, restProp)
		hoistedTemplates = append(hoistedTemplates, lctx.templates...)
		res.Signals += len(lctx.signals)

		propMaskDecl := ""
		if (len(lctx.propUpdates) > 0 || (lctx.isBitMode() && (lctx.bit.hasPropEffects() || lctx.bit.hasPropLayoutEffects() || lctx.bit.hasPropInsertionEffects() || lctx.bit.hasPropMemos()))) && len(lctx.propBits) > 0 {
			var entries []string
			pKeys := make([]string, 0, len(lctx.propBits))
			for k := range lctx.propBits {
				pKeys = append(pKeys, k)
			}
			sort.Strings(pKeys)
			for _, k := range pKeys {
				extKey := k
				if ek, ok := lctx.propKeys[k]; ok && ek != "" {
					extKey = ek
				}
				entries = append(entries, fmt.Sprintf("%s: %d", propKey(extKey), lctx.propBits[k]))
			}
			propMaskDecl = fmt.Sprintf("\n(%s as any).$m = { %s };", fn.Name, strings.Join(entries, ", "))
		}

		if fn.IsConstArrow {
			asyncPrefix := ""
			if fn.IsAsync {
				asyncPrefix = "async "
			}
			out.WriteString(fmt.Sprintf("%sconst %s = %s(%s: Record<string, any> = {}, $h?: Element | null) => {%s};\n(%s as any).__nnNative = true;%s", prefix, fn.Name, asyncPrefix, propName, loweredBody, fn.Name, propMaskDecl))
			if fn.StmtEnd > fn.BodyEnd && fn.StmtEnd <= len(code) {
				cursor = fn.StmtEnd
			} else {
				cursor = fn.BodyEnd + 1
			}
		} else {
			out.WriteString(fmt.Sprintf("%sfunction %s(%s: Record<string, any> = {}, $h?: Element | null) {%s}\n(%s as any).__nnNative = true;%s", prefix, fn.Name, propName, loweredBody, fn.Name, propMaskDecl))
			cursor = fn.BodyEnd + 1
		}
	}
	out.WriteString(code[cursor:])

	// Compat JSX pass: first promote qualifying Compat-bailed PascalCase component returns
	// (>= 2 static HTML tags) to Tier 2 Block AOT (`$blk` + Hole-3), then lower all remaining
	// JSX syntax into standard React 19 `createElement` (`_nnH`) calls so zero raw JSX survives.
	finalBody := out.String()
	usedTier2Blk := false
	blkCounter := 0
	if isJSXFile && !res.IsServer && strings.Contains(finalBody, "<") {
		if t2Body, ok := lowerTier2CompatReturns(finalBody, &hoistedTemplates, &blkCounter, lucideIcons); ok {
			finalBody = t2Body
			usedTier2Blk = true
		}
	}
	usedCompatJSX := strings.Contains(finalBody, "_nnH(") || strings.Contains(finalBody, "_nnF")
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
					jNode = foldLucideIconsInTree(jNode, lucideIcons)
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

	// After all lowering passes, forward ONLY React/lucide-react imports that are still referenced
	// in finalBody (e.g. inside custom hooks like useAuth(), compat components, or icon config maps).
	// Fully lowered Pure AOT components stay 100% zero-runtime with zero react-compat or lucide-react import.
	if usedCompatJSX && usedTier2Blk {
		keptImports = append([]string{`import { createElement as _nnH, Fragment as _nnF, $blk } from "@native-next/react-compat";`}, keptImports...)
	} else if usedCompatJSX {
		keptImports = append([]string{`import { createElement as _nnH, Fragment as _nnF } from "@native-next/react-compat";`}, keptImports...)
	} else if usedTier2Blk {
		keptImports = append([]string{`import { $blk } from "@native-next/react-compat";`}, keptImports...)
	}
	var stillUsed map[string]bool
	if len(reactImportsInfo) > 0 || len(lucideImportsInfo) > 0 {
		stillUsed = collectReferencedIdents(finalBody)
	}
	if len(reactImportsInfo) > 0 {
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
	if len(lucideImportsInfo) > 0 {
		for _, imp := range lucideImportsInfo {
			if fwd := filterNamedImport(imp, stillUsed); fwd != "" {
				keptImports = append(keptImports, fmt.Sprintf(`import %s from "lucide-react";`, fwd))
			}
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
	if len(nextHelpers) > 0 {
		names := make([]string, 0, len(nextHelpers))
		for k := range nextHelpers {
			names = append(names, k)
		}
		sort.Strings(names)
		header.WriteString(fmt.Sprintf("import { %s } from \"@native-next/next\";\n", strings.Join(names, ", ")))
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

	// Pass 1: count state slots, memos & effects; enable zero-runtime 32-bit Bitmask Reduction
	// when 1..30 state slots OR stateless component with useEffect/useMemo (0 frames, 0 $e/$d).
	totalStateSlots := 0
	totalEffects := 0
	totalMemos := 0
	for _, h := range hooks {
		switch h.Hook {
		case "useState", "useReducer", "useOptimistic", "useTransition":
			if (len(h.Bindings) >= 1 && (h.Bindings[0] != "" || (len(h.Bindings) >= 2 && h.Bindings[1] != ""))) || len(h.ObjBindings) > 0 || h.ObjRest != "" {
				totalStateSlots++
			}
		case "useDeferredValue":
			if len(h.Args) >= 1 && len(h.Bindings) >= 1 && h.Bindings[0] != "" {
				totalStateSlots++
			}
		case "useActionState":
			if len(h.Bindings) >= 2 && h.Bindings[0] != "" {
				totalStateSlots++
				if len(h.Bindings) >= 3 && h.Bindings[2] != "" {
					totalStateSlots++
				}
			}
		case "useContext", "useSyncExternalStore":
			if len(h.Args) >= 1 && ((len(h.Bindings) >= 1 && h.Bindings[0] != "") || len(h.ObjBindings) > 0 || h.ObjRest != "") {
				totalStateSlots++
			}
		case "useFormStatus", "usePathname", "useSearchParams", "useParams":
			if (len(h.Bindings) >= 1 && h.Bindings[0] != "") || len(h.ObjBindings) > 0 || h.ObjRest != "" {
				totalStateSlots++
			}
		case "useEffect", "useLayoutEffect", "useInsertionEffect", "useImperativeHandle":
			if len(h.Args) >= 1 {
				totalEffects++
			}
		case "useMemo":
			if len(h.Args) >= 1 && ((len(h.Bindings) >= 1 && h.Bindings[0] != "") || len(h.ObjBindings) > 0 || h.ObjRest != "") {
				totalMemos++
			}
		case "useCallback":
			if len(h.Args) >= 1 && len(h.Bindings) >= 1 && h.Bindings[0] != "" && (!h.HasDeps || h.HasDynamicDeps || len(h.DepExprs) > 0) {
				totalMemos++
			}
		}
	}
	if lctx.bit != nil && ((totalStateSlots >= 1 && totalStateSlots <= 30) || (totalStateSlots == 0 && (totalEffects >= 1 || totalMemos >= 1))) {
		lctx.bit.enabled = true
	}

	slotIdx := 0
	for _, h := range hooks {
		switch h.Hook {
		case "useState", "useReducer", "useOptimistic", "useTransition":
			if (len(h.Bindings) >= 1 && (h.Bindings[0] != "" || (len(h.Bindings) >= 2 && h.Bindings[1] != ""))) || len(h.ObjBindings) > 0 || h.ObjRest != "" {
				if lctx.isBitMode() {
					if h.Hook == "useReducer" && (len(h.ObjBindings) > 0 || h.ObjRest != "") {
						redVar := fmt.Sprintf("_red$%d", len(lctx.bit.slots))
						sl := lctx.bit.addSlot(redVar)
						lctx.signals[redVar] = fmt.Sprintf("@%d", sl.idx)
						skipDecls[redVar] = true
						regRedField := func(local string) {
							skipDecls[local] = true
							if ownBit := lctx.bit.allocBit(); ownBit != 0 {
								lctx.signals[local] = "@m"
								lctx.bit.slotByName[local] = ownBit
							} else {
								lctx.memos[local] = true
								lctx.bit.memoMasks[local] = sl.bit
							}
						}
						for _, ob := range h.ObjBindings {
							regRedField(ob.Local)
						}
						if h.ObjRest != "" {
							regRedField(h.ObjRest)
						}
						if len(h.Bindings) >= 2 && h.Bindings[1] != "" {
							skipDecls[h.Bindings[1]] = true
						}
					} else {
						sl := lctx.bit.addSlot(h.Bindings[0])
						if h.Bindings[0] != "" {
							lctx.signals[h.Bindings[0]] = fmt.Sprintf("@%d", sl.idx)
							skipDecls[h.Bindings[0]] = true
						}
						if len(h.Bindings) >= 2 && h.Bindings[1] != "" {
							skipDecls[h.Bindings[1]] = true
						}
					}
				} else if len(h.Bindings) >= 2 && h.Bindings[0] != "" {
					lctx.signals[h.Bindings[0]] = fmt.Sprintf("#%d", slotIdx)
					lctx.markFrame()
					slotIdx++
					skipDecls[h.Bindings[0]] = true
					if h.Bindings[1] != "" {
						skipDecls[h.Bindings[1]] = true
					}
				}
			}
		case "useActionState":
			if len(h.Bindings) >= 2 && h.Bindings[0] != "" {
				if lctx.isBitMode() {
					sl := lctx.bit.addSlot(h.Bindings[0])
					lctx.signals[h.Bindings[0]] = fmt.Sprintf("@%d", sl.idx)
					skipDecls[h.Bindings[0]] = true
					if h.Bindings[1] != "" {
						skipDecls[h.Bindings[1]] = true
					}
					if len(h.Bindings) >= 3 && h.Bindings[2] != "" {
						psl := lctx.bit.addSlot(h.Bindings[2])
						lctx.signals[h.Bindings[2]] = fmt.Sprintf("@%d", psl.idx)
						skipDecls[h.Bindings[2]] = true
					}
				} else {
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
			}
		case "useEffect", "useLayoutEffect", "useInsertionEffect", "useImperativeHandle":
			if !lctx.isBitMode() {
				lctx.markFrame()
			}
		case "useMemo":
			if len(h.Args) >= 1 {
				isDestr := len(h.ObjBindings) > 0 || h.ObjRest != "" || len(h.Bindings) > 1
				if isDestr {
					for _, b := range h.Bindings {
						if b != "" {
							skipDecls[b] = true
						}
					}
					for _, ob := range h.ObjBindings {
						skipDecls[ob.Local] = true
					}
					if h.ObjRest != "" {
						skipDecls[h.ObjRest] = true
					}
					if lctx.isBitMode() {
						if h.HasDeps && !h.HasDynamicDeps && len(h.DepExprs) == 0 {
							continue
						}
						memVar := fmt.Sprintf("_mem$%d", len(lctx.bit.destrMemoNames))
						lctx.bit.destrMemoNames = append(lctx.bit.destrMemoNames, memVar)
						ownS := 0
						if totalStateSlots > 0 {
							ownS = lctx.bit.allocBit()
						}
						ownP := 0
						if len(lctx.propBits) > 0 {
							ownP = lctx.allocPropBit()
						}
						lctx.signals[memVar] = "@m"
						if ownS != 0 {
							lctx.bit.slotByName[memVar] = ownS
						}
						if ownP != 0 {
							if lctx.propMemoMasks == nil {
								lctx.propMemoMasks = map[string]int{}
							}
							lctx.propMemoMasks[memVar] = ownP
						}
						regField := func(local string) {
							if local == "" {
								return
							}
							fs := 0
							if ownS != 0 {
								fs = lctx.bit.allocBit()
							}
							fp := 0
							if ownP != 0 {
								fp = lctx.allocPropBit()
							}
							if fs != 0 || fp != 0 {
								lctx.signals[local] = "@m"
								if fs != 0 {
									lctx.bit.slotByName[local] = fs
								}
								if fp != 0 {
									if lctx.propMemoMasks == nil {
										lctx.propMemoMasks = map[string]int{}
									}
									lctx.propMemoMasks[local] = fp
								}
							} else {
								lctx.memos[local] = true
								if ownS != 0 {
									lctx.bit.memoMasks[local] = ownS
								}
								if ownP != 0 {
									if lctx.propMemoMasks == nil {
										lctx.propMemoMasks = map[string]int{}
									}
									lctx.propMemoMasks[local] = ownP
								}
							}
						}
						for _, b := range h.Bindings {
							regField(b)
						}
						for _, ob := range h.ObjBindings {
							regField(ob.Local)
						}
						if h.ObjRest != "" {
							regField(h.ObjRest)
						}
					}
					continue
				}
				if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
					name := h.Bindings[0]
					skipDecls[name] = true
					if lctx.isBitMode() {
						// Constant `useMemo(fn, [])` compiles to a plain `const` (zero bits, zero getters).
						if h.HasDeps && !h.HasDynamicDeps && len(h.DepExprs) == 0 {
							continue
						}
						// Cached Phase 1.5 `useMemo` compiles to a bare `let` with its own bit in `_c`/`_m`.
						ownS := 0
						if totalStateSlots > 0 {
							ownS = lctx.bit.allocBit()
						}
						ownP := 0
						if len(lctx.propBits) > 0 {
							ownP = lctx.allocPropBit()
						}
						if ownS != 0 || ownP != 0 {
							lctx.signals[name] = "@m"
							if ownS != 0 {
								lctx.bit.slotByName[name] = ownS
							}
							if ownP != 0 {
								if lctx.propMemoMasks == nil {
									lctx.propMemoMasks = map[string]int{}
								}
								lctx.propMemoMasks[name] = ownP
							}
							continue
						}
					}
					if h.ArrowBody != "" {
						lctx.memos[name] = true
					}
				}
			}
		case "useDeferredValue":
			if len(h.Args) >= 1 && len(h.Bindings) >= 1 && h.Bindings[0] != "" {
				name := h.Bindings[0]
				if lctx.isBitMode() {
					sl := lctx.bit.addSlot(name)
					lctx.signals[name] = fmt.Sprintf("@%d", sl.idx)
					skipDecls[name] = true
				} else {
					lctx.signals[name] = fmt.Sprintf("#%d", slotIdx)
					lctx.markFrame()
					slotIdx++
					skipDecls[name] = true
				}
			}
		case "useContext", "useSyncExternalStore", "useFormStatus", "usePathname", "useSearchParams", "useParams":
			if h.Hook == "useFormStatus" || h.Hook == "usePathname" || h.Hook == "useSearchParams" || h.Hook == "useParams" || len(h.Args) >= 1 {
				if lctx.isBitMode() {
					if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
						name := h.Bindings[0]
						sl := lctx.bit.addSlot(name)
						lctx.signals[name] = fmt.Sprintf("@%d", sl.idx)
						skipDecls[name] = true
					} else if len(h.ObjBindings) > 0 || h.ObjRest != "" {
						prefix := "_ctx$"
						if h.Hook == "useSyncExternalStore" || h.Hook == "usePathname" || h.Hook == "useSearchParams" || h.Hook == "useParams" {
							prefix = "_ses$"
						}
						boxVar := fmt.Sprintf("%s%d", prefix, len(lctx.bit.slots))
						sl := lctx.bit.addSlot(boxVar)
						lctx.signals[boxVar] = fmt.Sprintf("@%d", sl.idx)
						skipDecls[boxVar] = true
						regField := func(local string) {
							skipDecls[local] = true
							if ownBit := lctx.bit.allocBit(); ownBit != 0 {
								lctx.signals[local] = "@m"
								lctx.bit.slotByName[local] = ownBit
							} else {
								lctx.memos[local] = true
								lctx.bit.memoMasks[local] = sl.bit
							}
						}
						for _, ob := range h.ObjBindings {
							regField(ob.Local)
						}
						if h.ObjRest != "" {
							regField(h.ObjRest)
						}
					}
				} else if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
					lctx.signals[h.Bindings[0]] = fmt.Sprintf("#%d", slotIdx)
					lctx.markFrame()
					slotIdx++
					skipDecls[h.Bindings[0]] = true
				}
			}
		case "useCallback":
			if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
				name := h.Bindings[0]
				skipDecls[name] = true
				if lctx.isBitMode() && (!h.HasDeps || h.HasDynamicDeps || len(h.DepExprs) > 0) {
					if bit := lctx.bit.allocBit(); bit != 0 {
						lctx.bit.slotByName[name] = bit
						lctx.signals[name] = fmt.Sprintf("@m%d", bit)
					}
					if len(lctx.propBits) > 0 {
						if pbit := lctx.allocPropBit(); pbit != 0 {
							if lctx.propMemoMasks == nil {
								lctx.propMemoMasks = map[string]int{}
							}
							lctx.propMemoMasks[name] = pbit
						}
					}
				}
			}
		case "useEffectEvent", "useRef", "useId":
			if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
				skipDecls[h.Bindings[0]] = true
			}
		}
	}

	// Capture non-state static arrays declared inside the component body for unrolling.
	for k, v := range extractStaticArrays(body, lctx.signals) {
		lctx.staticArrays[k] = v
	}

	// Pass 1.5: Auto-lower derived `const x = expr;` declarations that depend on any state
	// signal, memo, or prop into zero-overhead reactive getters `const x = () => (expr);` BEFORE
	// Pass 2 lowers `useMemo`/`useCallback`/`useEffect`, so hooks referencing derived consts
	// (e.g. `const pageRows = table.getRowModel().rows; const grouped = useMemo(() => fn(pageRows))`)
	// rewrite `pageRows` -> `pageRows()` accurately.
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
			deps := tsshim.CollectExprDeps(dc.Init, depSignals, lctx.memos)
			if len(deps) == 0 {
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
			if lctx.isBitMode() {
				lctx.bit.memoMasks[dc.Name] = lctx.depsBitmask(deps)
			}
			if len(lctx.propBits) > 0 {
				pm := 0
				for _, d := range deps {
					if pb, ok := lctx.propBits[d]; ok {
						pm |= pb
					}
					if pmm, ok := lctx.propMemoMasks[d]; ok {
						pm |= pmm
					}
				}
				if pm > 0 {
					if lctx.propMemoMasks == nil {
						lctx.propMemoMasks = map[string]int{}
					}
					lctx.propMemoMasks[dc.Name] = pm
				}
			}
			skipDecls[dc.Name] = true
		}
		if len(derivedEdits) > 0 {
			body = tsshim.ApplyEdits(body, derivedEdits)
			hooks = tsshim.FindTopLevelHooks(body)
		}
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
		if len(h.Bindings) < 1 || (h.Bindings[0] == "" && (len(h.Bindings) < 2 || h.Bindings[1] == "")) {
			return "", false
		}
		init := "undefined"
		if len(h.Args) >= 1 && strings.TrimSpace(h.Args[0]) != "" {
			rawInit := strings.TrimSpace(h.Args[0])
			init = lctx.rewriteExpr(rawInit)
			if h.FirstArgIsFunc {
				init = fmt.Sprintf("(%s)()", init)
			} else if !isNonFunctionLiteral(rawInit) {
				init = fmt.Sprintf("((_iv: any) => typeof _iv === 'function' ? _iv() : _iv)(%s)", init)
			}
		}
		sig := h.Bindings[0]
		setter := ""
		if len(h.Bindings) >= 2 {
			setter = h.Bindings[1]
		}
		if lctx.isBitMode() {
			lctx.use("$q")
			if sig == "" {
				// Elided state value `const [, setTick] = useState(0);`
				sl := lctx.bit.slots[len(lctx.bit.slots)-1]
				for _, cand := range lctx.bit.slots {
					if cand.name == "" {
						sl = cand
						break
					}
				}
				return fmt.Sprintf(
					"let %s: any = %s; const %s: { (_n: (_p: any) => any): void; (_n: any): void } = (_x: any): void => { if (_d < 0) return; %s = typeof _x === 'function' ? _x(%s) : _x; if (!_d) $q(_fl); _d |= %d; };",
					sl.nextVar, init, setter, sl.nextVar, sl.nextVar, sl.bit,
				), true
			}
			bit := lctx.bit.slotByName[sig]
			var sl bitSlot
			for _, cand := range lctx.bit.slots {
				if cand.bit == bit {
					sl = cand
					break
				}
			}
			if setter == "" {
				// Read-only `const [val] = useState(init);`
				return fmt.Sprintf("let %s: any = %s, %s: any = %s;", sig, init, sl.nextVar, sig), true
			}
			return fmt.Sprintf(
				"let %s: any = %s, %s: any = %s; const %s: { (_n: (_p: any) => any): void; (_n: any): void } = (_x: any): void => { if (_d < 0) return; %s = typeof _x === 'function' ? _x(_d & %d ? %s : %s) : _x; if (!_d) $q(_fl); _d |= %d; };",
				sig, init, sl.nextVar, sig, setter, sl.nextVar, sl.bit, sl.nextVar, sig, sl.bit,
			), true
		}
		if sig == "" || setter == "" {
			return "", false
		}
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
		if len(h.Args) < 2 {
			return "", false
		}
		isDestr := len(h.ObjBindings) > 0 || h.ObjRest != ""
		sig := ""
		dispatch := ""
		if len(h.Bindings) >= 1 {
			sig = h.Bindings[0]
		}
		if len(h.Bindings) >= 2 {
			dispatch = h.Bindings[1]
		}
		if !isDestr && sig == "" && dispatch == "" {
			return "", false
		}
		reducer, init := lctx.rewriteExpr(strings.TrimSpace(h.Args[0])), lctx.rewriteExpr(strings.TrimSpace(h.Args[1]))
		if len(h.Args) >= 3 && strings.TrimSpace(h.Args[2]) != "" {
			init = fmt.Sprintf("(%s)(%s)", lctx.rewriteExpr(strings.TrimSpace(h.Args[2])), init)
		}
		if lctx.isBitMode() {
			lctx.use("$q")
			if isDestr {
				var sl bitSlot
				for _, cand := range lctx.bit.slots {
					if strings.HasPrefix(cand.name, "_red$") && !lctx.bit.usedReducerSlots[cand.name] {
						sl = cand
						if lctx.bit.usedReducerSlots == nil {
							lctx.bit.usedReducerSlots = map[string]bool{}
						}
						lctx.bit.usedReducerSlots[cand.name] = true
						break
					}
				}
				var parts []string
				dispPart := ""
				if dispatch != "" {
					dispPart = fmt.Sprintf(" const %s = (_a: any): void => { if (_d < 0) return; %s = (%s)(_d & %d ? %s : %s, _a); if (!_d) $q(_fl); _d |= %d; };",
						dispatch, sl.nextVar, reducer, sl.bit, sl.nextVar, sl.name, sl.bit)
				}
				parts = append(parts, fmt.Sprintf("let %s: any = %s, %s: any = %s;%s", sl.name, init, sl.nextVar, sl.name, dispPart))
				for _, ob := range h.ObjBindings {
					access := fmt.Sprintf("%s.%s", sl.name, ob.Key)
					if ob.Default != "" {
						access = fmt.Sprintf("(%s ?? (%s))", access, lctx.rewriteExpr(ob.Default))
					}
					if ownBit := lctx.bit.slotByName[ob.Local]; ownBit != 0 && !lctx.memos[ob.Local] {
						initExpr := "(" + access + ")"
						lctx.bit.memos = append(lctx.bit.memos, bitMemo{
							name:     ob.Local,
							initExpr: initExpr,
							depState: sl.bit,
							ownState: ownBit,
						})
						parts = append(parts, fmt.Sprintf("let %s: any = %s;", ob.Local, initExpr))
					} else {
						parts = append(parts, fmt.Sprintf("const %s = () => (%s);", ob.Local, access))
					}
				}
				if h.ObjRest != "" {
					var omit []string
					for i, ob := range h.ObjBindings {
						omit = append(omit, fmt.Sprintf("%s: _o%d", propKey(ob.Key), i))
					}
					restExpr := fmt.Sprintf("(() => { const { %s, ..._r } = %s || {}; return _r; })()", strings.Join(omit, ", "), sl.name)
					if len(omit) == 0 {
						restExpr = fmt.Sprintf("({ ...(%s) })", sl.name)
					}
					if ownBit := lctx.bit.slotByName[h.ObjRest]; ownBit != 0 && !lctx.memos[h.ObjRest] {
						lctx.bit.memos = append(lctx.bit.memos, bitMemo{
							name:     h.ObjRest,
							initExpr: restExpr,
							depState: sl.bit,
							ownState: ownBit,
						})
						parts = append(parts, fmt.Sprintf("let %s: any = %s;", h.ObjRest, restExpr))
					} else {
						parts = append(parts, fmt.Sprintf("const %s = () => %s;", h.ObjRest, restExpr))
					}
				}
				return strings.Join(parts, " "), true
			}
			if sig == "" {
				// Elided state: `const [, dispatch] = useReducer(reducer, init)`
				var sl bitSlot
				for _, cand := range lctx.bit.slots {
					if cand.name == "" {
						sl = cand
						break
					}
				}
				return fmt.Sprintf(
					"let %s: any = %s; const %s = (_a: any): void => { if (_d < 0) return; %s = (%s)(%s, _a); };",
					sl.nextVar, init, dispatch, sl.nextVar, reducer, sl.nextVar,
				), true
			}
			bit := lctx.bit.slotByName[sig]
			var sl bitSlot
			for _, cand := range lctx.bit.slots {
				if cand.bit == bit {
					sl = cand
					break
				}
			}
			if dispatch == "" {
				return fmt.Sprintf("let %s: any = %s, %s: any = %s;", sig, init, sl.nextVar, sig), true
			}
			return fmt.Sprintf(
				"let %s: any = %s, %s: any = %s; const %s = (_a: any): void => { if (_d < 0) return; %s = (%s)(_d & %d ? %s : %s, _a); if (!_d) $q(_fl); _d |= %d; };",
				sig, init, sl.nextVar, sig, dispatch, sl.nextVar, reducer, sl.bit, sl.nextVar, sig, sl.bit,
			), true
		}
		if sig == "" || dispatch == "" {
			return "", false
		}
		idx := strings.TrimPrefix(lctx.signals[sig], "#")
		lctx.use("$f")
		lctx.use("$g")
		lctx.use("$s")
		lctx.use("$d")
		return fmt.Sprintf(
			"$.v[%s] = %s; const %s = (_a: any): void => $s($, %s, (%s)($g($, %s), _a));",
			idx, init, dispatch, idx, reducer, idx,
		), true

	case "useRouter":
		lctx.useNext("__nnRouter")
		if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
			return fmt.Sprintf("const %s: any = __nnRouter;", h.Bindings[0]), true
		}
		if len(h.ObjBindings) > 0 {
			var parts []string
			for _, ob := range h.ObjBindings {
				if ob.Default != "" {
					parts = append(parts, fmt.Sprintf("%s: %s = %s", ob.Key, ob.Local, ob.Default))
				} else if ob.Key != ob.Local {
					parts = append(parts, fmt.Sprintf("%s: %s", ob.Key, ob.Local))
				} else {
					parts = append(parts, ob.Local)
				}
			}
			return fmt.Sprintf("const { %s }: any = __nnRouter;", strings.Join(parts, ", ")), true
		}
		return "", true

	case "useSyncExternalStore", "usePathname", "useSearchParams", "useParams":
		var rawSub, rawSnap string
		switch h.Hook {
		case "usePathname":
			lctx.useNext("__nnSubPathname")
			lctx.useNext("__nnGetPathname")
			rawSub, rawSnap = "__nnSubPathname", "__nnGetPathname"
		case "useSearchParams":
			lctx.useNext("__nnSubSearch")
			lctx.useNext("__nnGetSearchParams")
			rawSub, rawSnap = "__nnSubSearch", "__nnGetSearchParams"
		case "useParams":
			lctx.useNext("__nnSubParams")
			lctx.useNext("__nnGetParams")
			rawSub, rawSnap = "__nnSubParams", "__nnGetParams"
		default:
			if len(h.Args) < 2 {
				return "", false
			}
			rawSub = strings.TrimSpace(h.Args[0])
			rawSnap = strings.TrimSpace(h.Args[1])
		}
		subExpr := lctx.rewriteExpr(rawSub)
		snapExpr := lctx.rewriteExpr(rawSnap)
		if lctx.isBitMode() {
			lctx.use("$ses")
			lctx.use("$q")
			depState := lctx.depsBitmask(lctx.collectDeps(rawSub)) | lctx.depsBitmask(lctx.collectDeps(rawSnap))
			depProp := lctx.propMaskForExpr(rawSub) | lctx.propMaskForExpr(rawSnap)
			isDynamic := depState != 0 || depProp != 0

			emitSesInit := func(sl bitSlot, targetName string) string {
				sVar := lctx.nextVar("se")
				uVar := sVar + "_u"
				gVar := sVar + "_g"
				subVar := sVar + "_s"
				cbVar := sVar + "_cb"
				lctx.bit.disposes = append(lctx.bit.disposes, fmt.Sprintf("if (%s) %s();", uVar, uVar))
				if isDynamic {
					reVar := sVar + "_re"
					ownP := 0
					if depProp != 0 {
						ownP = lctx.allocPropBit()
						if ownP != 0 {
							if lctx.propMemoMasks == nil {
								lctx.propMemoMasks = map[string]int{}
							}
							lctx.propMemoMasks[targetName] = ownP
						}
					}
					lctx.bit.memos = append(lctx.bit.memos, bitMemo{
						name:     targetName,
						initExpr: reVar + "()",
						depState: depState,
						depProp:  depProp,
						ownState: sl.bit,
						ownProp:  ownP,
					})
					return fmt.Sprintf(
						"let %s: any = %s, %s: any = %s, %s: any = null; const %s = (): void => { if (_d < 0) return; const _nv = %s(); if ((_d & %d) || !Object.is(%s, _nv)) { %s = _nv; if (!_d) $q(_fl); _d |= %d; } }; const [%s, %s_0] = $ses(%s, %s, %s); %s = %s_0; let %s: any = %s, %s: any = %s; const %s = (): any => { const _ns = %s; %s = %s; if (!Object.is(%s, _ns)) { if (%s) %s(); %s = _ns; const _nu = typeof _ns === 'function' ? _ns(%s) : null; %s = typeof _nu === 'function' ? _nu : null; } const _nv = %s(); %s = _nv; return _nv; };",
						subVar, subExpr, gVar, snapExpr, uVar, cbVar, gVar, sl.bit, targetName, sl.nextVar, sl.bit,
						sVar, uVar, subVar, gVar, cbVar, uVar, uVar,
						targetName, sVar, sl.nextVar, targetName,
						reVar, subExpr, gVar, snapExpr, subVar, uVar, uVar, subVar, cbVar, uVar, gVar, sl.nextVar,
					)
				}
				return fmt.Sprintf(
					"const %s: any = %s; const [%s, %s] = $ses(%s, %s, (): void => { if (_d < 0) return; const _nv = %s(); if ((_d & %d) || !Object.is(%s, _nv)) { %s = _nv; if (!_d) $q(_fl); _d |= %d; } }); let %s: any = %s, %s: any = %s;",
					gVar, snapExpr, sVar, uVar, subExpr, gVar, gVar, sl.bit, targetName, sl.nextVar, sl.bit, targetName, sVar, sl.nextVar, targetName,
				)
			}

			if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
				sig := h.Bindings[0]
				bit := lctx.bit.slotByName[sig]
				var sl bitSlot
				for _, cand := range lctx.bit.slots {
					if cand.bit == bit {
						sl = cand
						break
					}
				}
				return emitSesInit(sl, sig), true
			}
			if len(h.ObjBindings) > 0 || h.ObjRest != "" {
				var sl bitSlot
				for _, cand := range lctx.bit.slots {
					if strings.HasPrefix(cand.name, "_ses$") && !lctx.bit.usedSesSlots[cand.name] {
						sl = cand
						if lctx.bit.usedSesSlots == nil {
							lctx.bit.usedSesSlots = map[string]bool{}
						}
						lctx.bit.usedSesSlots[cand.name] = true
						break
					}
				}
				var parts []string
				parts = append(parts, emitSesInit(sl, sl.name))
				for _, ob := range h.ObjBindings {
					access := fmt.Sprintf("%s.%s", sl.name, ob.Key)
					if ob.Default != "" {
						access = fmt.Sprintf("(%s ?? (%s))", access, lctx.rewriteExpr(ob.Default))
					}
					if ownBit := lctx.bit.slotByName[ob.Local]; ownBit != 0 && !lctx.memos[ob.Local] {
						initExpr := "(" + access + ")"
						lctx.bit.memos = append(lctx.bit.memos, bitMemo{
							name:     ob.Local,
							initExpr: initExpr,
							depState: sl.bit,
							ownState: ownBit,
						})
						parts = append(parts, fmt.Sprintf("let %s: any = %s;", ob.Local, initExpr))
					} else {
						parts = append(parts, fmt.Sprintf("const %s = () => (%s);", ob.Local, access))
					}
				}
				if h.ObjRest != "" {
					var omit []string
					for i, ob := range h.ObjBindings {
						omit = append(omit, fmt.Sprintf("%s: _o%d", propKey(ob.Key), i))
					}
					restExpr := fmt.Sprintf("(() => { const { %s, ..._r } = %s || {}; return _r; })()", strings.Join(omit, ", "), sl.name)
					if len(omit) == 0 {
						restExpr = fmt.Sprintf("({ ...(%s) })", sl.name)
					}
					if ownBit := lctx.bit.slotByName[h.ObjRest]; ownBit != 0 && !lctx.memos[h.ObjRest] {
						lctx.bit.memos = append(lctx.bit.memos, bitMemo{
							name:     h.ObjRest,
							initExpr: restExpr,
							depState: sl.bit,
							ownState: ownBit,
						})
						parts = append(parts, fmt.Sprintf("let %s: any = %s;", h.ObjRest, restExpr))
					} else {
						parts = append(parts, fmt.Sprintf("const %s = () => %s;", h.ObjRest, restExpr))
					}
				}
				return strings.Join(parts, " "), true
			}
			return "", false
		}
		if len(h.Bindings) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		sig := h.Bindings[0]
		idx := strings.TrimPrefix(lctx.signals[sig], "#")
		lctx.use("$ses")
		lctx.use("$f")
		lctx.use("$s")
		lctx.use("$d")
		sVar := lctx.nextVar("se")
		uVar := sVar + "_u"
		gVar := sVar + "_g"
		return fmt.Sprintf(
			"const %s: any = %s; const [%s, %s] = $ses(%s, %s, () => $s($, %s, %s())); $.v[%s] = %s; if (%s) $.c.push(%s);",
			gVar, snapExpr, sVar, uVar, subExpr, gVar, idx, gVar, idx, sVar, uVar, uVar,
		), true

	case "useId":
		if len(h.Bindings) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		lctx.use("$id")
		return fmt.Sprintf("const %s: string = $id();", h.Bindings[0]), true

	case "useDebugValue":
		return "", true

	case "useContext", "useFormStatus":
		if h.Hook == "useContext" && len(h.Args) < 1 {
			return "", false
		}
		rawCtxArg := ""
		ctxExpr := "$formCtx"
		if h.Hook == "useFormStatus" {
			lctx.use("$formCtx")
		} else {
			rawCtxArg = strings.TrimSpace(h.Args[0])
			ctxExpr = lctx.rewriteExpr(rawCtxArg)
		}
		if lctx.isBitMode() {
			lctx.use("$cx")
			lctx.use("$q")
			ctxDepState := lctx.depsBitmask(lctx.collectDeps(rawCtxArg))
			ctxDepProp := lctx.propMaskForExpr(rawCtxArg)
			isDynamicCtx := ctxDepState != 0 || ctxDepProp != 0

			emitCtxInit := func(sl bitSlot, targetName string) string {
				cVar := lctx.nextVar("cx")
				uVar := cVar + "_u"
				if isDynamicCtx {
					lctx.use("snapCtx")
					lctx.use("runCtx")
					cbVar := cVar + "_cb"
					reVar := cVar + "_re"
					csVar := cVar + "_cs"
					ownP := 0
					if ctxDepProp != 0 {
						ownP = lctx.allocPropBit()
						if ownP != 0 {
							if lctx.propMemoMasks == nil {
								lctx.propMemoMasks = map[string]int{}
							}
							lctx.propMemoMasks[targetName] = ownP
						}
					}
					lctx.bit.disposes = append(lctx.bit.disposes, fmt.Sprintf("if (%s) %s();", uVar, uVar))
					lctx.bit.memos = append(lctx.bit.memos, bitMemo{
						name:     targetName,
						initExpr: reVar + "()",
						depState: ctxDepState,
						depProp:  ctxDepProp,
						ownState: sl.bit,
						ownProp:  ownP,
					})
					return fmt.Sprintf(
						"const %s = snapCtx(); let %s: any = null; const %s = (_x: any): void => { if (_d < 0) return; %s = _x; if (!_d) $q(_fl); _d |= %d; }; const %s = (): any => { if (%s) %s(); return runCtx(%s, () => { const [_v, _u] = $cx(%s, %s); %s = _u; return _v; }); }; let %s: any = %s(), %s: any = %s;",
						csVar, uVar, cbVar, sl.nextVar, sl.bit, reVar, uVar, uVar, csVar, ctxExpr, cbVar, uVar, targetName, reVar, sl.nextVar, targetName,
					)
				}
				lctx.bit.disposes = append(lctx.bit.disposes, fmt.Sprintf("if (%s) %s();", uVar, uVar))
				return fmt.Sprintf(
					"const [%s, %s] = $cx(%s, (_x: any): void => { if (_d < 0) return; %s = _x; if (!_d) $q(_fl); _d |= %d; }); let %s: any = %s, %s: any = %s;",
					cVar, uVar, ctxExpr, sl.nextVar, sl.bit, targetName, cVar, sl.nextVar, targetName,
				)
			}

			if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
				sig := h.Bindings[0]
				bit := lctx.bit.slotByName[sig]
				var sl bitSlot
				for _, cand := range lctx.bit.slots {
					if cand.bit == bit {
						sl = cand
						break
					}
				}
				return emitCtxInit(sl, sig), true
			}
			if len(h.ObjBindings) > 0 || h.ObjRest != "" {
				var sl bitSlot
				for _, cand := range lctx.bit.slots {
					if strings.HasPrefix(cand.name, "_ctx$") && !lctx.bit.usedCtxSlots[cand.name] {
						sl = cand
						if lctx.bit.usedCtxSlots == nil {
							lctx.bit.usedCtxSlots = map[string]bool{}
						}
						lctx.bit.usedCtxSlots[cand.name] = true
						break
					}
				}
				var parts []string
				parts = append(parts, emitCtxInit(sl, sl.name))
				for _, ob := range h.ObjBindings {
					access := fmt.Sprintf("%s.%s", sl.name, ob.Key)
					if ob.Default != "" {
						access = fmt.Sprintf("(%s ?? (%s))", access, lctx.rewriteExpr(ob.Default))
					}
					if ownBit := lctx.bit.slotByName[ob.Local]; ownBit != 0 && !lctx.memos[ob.Local] {
						initExpr := "(" + access + ")"
						lctx.bit.memos = append(lctx.bit.memos, bitMemo{
							name:     ob.Local,
							initExpr: initExpr,
							depState: sl.bit,
							ownState: ownBit,
						})
						parts = append(parts, fmt.Sprintf("let %s: any = %s;", ob.Local, initExpr))
					} else {
						parts = append(parts, fmt.Sprintf("const %s = () => (%s);", ob.Local, access))
					}
				}
				if h.ObjRest != "" {
					var omit []string
					for i, ob := range h.ObjBindings {
						omit = append(omit, fmt.Sprintf("%s: _o%d", propKey(ob.Key), i))
					}
					restExpr := fmt.Sprintf("(() => { const { %s, ..._r } = %s || {}; return _r; })()", strings.Join(omit, ", "), sl.name)
					if len(omit) == 0 {
						restExpr = fmt.Sprintf("({ ...(%s) })", sl.name)
					}
					if ownBit := lctx.bit.slotByName[h.ObjRest]; ownBit != 0 && !lctx.memos[h.ObjRest] {
						lctx.bit.memos = append(lctx.bit.memos, bitMemo{
							name:     h.ObjRest,
							initExpr: restExpr,
							depState: sl.bit,
							ownState: ownBit,
						})
						parts = append(parts, fmt.Sprintf("let %s: any = %s;", h.ObjRest, restExpr))
					} else {
						parts = append(parts, fmt.Sprintf("const %s = () => %s;", h.ObjRest, restExpr))
					}
				}
				return strings.Join(parts, " "), true
			}
			return "", false
		}
		if len(h.Bindings) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		idx := strings.TrimPrefix(lctx.signals[h.Bindings[0]], "#")
		lctx.use("$cx")
		lctx.use("$f")
		lctx.use("$s")
		lctx.use("$d")
		cVar := lctx.nextVar("cx")
		return fmt.Sprintf(
			"const [%s, %s_u] = $cx(%s, (_x: any): void => $s($, %s, _x)); $.v[%s] = %s; if (%s_u) $.c.push(%s_u);",
			cVar, cVar, ctxExpr, idx, idx, cVar, cVar, cVar,
		), true

	case "useTransition":
		if len(h.Bindings) < 1 {
			return "", false
		}
		pendVar := h.Bindings[0]
		startVar := ""
		if len(h.Bindings) >= 2 {
			startVar = h.Bindings[1]
		}
		if pendVar == "" && startVar == "" {
			return "", false
		}
		if lctx.isBitMode() {
			lctx.use("$trEnter")
			lctx.use("$trExit")
			if pendVar == "" {
				return fmt.Sprintf(
					"const %s = (_fn: any): void => { if (_d < 0 || typeof _fn !== 'function') return; $trEnter(); try { const _r = _fn(); if (_r && typeof _r.then === 'function') { _r.then($trExit, $trExit); return; } } catch (_e) { $trExit(); throw _e; } $trExit(); };",
					startVar,
				), true
			}
			lctx.use("$q")
			bit := lctx.bit.slotByName[pendVar]
			var sl bitSlot
			for _, cand := range lctx.bit.slots {
				if cand.bit == bit {
					sl = cand
					break
				}
			}
			if startVar == "" {
				return fmt.Sprintf("let %s: any = false, %s: any = false;", pendVar, sl.nextVar), true
			}
			cntVar := lctx.nextVar("tr")
			return fmt.Sprintf(
				"let %s: any = false, %s: any = false, %s: number = 0; const %s = (_fn: any): void => { if (_d < 0 || typeof _fn !== 'function') return; $trEnter(); try { const _r = _fn(); if (_r && typeof _r.then === 'function') { if (++%s === 1) { %s = true; if (!_d) $q(_fl); _d |= %d; } const _dn = (): void => { if (--%s === 0 && _d >= 0) { %s = false; if (!_d) $q(_fl); _d |= %d; } $trExit(); }; _r.then(_dn, _dn); return; } } catch (_e) { $trExit(); throw _e; } $trExit(); };",
				pendVar, sl.nextVar, cntVar, startVar, cntVar, sl.nextVar, sl.bit, cntVar, sl.nextVar, sl.bit,
			), true
		}
		if pendVar == "" || startVar == "" {
			return "", false
		}
		idx := strings.TrimPrefix(lctx.signals[pendVar], "#")
		lctx.use("$f")
		lctx.use("$s")
		lctx.use("$d")
		lctx.use("$trEnter")
		lctx.use("$trExit")
		cntVar := lctx.nextVar("tr")
		return fmt.Sprintf(
			"$.v[%s] = false; let %s: number = 0; const %s = (_fn: any): void => { if (typeof _fn !== 'function') return; $trEnter(); try { const _r = _fn(); if (_r && typeof _r.then === 'function') { if (++%s === 1) $s($, %s, true); const _dn = (): void => { if (--%s === 0) $s($, %s, false); $trExit(); }; _r.then(_dn, _dn); return; } } catch (_e) { $trExit(); throw _e; } $trExit(); };",
			idx, cntVar, startVar, cntVar, idx, cntVar, idx,
		), true

	case "useDeferredValue":
		if len(h.Bindings) < 1 || len(h.Args) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		sig := h.Bindings[0]
		rawVal := strings.TrimSpace(h.Args[0])
		valExpr := lctx.rewriteExpr(rawVal)
		hasInit := len(h.Args) >= 2 && strings.TrimSpace(h.Args[1]) != ""
		initExpr := valExpr
		if hasInit {
			initExpr = lctx.rewriteExpr(strings.TrimSpace(h.Args[1]))
		}
		if lctx.isBitMode() {
			depState := lctx.depsBitmask(lctx.collectDeps(rawVal))
			depProp := lctx.propMaskForExpr(rawVal)
			bit := lctx.bit.slotByName[sig]
			var sl bitSlot
			for _, cand := range lctx.bit.slots {
				if cand.bit == bit {
					sl = cand
					break
				}
			}
			if depState == 0 && depProp == 0 && !hasInit {
				return fmt.Sprintf("let %s: any = %s, %s: any = %s;", sig, valExpr, sl.nextVar, sig), true
			}
			lctx.use("$defer")
			lctx.use("$q")
			dvVar := lctx.nextVar("dv")
			tVar := dvVar + "_t"
			vVar := dvVar + "_v"
			scVar := dvVar + "_s"
			lctx.bit.disposes = append(lctx.bit.disposes, fmt.Sprintf("if (%s) { $defer(null, %s); %s = 0; }", tVar, tVar, tVar))
			if depState != 0 || depProp != 0 {
				lctx.bit.memos = append(lctx.bit.memos, bitMemo{
					name:     vVar,
					initExpr: scVar + "()",
					depState: depState,
					depProp:  depProp,
					ownState: 0,
					ownProp:  0,
				})
			}
			mountKick := ""
			if hasInit {
				mountKick = fmt.Sprintf(" if (!Object.is(%s, %s)) %s();", sig, vVar, scVar)
			}
			return fmt.Sprintf(
				"let %s: any = %s, %s: any = %s, %s: any = %s, %s: any = 0; const %s = (): any => { const _nv = %s; %s = _nv; %s = $defer(() => { %s = 0; if (_d < 0) return; if ((_d & %d) || !Object.is(%s, %s)) { %s = %s; if (!_d) $q(_fl); _d |= %d; } }, %s); return _nv; };%s",
				sig, initExpr, sl.nextVar, sig, vVar, valExpr, tVar, scVar, valExpr, vVar, tVar, tVar, sl.bit, sig, vVar, sl.nextVar, vVar, sl.bit, tVar, mountKick,
			), true
		}
		idx := strings.TrimPrefix(lctx.signals[sig], "#")
		lctx.use("$f")
		lctx.use("$s")
		lctx.use("$d")
		return fmt.Sprintf("$.v[%s] = %s;", idx, initExpr), true

	case "useOptimistic":
		if len(h.Bindings) < 2 || len(h.Args) < 1 || h.Bindings[0] == "" || h.Bindings[1] == "" {
			return "", false
		}
		sig, setter := h.Bindings[0], h.Bindings[1]
		rawBase := strings.TrimSpace(h.Args[0])
		base := lctx.rewriteExpr(rawBase)
		if lctx.isBitMode() {
			lctx.use("$q")
			lctx.use("$onTrEnd")
			bit := lctx.bit.slotByName[sig]
			var sl bitSlot
			for _, cand := range lctx.bit.slots {
				if cand.bit == bit {
					sl = cand
					break
				}
			}
			baseState := lctx.depsBitmask(lctx.collectDeps(rawBase))
			baseProp := lctx.propMaskForExpr(rawBase)
			if baseState != 0 || baseProp != 0 {
				ownP := 0
				if baseProp != 0 {
					ownP = lctx.allocPropBit()
					if ownP != 0 {
						if lctx.propMemoMasks == nil {
							lctx.propMemoMasks = map[string]int{}
						}
						lctx.propMemoMasks[sig] = ownP
					}
				}
				lctx.bit.memos = append(lctx.bit.memos, bitMemo{
					name:     sig,
					initExpr: fmt.Sprintf("((_ov: any) => (%s = _ov))(%s)", sl.nextVar, base),
					depState: baseState,
					depProp:  baseProp,
					ownState: sl.bit,
					ownProp:  ownP,
				})
			}
			rvVar := lctx.nextVar("rv")
			rvDecl := fmt.Sprintf("const %s = (): void => { if (_d < 0) return; %s = (%s); if (!_d) $q(_fl); _d |= %d; };", rvVar, sl.nextVar, base, sl.bit)
			if len(h.Args) >= 2 && strings.TrimSpace(h.Args[1]) != "" {
				updFn := lctx.rewriteExpr(strings.TrimSpace(h.Args[1]))
				return fmt.Sprintf(
					"let %s: any = %s, %s: any = %s; %s const %s = (_a: any): void => { if (_d < 0) return; %s = (%s)(_d & %d ? %s : %s, _a); if (!_d) $q(_fl); _d |= %d; $onTrEnd(%s); };",
					sig, base, sl.nextVar, sig, rvDecl, setter, sl.nextVar, updFn, sl.bit, sl.nextVar, sig, sl.bit, rvVar,
				), true
			}
			return fmt.Sprintf(
				"let %s: any = %s, %s: any = %s; %s const %s = (_x: any): void => { if (_d < 0) return; %s = _x; if (!_d) $q(_fl); _d |= %d; $onTrEnd(%s); };",
				sig, base, sl.nextVar, sig, rvDecl, setter, sl.nextVar, sl.bit, rvVar,
			), true
		}
		idx := strings.TrimPrefix(lctx.signals[sig], "#")
		lctx.use("$f")
		lctx.use("$g")
		lctx.use("$s")
		lctx.use("$d")
		lctx.use("$onTrEnd")
		return fmt.Sprintf(
			"$.v[%s] = %s; const %s = (_n: any): void => { $s($, %s, _n); $onTrEnd(() => $s($, %s, %s)); };",
			idx, base, setter, idx, idx, base,
		), true

	case "useActionState":
		if len(h.Bindings) < 2 || len(h.Args) < 2 || h.Bindings[0] == "" || h.Bindings[1] == "" {
			return "", false
		}
		sig, formAction := h.Bindings[0], h.Bindings[1]
		pendingVar := ""
		if len(h.Bindings) >= 3 {
			pendingVar = h.Bindings[2]
		}
		actionFn := lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))
		init := lctx.rewriteExpr(strings.TrimSpace(h.Args[1]))
		if lctx.isBitMode() {
			lctx.use("$q")
			lctx.use("$trEnter")
			lctx.use("$trExit")
			bit := lctx.bit.slotByName[sig]
			var sl bitSlot
			for _, cand := range lctx.bit.slots {
				if cand.bit == bit {
					sl = cand
					break
				}
			}
			qVar := lctx.nextVar("aq")
			bVar := lctx.nextVar("ab")
			pendDecl, pendStart, pendEnd := "", "", ""
			if pendingVar != "" {
				pBit := lctx.bit.slotByName[pendingVar]
				var psl bitSlot
				for _, cand := range lctx.bit.slots {
					if cand.bit == pBit {
						psl = cand
						break
					}
				}
				pendDecl = fmt.Sprintf("let %s: boolean = false, %s: boolean = false; ", pendingVar, psl.nextVar)
				pendStart = fmt.Sprintf("%s = true; if (!_d) $q(_fl); _d |= %d; ", psl.nextVar, psl.bit)
				pendEnd = fmt.Sprintf("if (_d >= 0) { %s = false; if (!_d) $q(_fl); _d |= %d; } ", psl.nextVar, psl.bit)
			}
			return fmt.Sprintf(
				"let %s: any = %s, %s: any = %s; %sconst %s: Array<[any, () => void]> = []; let %s: boolean = false; const %s = (_arg: any): Promise<void> => new Promise<void>((_done) => { if (_d < 0) { _done(); return; } %s.push([_arg, _done]); if (%s) return; %s = true; %s$trEnter(); (async () => { try { while (%s.length > 0 && _d >= 0) { const [_p, _cb] = %s.shift()!; const _cur = (_d & %d) ? %s : %s; try { const _res = await (%s)(_cur, _p); if (_d >= 0) { %s = _res; if (!_d) $q(_fl); _d |= %d; } } finally { _cb(); } } } finally { %s = false; %s$trExit(); } })(); });",
				sig, init, sl.nextVar, sig, pendDecl, qVar, bVar, formAction, qVar, bVar, bVar, pendStart, qVar, qVar, sl.bit, sl.nextVar, sig, actionFn, sl.nextVar, sl.bit, bVar, pendEnd,
			), true
		}
		idx := strings.TrimPrefix(lctx.signals[sig], "#")
		lctx.use("$f")
		lctx.use("$g")
		lctx.use("$s")
		lctx.use("$d")
		lctx.use("$trEnter")
		lctx.use("$trExit")
		pendInit, pendStart, pendEnd := "", "", ""
		if pendingVar != "" {
			pIdx := strings.TrimPrefix(lctx.signals[pendingVar], "#")
			pendInit = fmt.Sprintf("$.v[%s] = false; ", pIdx)
			pendStart = fmt.Sprintf("$s($, %s, true); ", pIdx)
			pendEnd = fmt.Sprintf("$s($, %s, false); ", pIdx)
		}
		qVar := lctx.nextVar("aq")
		bVar := lctx.nextVar("ab")
		return fmt.Sprintf(
			"$.v[%s] = %s; %sconst %s: any[] = []; let %s: boolean = false; const %s = (_arg: any): void => { %s.push(_arg); if (%s) return; %s = true; %s$trEnter(); (async () => { try { while (%s.length > 0 && !$._disposed) { const _p = %s.shift(); $s($, %s, await (%s)($g($, %s), _p)); } } finally { %s = false; %s$trExit(); } })(); };",
			idx, init, pendInit, qVar, bVar, formAction, qVar, bVar, bVar, pendStart, qVar, qVar, idx, actionFn, idx, bVar, pendEnd,
		), true

	case "useRef":
		if len(h.Bindings) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		lctx.refs[h.Bindings[0]] = true
		init := "undefined"
		if len(h.Args) >= 1 && strings.TrimSpace(h.Args[0]) != "" {
			init = lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))
		}
		return fmt.Sprintf("const %s: { current: any } = { current: %s };", h.Bindings[0], init), true

	case "useMemo":
		if len(h.Args) < 1 {
			return "", false
		}
		isDestr := len(h.ObjBindings) > 0 || h.ObjRest != "" || len(h.Bindings) > 1
		if !isDestr && (len(h.Bindings) < 1 || h.Bindings[0] == "") {
			return "", false
		}
		var initExpr string
		if h.IsBlock {
			eff := tsshim.RewriteBodyIdentifiers(h.ArrowBody, lctx.rewriteSignalsForAST(), lctx.memos, lctx.propsMap, lctx.propName, nil, lctx.propKeys)
			initExpr = fmt.Sprintf("(() => {\n%s\n})()", eff)
		} else if h.ArrowBody != "" {
			initExpr = fmt.Sprintf("(%s)", lctx.rewriteExpr(strings.TrimSpace(h.ArrowBody)))
		} else {
			initExpr = fmt.Sprintf("(%s)()", lctx.rewriteExpr(strings.TrimSpace(h.Args[0])))
		}

		computeMemoDeps := func() (depState, depProp int, dynVar, dynExpr, dynDecl string) {
			if !h.HasDeps || h.HasDynamicDeps {
				if len(lctx.bit.slots) > 0 {
					depState = -1
				}
				if len(lctx.propBits) > 0 {
					depProp = -1
				}
				if h.HasDynamicDeps {
					lctx.use("$depsChanged")
					dynVar = lctx.nextVar("dd")
					dynExpr = lctx.rewriteExpr(strings.TrimSpace(h.DepText))
					dynDecl = fmt.Sprintf("let %s: any = (%s); ", dynVar, dynExpr)
				}
				return
			}
			for _, rawDep := range h.DepExprs {
				de := strings.TrimSpace(rawDep)
				if de == "" {
					continue
				}
				if b, isState := lctx.bit.slotByName[de]; isState && b != 0 {
					depState |= b
					if pm := lctx.propMemoMasks[de]; pm != 0 {
						depProp |= pm
					}
					continue
				}
				if mm, isMemo := lctx.bit.memoMasks[de]; isMemo && mm > 0 && lctx.propMemoMasks[de] == 0 {
					depState |= mm
					continue
				}
				if pb, isProp := lctx.propBits[de]; isProp && pb != 0 {
					depProp |= pb
					continue
				}
				if pm, isPropMemo := lctx.propMemoMasks[de]; isPropMemo && pm > 0 && lctx.bit.memoMasks[de] == 0 {
					depProp |= pm
					continue
				}
				sBit, pBit := lctx.ensureExprMemo(de)
				depState |= sBit
				depProp |= pBit
			}
			return
		}

		if isDestr && lctx.isBitMode() {
			if h.HasDeps && !h.HasDynamicDeps && len(h.DepExprs) == 0 {
				if len(h.ObjBindings) > 0 || h.ObjRest != "" {
					var flds []string
					for _, ob := range h.ObjBindings {
						f := ob.Key
						if ob.Local != ob.Key {
							f = ob.Key + ": " + ob.Local
						}
						if ob.Default != "" {
							f += " = " + lctx.rewriteExpr(ob.Default)
						}
						flds = append(flds, f)
					}
					if h.ObjRest != "" {
						flds = append(flds, "..."+h.ObjRest)
					}
					return fmt.Sprintf("const { %s }: any = %s;", strings.Join(flds, ", "), initExpr), true
				}
				return fmt.Sprintf("const [%s]: any = %s;", strings.Join(h.Bindings, ", "), initExpr), true
			}
			memVar := ""
			for _, cand := range lctx.bit.destrMemoNames {
				if !lctx.bit.usedMemoVars[cand] {
					memVar = cand
					if lctx.bit.usedMemoVars == nil {
						lctx.bit.usedMemoVars = map[string]bool{}
					}
					lctx.bit.usedMemoVars[cand] = true
					break
				}
			}
			depState, depProp, dynVar, dynExpr, dynDecl := computeMemoDeps()
			ownS := lctx.bit.slotByName[memVar]
			ownP := lctx.propMemoMasks[memVar]
			if depState == 0 {
				ownS = 0
			}
			if depProp == 0 {
				ownP = 0
			}
			if depState != 0 || depProp != 0 {
				lctx.bit.memos = append(lctx.bit.memos, bitMemo{
					name:        memVar,
					initExpr:    initExpr,
					depState:    depState,
					depProp:     depProp,
					ownState:    ownS,
					ownProp:     ownP,
					dynDepsVar:  dynVar,
					dynDepsExpr: dynExpr,
				})
			}
			var parts []string
			parts = append(parts, fmt.Sprintf("%slet %s: any = %s;", dynDecl, memVar, initExpr))
			emitField := func(local, access string) {
				if local == "" {
					return
				}
				fs := lctx.bit.slotByName[local]
				fp := lctx.propMemoMasks[local]
				if ownS == 0 {
					fs = 0
				}
				if ownP == 0 {
					fp = 0
				}
				if (fs != 0 || fp != 0) && !lctx.memos[local] {
					lctx.bit.memos = append(lctx.bit.memos, bitMemo{
						name:     local,
						initExpr: "(" + access + ")",
						depState: ownS,
						depProp:  ownP,
						ownState: fs,
						ownProp:  fp,
					})
					parts = append(parts, fmt.Sprintf("let %s: any = (%s);", local, access))
				} else {
					parts = append(parts, fmt.Sprintf("const %s = () => (%s);", local, access))
				}
			}
			for i, b := range h.Bindings {
				emitField(b, fmt.Sprintf("%s[%d]", memVar, i))
			}
			for _, ob := range h.ObjBindings {
				acc := fmt.Sprintf("%s.%s", memVar, ob.Key)
				if ob.Default != "" {
					acc = fmt.Sprintf("(%s ?? (%s))", acc, lctx.rewriteExpr(ob.Default))
				}
				emitField(ob.Local, acc)
			}
			if h.ObjRest != "" {
				var omit []string
				for i, ob := range h.ObjBindings {
					omit = append(omit, fmt.Sprintf("%s: _o%d", propKey(ob.Key), i))
				}
				restExpr := fmt.Sprintf("(() => { const { %s, ..._r } = %s || {}; return _r; })()", strings.Join(omit, ", "), memVar)
				if len(omit) == 0 {
					restExpr = fmt.Sprintf("({ ...(%s) })", memVar)
				}
				emitField(h.ObjRest, restExpr)
			}
			return strings.Join(parts, " "), true
		}

		name := h.Bindings[0]
		if lctx.isBitMode() && !lctx.memos[name] {
			// Constant `useMemo(fn, [])` -> plain `const` computed once on mount.
			if h.HasDeps && !h.HasDynamicDeps && len(h.DepExprs) == 0 {
				return fmt.Sprintf("const %s: any = %s;", name, initExpr), true
			}
			depState, depProp, dynVar, dynExpr, dynDecl := computeMemoDeps()
			ownS := lctx.bit.slotByName[name]
			ownP := lctx.propMemoMasks[name]
			if depState == 0 {
				ownS = 0
				delete(lctx.bit.slotByName, name)
			}
			if depProp == 0 {
				ownP = 0
				delete(lctx.propMemoMasks, name)
			}
			if depState != 0 || depProp != 0 {
				lctx.bit.memos = append(lctx.bit.memos, bitMemo{
					name:        name,
					initExpr:    initExpr,
					depState:    depState,
					depProp:     depProp,
					ownState:    ownS,
					ownProp:     ownP,
					dynDepsVar:  dynVar,
					dynDepsExpr: dynExpr,
				})
				return fmt.Sprintf("%slet %s: any = %s;", dynDecl, name, initExpr), true
			}
			return fmt.Sprintf("const %s: any = %s;", name, initExpr), true
		}

		// Legacy non-bitmask or >30-bit fallback getter
		if h.IsBlock {
			eff := tsshim.RewriteBodyIdentifiers(h.ArrowBody, lctx.rewriteSignalsForAST(), lctx.memos, lctx.propsMap, lctx.propName, nil, lctx.propKeys)
			return fmt.Sprintf("const %s = () => {\n%s\n};", name, eff), true
		}
		if h.ArrowBody != "" {
			expr := lctx.rewriteExpr(strings.TrimSpace(h.ArrowBody))
			if lctx.isBitMode() {
				deps := lctx.collectDeps(h.ArrowBody)
				lctx.bit.memoMasks[name] = lctx.depsBitmask(deps)
			}
			return fmt.Sprintf("const %s = () => (%s);", name, expr), true
		}
		return fmt.Sprintf("const %s = () => (%s)();", name, lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))), true

	case "useEffectEvent":
		if len(h.Bindings) < 1 || len(h.Args) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		return fmt.Sprintf("const %s = %s;", h.Bindings[0], lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))), true

	case "useCallback":
		if len(h.Bindings) < 1 || len(h.Args) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		name := h.Bindings[0]
		rawFn := strings.TrimSpace(h.Args[0])
		cbExpr := lctx.rewriteExpr(rawFn)
		// Snapshot any mutable state/prop/memo values captured by an arrow/function literal
		// so both `useCallback(fn, [])` and `useCallback(fn, [partial])` match React 19's
		// render-time closure snapshot semantics exactly.
		if h.FirstArgIsFunc {
			fnDeps := lctx.collectDeps(rawFn)
			var snapNames []string
			seenSnap := map[string]bool{}
			for _, d := range fnDeps {
				if isValidIdent(d) && d != lctx.propName && !seenSnap[d] {
					seenSnap[d] = true
					snapNames = append(snapNames, d)
				}
			}
			if len(lctx.propsMap) > 0 {
				propSym := make(map[string]string, len(lctx.propsMap))
				for pn := range lctx.propsMap {
					if isValidIdent(pn) && pn != "children" {
						propSym[pn] = "prop"
					}
				}
				for _, pn := range tsshim.CollectExprDeps(rawFn, propSym, nil) {
					if !seenSnap[pn] {
						seenSnap[pn] = true
						snapNames = append(snapNames, pn)
					}
				}
			}
			sort.Strings(snapNames)
			if len(snapNames) > 0 {
				var params, args []string
				for _, sn := range snapNames {
					params = append(params, sn+": any")
					args = append(args, lctx.rewriteExpr(sn))
				}
				cbExpr = fmt.Sprintf("((%s) => (%s))(%s)", strings.Join(params, ", "), rawFn, strings.Join(args, ", "))
			}
		}
		if !lctx.isBitMode() || (h.HasDeps && !h.HasDynamicDeps && len(h.DepExprs) == 0) {
			return fmt.Sprintf("const %s: any = %s;", name, cbExpr), true
		}
		depState := 0
		depProp := 0
		dynVar := ""
		dynExpr := ""
		dynDecl := ""
		if !h.HasDeps {
			depState = -1
			depProp = -1
		} else if h.HasDynamicDeps {
			depState = -1
			depProp = -1
			lctx.use("$depsChanged")
			dynVar = lctx.nextVar("cd")
			dynExpr = lctx.rewriteExpr(h.DepText)
			dynDecl = fmt.Sprintf("let %s: any = (%s); ", dynVar, dynExpr)
		} else {
			for _, rawDep := range h.DepExprs {
				de := strings.TrimSpace(rawDep)
				if de == "" {
					continue
				}
				if b, isState := lctx.bit.slotByName[de]; isState && b != 0 {
					depState |= b
					if pm := lctx.propMemoMasks[de]; pm != 0 {
						depProp |= pm
					}
					continue
				}
				if mm, isMemo := lctx.bit.memoMasks[de]; isMemo && mm > 0 && lctx.propMemoMasks[de] == 0 {
					depState |= mm
					continue
				}
				if pb, isProp := lctx.propBits[de]; isProp && pb != 0 {
					depProp |= pb
					continue
				}
				if pm, isPropMemo := lctx.propMemoMasks[de]; isPropMemo && pm > 0 && lctx.bit.memoMasks[de] == 0 {
					depProp |= pm
					continue
				}
				sBit, pBit := lctx.ensureExprMemo(de)
				depState |= sBit
				depProp |= pBit
			}
		}
		ownS := lctx.bit.slotByName[name]
		ownP := lctx.propMemoMasks[name]
		if depState == 0 {
			ownS = 0
			delete(lctx.bit.slotByName, name)
		}
		if depProp == 0 {
			ownP = 0
			delete(lctx.propMemoMasks, name)
		}
		if depState != 0 || depProp != 0 {
			lctx.bit.memos = append(lctx.bit.memos, bitMemo{
				name:        name,
				initExpr:    cbExpr,
				depState:    depState,
				depProp:     depProp,
				ownState:    ownS,
				ownProp:     ownP,
				dynDepsVar:  dynVar,
				dynDepsExpr: dynExpr,
			})
			return fmt.Sprintf("%slet %s: any = %s;", dynDecl, name, cbExpr), true
		}
		return fmt.Sprintf("const %s: any = %s;", name, cbExpr), true

	case "useImperativeHandle":
		if len(h.Args) < 2 {
			return "", false
		}
		lctx.use("$ref")
		rawRef := strings.TrimSpace(h.Args[0])
		refExpr := lctx.rewriteExpr(rawRef)
		var createExpr string
		if h.IsBlock {
			eff := tsshim.RewriteBodyIdentifiers(h.ArrowBody, lctx.rewriteSignalsForAST(), lctx.memos, lctx.propsMap, lctx.propName, nil, lctx.propKeys)
			createExpr = fmt.Sprintf("(() => {\n%s\n})()", eff)
		} else if h.ArrowBody != "" {
			createExpr = fmt.Sprintf("(%s)", lctx.rewriteExpr(strings.TrimSpace(h.ArrowBody)))
		} else {
			createExpr = fmt.Sprintf("(%s)()", lctx.rewriteExpr(strings.TrimSpace(h.Args[1])))
		}
		if lctx.isBitMode() {
			ihHolder := lctx.nextVar("ih")
			ihVal := lctx.nextVar("ihv")
			ihSet := lctx.nextVar("ihs")
			stateMask := 0
			propMask := 0
			dynDepsVar := ""
			dynDepsExpr := ""
			if !h.HasDeps {
				stateMask = -1
				propMask = -1
			} else if h.HasDynamicDeps {
				stateMask = -1
				propMask = -1
				lctx.use("$depsChanged")
				dynDepsVar = lctx.nextVar("ihd")
				dynDepsExpr = lctx.rewriteExpr(h.DepText)
			} else {
				for _, rawDep := range h.DepExprs {
					de := strings.TrimSpace(rawDep)
					if de == "" {
						continue
					}
					if b, isState := lctx.bit.slotByName[de]; isState && b != 0 {
						stateMask |= b
						if pm := lctx.propMemoMasks[de]; pm != 0 {
							propMask |= pm
						}
						continue
					}
					if mm, isMemo := lctx.bit.memoMasks[de]; isMemo && mm > 0 && lctx.propMemoMasks[de] == 0 {
						stateMask |= mm
						continue
					}
					if pb, isProp := lctx.propBits[de]; isProp && pb != 0 {
						propMask |= pb
						continue
					}
					if pm, isPropMemo := lctx.propMemoMasks[de]; isPropMemo && pm > 0 && lctx.bit.memoMasks[de] == 0 {
						propMask |= pm
						continue
					}
					sBit, pBit := lctx.ensureExprMemo(de)
					stateMask |= sBit
					propMask |= pBit
				}
			}
			refStateMask := lctx.depsBitmask(lctx.collectDeps(rawRef))
			refPropMask := lctx.propMaskForExpr(rawRef)
			var declBuf strings.Builder
			if dynDepsVar != "" {
				fmt.Fprintf(&declBuf, "let %s: any = (%s); ", dynDepsVar, dynDepsExpr)
			}
			fmt.Fprintf(&declBuf, "const %s: any = {}; let %s: any; const %s = (): void => { %s = %s; $ref(%s, %s, %s); };",
				ihHolder, ihVal, ihSet, ihVal, createExpr, ihHolder, refExpr, ihVal)
			lctx.bit.refDisposes = append(lctx.bit.refDisposes, fmt.Sprintf("$ref(%s, null);", ihHolder))
			lctx.bit.mountLayoutEffects = append(lctx.bit.mountLayoutEffects, bitMountEffect{
				decl: declBuf.String(),
				call: ihSet + "();",
			})
			if stateMask != 0 {
				if stateMask < 0 && dynDepsVar == "" {
					lctx.bit.domUpdates = append(lctx.bit.domUpdates, bitUpdate{mask: -1, fn: ihSet})
				} else if dynDepsVar != "" {
					ihChk := lctx.nextVar("ihc")
					lctx.bit.mountInsertionEffects = append(lctx.bit.mountInsertionEffects, bitMountEffect{
						decl: fmt.Sprintf("const %s = (): void => { const _dn = (%s); if ($depsChanged(%s, _dn)) { %s = _dn; %s(); } };", ihChk, dynDepsExpr, dynDepsVar, dynDepsVar, ihSet),
						call: "",
					})
					lctx.bit.domUpdates = append(lctx.bit.domUpdates, bitUpdate{mask: -1, fn: ihChk})
				} else {
					lctx.bit.domUpdates = append(lctx.bit.domUpdates, bitUpdate{mask: stateMask, fn: ihSet})
				}
			}
			if propMask != 0 {
				if propMask < 0 && dynDepsVar == "" {
					lctx.propUpdates = append(lctx.propUpdates, bitUpdate{mask: -1, fn: ihSet})
				} else if dynDepsVar != "" {
					ihChk := lctx.nextVar("ihcp")
					lctx.bit.mountInsertionEffects = append(lctx.bit.mountInsertionEffects, bitMountEffect{
						decl: fmt.Sprintf("const %s = (): void => { const _dn = (%s); if ($depsChanged(%s, _dn)) { %s = _dn; %s(); } };", ihChk, dynDepsExpr, dynDepsVar, dynDepsVar, ihSet),
						call: "",
					})
					lctx.propUpdates = append(lctx.propUpdates, bitUpdate{mask: -1, fn: ihChk})
				} else {
					lctx.propUpdates = append(lctx.propUpdates, bitUpdate{mask: propMask, fn: ihSet})
				}
			}
			// If `ref` itself changes without deps changing, re-attach the cached handle to the new ref.
			if (refStateMask != 0 && (stateMask >= 0 && (refStateMask & ^stateMask) != 0)) || (refPropMask != 0 && (propMask >= 0 && (refPropMask & ^propMask) != 0)) {
				ihRe := lctx.nextVar("ihr")
				lctx.bit.mountInsertionEffects = append(lctx.bit.mountInsertionEffects, bitMountEffect{
					decl: fmt.Sprintf("const %s = (): void => { $ref(%s, %s, %s); };", ihRe, ihHolder, refExpr, ihVal),
					call: "",
				})
				if refStateMask != 0 && stateMask >= 0 && (refStateMask & ^stateMask) != 0 {
					lctx.bit.domUpdates = append(lctx.bit.domUpdates, bitUpdate{mask: refStateMask & ^stateMask, fn: ihRe})
				}
				if refPropMask != 0 && propMask >= 0 && (refPropMask & ^propMask) != 0 {
					lctx.propUpdates = append(lctx.propUpdates, bitUpdate{mask: refPropMask & ^propMask, fn: ihRe})
				}
			}
			return "", true
		}
		return fmt.Sprintf("{ const _ih: any = {}; $ref(_ih, %s, %s); }", refExpr, createExpr), true

	case "useEffect", "useLayoutEffect", "useInsertionEffect":
		isInsertion := h.Hook == "useInsertionEffect"
		isLayout := h.Hook == "useLayoutEffect"
		if len(h.Args) < 1 {
			return "", false
		}
		var effBody string
		var snapshotDecls []string
		hasReturn := h.HasReturn
		if h.IsBlock {
			rawBody := h.ArrowBody
			if lctx.isBitMode() && hasReturn {
				mutableVars := make(map[string]bool, len(lctx.bit.slotByName)+len(lctx.propsMap))
				for k := range lctx.bit.slotByName {
					mutableVars[k] = true
				}
				for k := range lctx.propsMap {
					if k != "children" {
						mutableVars[k] = true
					}
				}
				var captured []string
				rawBody, captured = tsshim.SnapshotEffectCleanup(rawBody, mutableVars)
				for _, name := range captured {
					snapshotDecls = append(snapshotDecls, fmt.Sprintf("const _s_%s = (%s);", name, lctx.rewriteExpr(name)))
				}
			}
			effBody = tsshim.RewriteBodyIdentifiers(rawBody, lctx.rewriteSignalsForAST(), lctx.memos, lctx.propsMap, lctx.propName, nil, lctx.propKeys)
		} else if h.ArrowBody != "" {
			effBody = fmt.Sprintf("return (%s);", lctx.rewriteExpr(h.ArrowBody))
			hasReturn = true
		} else {
			effBody = fmt.Sprintf("return (%s)();", lctx.rewriteExpr(strings.TrimSpace(h.Args[0])))
			hasReturn = true
		}

		bodyDeps := lctx.collectDeps(h.ArrowBody)
		if h.HasDeps && lctx.diags != nil {
			declared := make(map[string]bool, len(h.DepNames))
			for _, name := range h.DepNames {
				declared[name] = true
			}
			for _, d := range bodyDeps {
				if !declared[d] && !strings.HasPrefix(d, "_ctx$") {
					*lctx.diags = append(*lctx.diags, diagWarn("NN-W001", lctx.file, 0, "useEffect references signal %q not listed in dependency array", d))
				}
			}
		}

		if lctx.isBitMode() {
			efVar := lctx.nextVar("ef")
			clVar := ""
			if hasReturn {
				clVar = efVar + "_c"
			}
			stateMask := 0
			propMask := 0
			dynDepsVar := ""
			dynDepsExpr := ""
			if !h.HasDeps || h.HasDynamicDeps {
				stateMask = -1
				propMask = -1
				if h.HasDynamicDeps {
					lctx.use("$depsChanged")
					dynDepsVar = lctx.nextVar("dd")
					dynDepsExpr = lctx.rewriteExpr(strings.TrimSpace(h.DepText))
				}
			} else {
				for _, rawDep := range h.DepExprs {
					de := strings.TrimSpace(rawDep)
					if de == "" {
						continue
					}
					if b, isState := lctx.bit.slotByName[de]; isState && b != 0 {
						stateMask |= b
						if pm := lctx.propMemoMasks[de]; pm != 0 {
							propMask |= pm
						}
						continue
					}
					if mm, isMemo := lctx.bit.memoMasks[de]; isMemo && mm > 0 && lctx.propMemoMasks[de] == 0 {
						stateMask |= mm
						continue
					}
					if pb, isProp := lctx.propBits[de]; isProp && pb != 0 {
						propMask |= pb
						continue
					}
					if pm, isPropMemo := lctx.propMemoMasks[de]; isPropMemo && pm > 0 && lctx.bit.memoMasks[de] == 0 {
						propMask |= pm
						continue
					}
					// Expression or mixed dependency (e.g. `profile.id`, `count > 0`):
					// unify onto Phase 1.5 cached `bitMemo` so DOM, child push & effects share one bit!
					sBit, pBit := lctx.ensureExprMemo(de)
					stateMask |= sBit
					propMask |= pBit
				}
			}
			if !isInsertion && !isLayout && (propMask != 0 || stateMask != 0) {
				lctx.use("$qp")
			}

			var declBuf strings.Builder
			if dynDepsVar != "" {
				fmt.Fprintf(&declBuf, "let %s: any = (%s); ", dynDepsVar, dynDepsExpr)
			}
			snapPrefix := ""
			if len(snapshotDecls) > 0 {
				snapPrefix = strings.Join(snapshotDecls, " ") + " "
			}
			mountCall := efVar + "();"
			if hasReturn {
				fmt.Fprintf(&declBuf, "let %s: any; const %s = (): any => { %s\n%s\n};",
					clVar, efVar, snapPrefix, effBody)
				mountCall = fmt.Sprintf("%s = %s();", clVar, efVar)
				dispStmt := fmt.Sprintf("if (typeof %s === 'function') { try { %s(); } catch {} %s = null; }", clVar, clVar, clVar)
				if isLayout {
					lctx.bit.layoutDisposes = append(lctx.bit.layoutDisposes, dispStmt)
				} else {
					lctx.bit.disposes = append(lctx.bit.disposes, dispStmt)
				}
			} else {
				fmt.Fprintf(&declBuf, "const %s = (): void => {\n%s\n};", efVar, effBody)
			}
			if isInsertion {
				lctx.bit.mountInsertionEffects = append(lctx.bit.mountInsertionEffects, bitMountEffect{
					decl:  declBuf.String(),
					call:  mountCall,
					clVar: clVar,
				})
				if stateMask != 0 || propMask != 0 {
					lctx.bit.insertionEffects = append(lctx.bit.insertionEffects, bitEffect{
						stateMask:   stateMask,
						propMask:    propMask,
						fn:          efVar,
						clVar:       clVar,
						dynDepsVar:  dynDepsVar,
						dynDepsExpr: dynDepsExpr,
					})
				}
			} else if isLayout {
				lctx.bit.mountLayoutEffects = append(lctx.bit.mountLayoutEffects, bitMountEffect{
					decl:  declBuf.String(),
					call:  mountCall,
					clVar: clVar,
				})
				if stateMask != 0 || propMask != 0 {
					lctx.bit.layoutEffects = append(lctx.bit.layoutEffects, bitEffect{
						stateMask:   stateMask,
						propMask:    propMask,
						fn:          efVar,
						clVar:       clVar,
						dynDepsVar:  dynDepsVar,
						dynDepsExpr: dynDepsExpr,
					})
				}
			} else {
				lctx.bit.mountEffects = append(lctx.bit.mountEffects, bitMountEffect{
					decl:  declBuf.String(),
					call:  mountCall,
					clVar: clVar,
				})
				if stateMask != 0 || propMask != 0 {
					lctx.bit.effects = append(lctx.bit.effects, bitEffect{
						stateMask:   stateMask,
						propMask:    propMask,
						fn:          efVar,
						clVar:       clVar,
						dynDepsVar:  dynDepsVar,
						dynDepsExpr: dynDepsExpr,
					})
				}
			}
			return "", true
		}

		subDeps := bodyDeps
		if h.HasDeps {
			subDeps = nil
			for _, name := range h.DepNames {
				if _, isSig := lctx.signals[name]; isSig {
					subDeps = append(subDeps, name)
				} else if lctx.memos[name] {
					subDeps = append(subDeps, name)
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
	rwSigs := lctx.rewriteSignalsForAST()
	kwStart, _, _, exprText, ok := tsshim.FindBodyReturn(body)
	if !ok {
		if lctx.isBitMode() {
			frameDecl = "let _d: number = 0; let _fl: () => void = () => {};\n"
		} else if lctx.usesFrame != nil && *lctx.usesFrame {
			lctx.use("$f")
			frameDecl = "const $: any = $f();\n"
		}
		return frameDecl + tsshim.RewriteBodyIdentifiers(body, rwSigs, lctx.memos, lctx.propsMap, lctx.propName, skipDecls, lctx.propKeys)
	}
	node, _, ok := parseJSX(exprText)
	rootVar := ""
	rootReturnExpr := ""
	if !ok {
		trimmedRet := strings.TrimSpace(exprText)
		isHeadless := trimmedRet == "null" || trimmedRet == "false" || trimmedRet == "undefined"
		hasBitWork := lctx.isBitMode() && (len(lctx.bit.mountInsertionEffects) > 0 || len(lctx.bit.mountLayoutEffects) > 0 || len(lctx.bit.mountEffects) > 0 || len(lctx.bit.slots) > 0 || len(lctx.bit.disposes) > 0 || len(lctx.bit.layoutDisposes) > 0 || len(lctx.bit.refDisposes) > 0 || len(lctx.propUpdates) > 0 || lctx.bit.hasPropEffects() || lctx.bit.hasPropLayoutEffects() || lctx.bit.hasPropInsertionEffects() || lctx.bit.hasPropMemos())
		if isHeadless && hasBitWork {
			rootVar = lctx.nextVar("e")
			lctx.bindings = append(lctx.bindings, fmt.Sprintf("const %s: any = document.createComment('');", rootVar))
		} else if aVar, curVar, okCond := lctx.emitRootConditional(trimmedRet); okCond {
			rootVar = aVar
			rootReturnExpr = fmt.Sprintf("[...%s, %s]", curVar, aVar)
		} else {
			if lctx.isBitMode() {
				frameDecl = "let _d: number = 0; let _fl: () => void = () => {};\n"
			} else if lctx.usesFrame != nil && *lctx.usesFrame {
				lctx.use("$f")
				frameDecl = "const $: any = $f();\n"
			}
			return frameDecl + tsshim.RewriteBodyIdentifiers(body, rwSigs, lctx.memos, lctx.propsMap, lctx.propName, skipDecls, lctx.propKeys)
		}
	} else {
		rootVar = lctx.emitRoot(node)
	}
	if rootReturnExpr == "" {
		rootReturnExpr = rootVar
	}
	if lctx.isBitMode() {
		if len(lctx.bit.slots) > 0 {
			frameDecl = "let _d: number = 0; let _fl!: () => void;\n"
		} else {
			frameDecl = "let _d: number = 0;\n"
		}
		if lctx.bit.hasDynSubs {
			frameDecl += "const _ds: Array<[number, (_c?: number) => void]> = [];\n"
		}
		if lctx.bit.hasStateLayoutEffects() {
			lctx.use("$ql")
			frameDecl += "let _el: number = 0;\n"
		}
		if lctx.bit.hasStateEffects() {
			frameDecl += "let _es: number = 0;\n"
		}
		if lctx.bit.hasPropEffects() {
			frameDecl += "let _ep: number = 0;\n"
		}
	} else if lctx.usesFrame != nil && *lctx.usesFrame {
		lctx.use("$f")
		frameDecl = "const $: any = $f();\n"
	}
	var setupParts []string
	if lctx.propDecls != nil && len(*lctx.propDecls) > 0 {
		setupParts = append(setupParts, *lctx.propDecls...)
	}
	setupParts = append(setupParts, lctx.bindings...)
	if lctx.isBitMode() {
		for _, bm := range lctx.bit.memos {
			if bm.isImplicit {
				setupParts = append(setupParts, fmt.Sprintf("let %s: any = %s;", bm.name, bm.initExpr))
			}
		}
		for _, me := range lctx.bit.mountInsertionEffects {
			setupParts = append(setupParts, me.decl)
		}
		for _, me := range lctx.bit.mountLayoutEffects {
			setupParts = append(setupParts, me.decl)
		}
		for _, me := range lctx.bit.mountEffects {
			// Hoist effect declarations above `_fl` / `_fle` so they can call `_ef$N()` cleanly.
			setupParts = append(setupParts, me.decl)
		}
		if lctx.bit.hasStateLayoutEffects() {
			setupParts = append(setupParts, lctx.bit.emitStateLayoutEffectsFlushFn())
		}
		if lctx.bit.hasStateEffects() {
			setupParts = append(setupParts, lctx.bit.emitStateEffectsFlushFn())
		}
		if lctx.bit.hasPropEffects() {
			setupParts = append(setupParts, lctx.bit.emitPropEffectsFlushFn())
		}
		if len(lctx.bit.slots) > 0 {
			setupParts = append(setupParts, lctx.bit.emitFlushFn())
		}
	}
	hasPropEff := lctx.isBitMode() && lctx.bit.hasPropEffects()
	hasPropLay := lctx.isBitMode() && lctx.bit.hasPropLayoutEffects()
	hasPropIns := lctx.isBitMode() && lctx.bit.hasPropInsertionEffects()
	hasPropMemo := lctx.isBitMode() && lctx.bit.hasPropMemos()
	if len(lctx.propUpdates) > 0 || hasPropEff || hasPropLay || hasPropIns || hasPropMemo {
		var propCases []string
		if hasPropMemo {
			var pmBuf strings.Builder
			emitMemoPhase(&pmBuf, lctx.bit.memos, "_m", true)
			propCases = append(propCases, strings.TrimSpace(pmBuf.String()))
		}
		if hasPropIns {
			var insBuf strings.Builder
			emitEffectPhase(&insBuf, lctx.bit.insertionEffects, "_m", true)
			if insBuf.Len() > 0 {
				propCases = append(propCases, strings.TrimSpace(insBuf.String()))
			}
		}
		for _, pu := range lctx.propUpdates {
			if pu.body != "" {
				if pu.mask < 0 {
					propCases = append(propCases, fmt.Sprintf("if (_m) { %s }", pu.body))
				} else {
					propCases = append(propCases, fmt.Sprintf("if (_m & %d) { %s }", pu.mask, pu.body))
				}
			} else if pu.mask < 0 {
				propCases = append(propCases, fmt.Sprintf("if (_m) %s();", pu.fn))
			} else {
				propCases = append(propCases, fmt.Sprintf("if (_m & %d) %s();", pu.mask, pu.fn))
			}
		}
		if hasPropLay {
			var layBuf strings.Builder
			emitEffectPhase(&layBuf, lctx.bit.layoutEffects, "_m", true)
			if layBuf.Len() > 0 {
				propCases = append(propCases, strings.TrimSpace(layBuf.String()))
			}
		}
		if hasPropEff {
			uMask, allProps := lctx.bit.propEffectsUnionMask()
			if allProps {
				propCases = append(propCases, "if (_m) { if (!_ep) $qp(_fle); _ep |= _m; }")
			} else if uMask > 0 {
				propCases = append(propCases, fmt.Sprintf("if (_m & %d) { if (!_ep) $qp(_fle); _ep |= _m; }", uMask))
			}
		}
		setupParts = append(setupParts, fmt.Sprintf("%s.$u = (_m: number): void => { %s };", rootVar, strings.Join(propCases, " ")))
	}
	if lctx.isBitMode() {
		if len(lctx.bit.layoutDisposes) > 0 {
			setupParts = append(setupParts, fmt.Sprintf("%s.__nnLayoutDispose = (): void => { %s };", rootVar, strings.Join(lctx.bit.layoutDisposes, " ")))
		}
		dispBody := "_d = -1;"
		if lctx.bit.hasDynSubs {
			dispBody += " _ds.length = 0;"
		}
		if len(lctx.bit.refDisposes) > 0 {
			dispBody += " " + strings.Join(lctx.bit.refDisposes, " ")
		}
		if len(lctx.bit.disposes) > 0 {
			dispBody += " " + strings.Join(lctx.bit.disposes, " ")
		}
		setupParts = append(setupParts, fmt.Sprintf("%s.__nnDispose = (): void => { %s };", rootVar, dispBody))
		var effCalls, insCalls, layCalls []string
		for _, me := range lctx.bit.mountEffects {
			if me.call != "" {
				effCalls = append(effCalls, me.call)
			}
		}
		for _, me := range lctx.bit.mountInsertionEffects {
			if me.call != "" {
				insCalls = append(insCalls, me.call)
			}
		}
		for _, me := range lctx.bit.mountLayoutEffects {
			if me.call != "" {
				layCalls = append(layCalls, me.call)
			}
		}
		hasAnyLifecycle := len(effCalls) > 0 || len(insCalls) > 0 || len(layCalls) > 0
		if hasAnyLifecycle {
			lctx.use("$actHidden")
			var suspParts []string
			seenCl := map[string]bool{}
			addSuspCl := func(cv string) {
				if cv != "" && !seenCl[cv] {
					seenCl[cv] = true
					suspParts = append(suspParts, fmt.Sprintf("if (typeof %s === 'function') { try { %s(); } catch {} %s = null; }", cv, cv, cv))
				}
			}
			for _, me := range lctx.bit.mountLayoutEffects {
				addSuspCl(me.clVar)
			}
			for _, ef := range lctx.bit.layoutEffects {
				addSuspCl(ef.clVar)
			}
			for _, me := range lctx.bit.mountEffects {
				addSuspCl(me.clVar)
			}
			for _, ef := range lctx.bit.effects {
				addSuspCl(ef.clVar)
			}
			for _, me := range lctx.bit.mountInsertionEffects {
				addSuspCl(me.clVar)
			}
			for _, ef := range lctx.bit.insertionEffects {
				addSuspCl(ef.clVar)
			}
			if lctx.bit.hasStateEffects() {
				suspParts = append(suspParts, "_es = 0;")
			}
			if lctx.bit.hasPropEffects() {
				suspParts = append(suspParts, "_ep = 0;")
			}
			if len(suspParts) > 0 {
				setupParts = append(setupParts, fmt.Sprintf("%s.__nnSuspend = (): void => { %s };", rootVar, strings.Join(suspParts, " ")))
			}
			var resParts []string
			if len(insCalls) > 0 {
				resParts = append(resParts, strings.Join(insCalls, " "))
			}
			if len(layCalls) > 0 {
				lctx.use("$flSync")
				resParts = append(resParts, strings.Join(layCalls, " ")+" $flSync();")
			}
			if len(effCalls) > 0 {
				lctx.use("$qp")
				clearEs := ""
				if lctx.bit.hasStateEffects() {
					clearEs = "_es = 0; "
				}
				resParts = append(resParts, fmt.Sprintf("$qp(() => { if (_d >= 0) { %s%s } });", clearEs, strings.Join(effCalls, " ")))
			}
			if len(resParts) > 0 {
				setupParts = append(setupParts, fmt.Sprintf("%s.__nnResume = (): void => { if (_d < 0) return; %s };", rootVar, strings.Join(resParts, " ")))
			}
		}
		if len(effCalls) > 0 {
			lctx.use("$qp")
			clearEs := ""
			if lctx.bit.hasStateEffects() {
				clearEs = "_es = 0; "
			}
			setupParts = append(setupParts, fmt.Sprintf("if (!$actHidden()) $qp(() => { if (_d >= 0) { %s%s } });", clearEs, strings.Join(effCalls, " ")))
		}
		if len(insCalls) > 0 {
			setupParts = append(setupParts, fmt.Sprintf("if (_d >= 0 && !$actHidden()) { %s }", strings.Join(insCalls, " ")))
		}
		if len(layCalls) > 0 {
			lctx.use("$flSync")
			setupParts = append(setupParts, fmt.Sprintf("if (_d >= 0 && !$actHidden()) { %s $flSync(); }", strings.Join(layCalls, " ")))
		}
	} else if len(lctx.effects) > 0 {
		setupParts = append(setupParts, fmt.Sprintf("queueMicrotask(() => { if (!$._disposed) { %s } });", strings.Join(lctx.effects, "\n  ")))
	}
	setup := strings.Join(setupParts, "\n  ")

	// Rewrite signal/memo/prop identifier reads across the ENTIRE prefix using the official
	// TypeScript/tsc AST — zero line splitting, zero heuristics, 100% scope-aware.
	prefix := tsshim.RewriteBodyIdentifiers(body[:kwStart], rwSigs, lctx.memos, lctx.propsMap, lctx.propName, skipDecls, lctx.propKeys)

	return fmt.Sprintf("%s%s\n  %s\n  return %s;\n", frameDecl, prefix, setup, rootReturnExpr)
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
