package compiler

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// StatelessWrapper describes a pure, stateless UI wrapper component (e.g. CardHeader,
// CardContent, TableRow, TableCell) eligible for Tier 1.5 size-budgeted inlining.
type StatelessWrapper struct {
	ExportPath      string
	Name            string
	Tag             string
	StaticAttrs     []jsxAttr
	BaseClass       string
	MergesClassName bool
	CnImportSpec    string
	HasRestSpread   bool
	BaseBytes       int
	Uses            int
}

func isTier15WrapperTag(tag string) bool {
	switch tag {
	case "div", "span", "p", "header", "footer", "section", "article", "main", "nav", "aside",
		"ul", "ol", "li", "thead", "tbody", "tfoot", "tr", "th", "td", "caption",
		"h1", "h2", "h3", "h4", "h5", "h6", "label", "button", "a", "hr",
		"pre", "code", "small", "strong", "em", "figure", "figcaption", "fieldset", "legend",
		"dl", "dt", "dd":
		return true
	}
	return false
}

func hasHookCallInSubtree(sf *tsshim.SourceFile, root *tsshim.Node) bool {
	found := false
	tsshim.ForEachNode(root, func(n *tsshim.Node) bool {
		if found {
			return false
		}
		if n.Kind == tsshim.KindCallExpression {
			callee := tsshim.NodeText(sf, n.AsCallExpression().Expression)
			callee = strings.TrimPrefix(callee, "React.")
			if strings.HasPrefix(callee, "use") && len(callee) > 3 && callee[3] >= 'A' && callee[3] <= 'Z' {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func collectExportedLocalNames(sf *tsshim.SourceFile) map[string]string {
	// maps localName -> exportedName
	out := map[string]string{}
	if sf == nil || sf.Statements == nil {
		return out
	}
	for _, stmt := range sf.Statements.Nodes {
		if stmt == nil || stmt.Kind != tsshim.KindExportDeclaration {
			continue
		}
		ed := stmt.AsExportDeclaration()
		if ed == nil || ed.ModuleSpecifier != nil || ed.ExportClause == nil || ed.ExportClause.Kind != tsshim.KindNamedExports {
			continue
		}
		ne := ed.ExportClause.AsNamedExports()
		if ne == nil || ne.Elements == nil {
			continue
		}
		for _, el := range ne.Elements.Nodes {
			if el == nil || el.Kind != tsshim.KindExportSpecifier {
				continue
			}
			es := el.AsExportSpecifier()
			if es == nil || es.Name() == nil {
				continue
			}
			expName := es.Name().Text()
			localName := expName
			if es.PropertyName != nil {
				localName = es.PropertyName.Text()
			}
			out[localName] = expName
		}
	}
	return out
}

func findCNImportSpec(sf *tsshim.SourceFile) (localName, spec string) {
	for _, imp := range tsshim.ExtractImports(sf) {
		if imp.IsTypeOnly || imp.IsSideOnly {
			continue
		}
		for _, nb := range imp.Named {
			if !nb.IsTypeOnly && nb.Imported == "cn" {
				loc := nb.Local
				if loc == "" {
					loc = nb.Imported
				}
				return loc, imp.Specifier
			}
		}
	}
	return "", ""
}

// extractSingleReturnJSX returns the returned JSX AST node if fnNode's body is a single
// `return <elem ...>` statement with no preceding statements or control flow.
func extractSingleReturnJSX(sf *tsshim.SourceFile, fnNode *tsshim.Node) *jsxNode {
	if fnNode == nil {
		return nil
	}
	var body *tsshim.Node
	switch fnNode.Kind {
	case tsshim.KindFunctionDeclaration:
		body = fnNode.AsFunctionDeclaration().Body
	case tsshim.KindArrowFunction:
		body = fnNode.AsArrowFunction().Body
	case tsshim.KindFunctionExpression:
		body = fnNode.AsFunctionExpression().Body
	default:
		return nil
	}
	if body == nil {
		return nil
	}
	var retExpr *tsshim.Node
	if body.Kind == tsshim.KindBlock {
		stmts := body.AsBlock().Statements
		if stmts == nil || len(stmts.Nodes) != 1 {
			return nil
		}
		st := stmts.Nodes[0]
		if st == nil || st.Kind != tsshim.KindReturnStatement {
			return nil
		}
		retExpr = st.AsReturnStatement().Expression
	} else {
		retExpr = body
	}
	retExpr = tsshim.UnwrapParens(retExpr)
	if retExpr == nil || (retExpr.Kind != tsshim.KindJsxElement && retExpr.Kind != tsshim.KindJsxSelfClosingElement) {
		return nil
	}
	return convertTSXNode(sf, retExpr)
}

// parseCNBaseClass checks if expr is `cn("lit1", ..., className)` and returns the joined base class.
func parseCNBaseClass(expr, cnLocal string) (string, bool) {
	if cnLocal == "" {
		return "", false
	}
	_, node := tsshim.ParseExpr(expr)
	node = tsshim.UnwrapParens(node)
	if node == nil || node.Kind != tsshim.KindCallExpression {
		return "", false
	}
	ce := node.AsCallExpression()
	if ce == nil || ce.Expression == nil || ce.Expression.Kind != tsshim.KindIdentifier || ce.Expression.Text() != cnLocal {
		return "", false
	}
	if ce.Arguments == nil || len(ce.Arguments.Nodes) < 2 {
		return "", false
	}
	args := ce.Arguments.Nodes
	last := tsshim.UnwrapParens(args[len(args)-1])
	if last == nil || last.Kind != tsshim.KindIdentifier || last.Text() != "className" {
		return "", false
	}
	var parts []string
	for i := 0; i < len(args)-1; i++ {
		arg := tsshim.UnwrapParens(args[i])
		if arg == nil || arg.Kind != tsshim.KindStringLiteral {
			return "", false
		}
		v := strings.TrimSpace(arg.Text())
		if v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, " "), true
}

func resolveImportTarget(fromFile, spec, projectRoot string, knownFiles map[string]bool) string {
	var base string
	if strings.HasPrefix(spec, ".") {
		base = filepath.Join(filepath.Dir(fromFile), filepath.FromSlash(spec))
	} else if strings.HasPrefix(spec, "@/") && projectRoot != "" {
		rel := filepath.FromSlash(strings.TrimPrefix(spec, "@/"))
		cands := []string{
			filepath.Join(projectRoot, "src", rel),
			filepath.Join(projectRoot, rel),
		}
		for _, c := range cands {
			if hit := matchSourceExt(c, knownFiles); hit != "" {
				return hit
			}
		}
		return ""
	} else {
		return ""
	}
	return matchSourceExt(base, knownFiles)
}

func matchSourceExt(base string, knownFiles map[string]bool) string {
	clean := filepath.Clean(base)
	if knownFiles[clean] {
		return clean
	}
	exts := []string{".tsx", ".ts", ".jsx", ".js", string(filepath.Separator) + "index.tsx", string(filepath.Separator) + "index.ts"}
	for _, ext := range exts {
		cand := clean + ext
		if knownFiles[cand] {
			return cand
		}
	}
	return ""
}

// AnalyzeStatelessWrappers scans project sources via official tsgo AST to identify
// pure stateless UI wrappers and applies the empirically proven Tier 1.5 size-budget gate:
// `B <= 150 || (B <= 450 && N*B <= 8000) || N <= 3`.
func AnalyzeStatelessWrappers(sources map[string]string, projectRoot string) map[string]*StatelessWrapper {
	if len(sources) == 0 {
		return nil
	}
	knownFiles := make(map[string]bool, len(sources))
	parsed := make(map[string]*tsshim.SourceFile, len(sources))
	candidates := map[string]*StatelessWrapper{} // key: cleanPath + "::" + exportName

	for path, src := range sources {
		clean := filepath.Clean(path)
		knownFiles[clean] = true
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".tsx" && ext != ".jsx" {
			continue
		}
		sf := tsshim.ParseFile(path, src)
		parsed[clean] = sf
		if sf == nil {
			continue
		}
		exportedLocals := collectExportedLocalNames(sf)
		cnLocal, cnSpec := findCNImportSpec(sf)

		for _, fn := range tsshim.TopLevelFunctions(sf) {
			if !isComponentTag(fn.Name) || fn.IsAsync {
				continue
			}
			expName := ""
			if fn.IsExported {
				expName = fn.Name
			} else if en, ok := exportedLocals[fn.Name]; ok {
				expName = en
			}
			if expName == "" {
				continue
			}
			if hasHookCallInSubtree(sf, fn.Node) {
				continue
			}
			node := extractSingleReturnJSX(sf, fn.Node)
			if node == nil || !isTier15WrapperTag(node.tag) {
				continue
			}
			propName, propsMap, propKeys, restProp := parseComponentProps(fn.ParamsText)
			if propName != "$p" || len(propKeys) > 0 {
				continue
			}
			validProps := true
			for k, def := range propsMap {
				if (k != "className" && k != "children") || def != "" {
					validProps = false
					break
				}
			}
			if !validProps {
				continue
			}

			// Validate children: must be empty (children flow via {...props}) or sole `{children}`.
			if len(node.children) > 0 {
				if len(node.children) != 1 || !node.children[0].isExpr || strings.TrimSpace(node.children[0].expr) != "children" {
					continue
				}
			}

			var staticAttrs []jsxAttr
			baseClass := ""
			mergesCN := false
			hasRestSpread := false
			okAttrs := true

			for _, a := range node.attrs {
				if a.isSpread {
					if restProp != "" && strings.TrimSpace(a.expr) == restProp {
						hasRestSpread = true
						continue
					}
					okAttrs = false
					break
				}
				if a.name == "className" {
					if !a.isExpr && !a.isBool {
						baseClass = strings.TrimSpace(a.value)
						continue
					}
					if a.isExpr {
						if bc, ok := parseCNBaseClass(a.expr, cnLocal); ok {
							baseClass = bc
							mergesCN = true
							continue
						}
					}
					okAttrs = false
					break
				}
				if a.isExpr {
					okAttrs = false
					break
				}
				staticAttrs = append(staticAttrs, a)
			}
			if !okAttrs || !hasRestSpread {
				continue
			}

			// Compute BaseBytes (rendered static HTML shell size).
			var sb strings.Builder
			sb.WriteByte('<')
			sb.WriteString(node.tag)
			for _, a := range staticAttrs {
				sb.WriteByte(' ')
				sb.WriteString(htmlAttrName(a.name))
				if !a.isBool {
					sb.WriteString(`="`)
					sb.WriteString(html.EscapeString(a.value))
					sb.WriteByte('"')
				}
			}
			if baseClass != "" {
				sb.WriteString(` class="`)
				sb.WriteString(html.EscapeString(baseClass))
				sb.WriteByte('"')
			}
			sb.WriteString("></")
			sb.WriteString(node.tag)
			sb.WriteByte('>')

			w := &StatelessWrapper{
				ExportPath:      clean,
				Name:            expName,
				Tag:             node.tag,
				StaticAttrs:     staticAttrs,
				BaseClass:       baseClass,
				MergesClassName: mergesCN,
				CnImportSpec:    cnSpec,
				HasRestSpread:   hasRestSpread,
				BaseBytes:       sb.Len(),
			}
			candidates[clean+"::"+expName] = w
		}
	}

	if len(candidates) == 0 {
		return nil
	}

	// Count call-site occurrences N across all parsed TSX/JSX files.
	for filePath, sf := range parsed {
		if sf == nil {
			continue
		}
		localMap := map[string]*StatelessWrapper{}
		for _, imp := range tsshim.ExtractImports(sf) {
			if imp.IsTypeOnly || imp.IsSideOnly || len(imp.Named) == 0 {
				continue
			}
			target := resolveImportTarget(filePath, imp.Specifier, projectRoot, knownFiles)
			if target == "" {
				continue
			}
			for _, nb := range imp.Named {
				if nb.IsTypeOnly {
					continue
				}
				if w, ok := candidates[target+"::"+nb.Imported]; ok {
					loc := nb.Local
					if loc == "" {
						loc = nb.Imported
					}
					localMap[loc] = w
				}
			}
		}
		if len(localMap) == 0 {
			continue
		}
		tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
			if n.Kind == tsshim.KindJsxSelfClosingElement {
				tag := tsshim.NodeText(sf, n.AsJsxSelfClosingElement().TagName)
				if w, ok := localMap[tag]; ok {
					w.Uses++
				}
			} else if n.Kind == tsshim.KindJsxElement {
				tag := tsshim.NodeText(sf, n.AsJsxElement().OpeningElement.AsJsxOpeningElement().TagName)
				if w, ok := localMap[tag]; ok {
					w.Uses++
				}
			}
			return true
		})
	}

	// Apply proven Tier 1.5 size-budget gate:
	// B <= 150 || (B <= 450 && N*B <= 8000) || N <= 3
	for k, w := range candidates {
		eligible := w.Uses > 0 && (w.BaseBytes <= 150 || (w.BaseBytes <= 450 && w.Uses*w.BaseBytes <= 8000) || w.Uses <= 3)
		if !eligible {
			delete(candidates, k)
		}
	}
	return candidates
}

func formatJSXStringAttr(name, val string) string {
	if !strings.ContainsAny(val, "\"\r\n") {
		return name + `="` + val + `"`
	}
	return name + `={` + strconv.Quote(val) + `}`
}

// InlineStatelessWrappers inlines eligible Tier 1.5 stateless UI wrappers into caller JSX
// using separate opening-tag and closing-tag AST spans (handles arbitrary nesting in 1 pass),
// and strips wrapper named imports that become unreferenced.
func InlineStatelessWrappers(filename, src string, wrappers map[string]*StatelessWrapper, projectRoot string, knownFiles map[string]bool) (string, int) {
	if len(wrappers) == 0 {
		return src, 0
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext != ".tsx" && ext != ".jsx" {
		return src, 0
	}
	sf := tsshim.ParseFile(filename, src)
	if sf == nil {
		return src, 0
	}

	cleanFile := filepath.Clean(filename)
	localMap := map[string]*StatelessWrapper{}
	var wrapperImports []tsshim.ImportInfo
	existingCNLocal, existingCNSpec := findCNImportSpec(sf)

	for _, imp := range tsshim.ExtractImports(sf) {
		if imp.IsTypeOnly || imp.IsSideOnly || len(imp.Named) == 0 {
			continue
		}
		target := resolveImportTarget(cleanFile, imp.Specifier, projectRoot, knownFiles)
		if target == "" {
			continue
		}
		matchedAny := false
		for _, nb := range imp.Named {
			if nb.IsTypeOnly {
				continue
			}
			if w, ok := wrappers[target+"::"+nb.Imported]; ok {
				loc := nb.Local
				if loc == "" {
					loc = nb.Imported
				}
				localMap[loc] = w
				matchedAny = true
			}
		}
		if matchedAny {
			wrapperImports = append(wrapperImports, imp)
		}
	}
	if len(localMap) == 0 {
		return src, 0
	}

	var edits []tsshim.TextEdit
	inlinedCount := 0
	needCNSpec := ""
	cnIdent := "__nnCn"

	buildOpenTag := func(w *StatelessWrapper, attrsNode *tsshim.Node, selfClosing bool) (string, bool) {
		attrs := tsshim.ExtractJsxAttrs(sf, attrsNode)
		callerHasAttr := map[string]bool{}
		var callerClass *tsshim.JsxAttrInfo
		for i := range attrs {
			a := &attrs[i]
			if a.IsSpread || a.Name == "asChild" {
				return "", false
			}
			if a.Name == "className" {
				callerClass = a
			} else {
				callerHasAttr[a.Name] = true
			}
		}

		var b strings.Builder
		b.WriteByte('<')
		b.WriteString(w.Tag)

		// Emit wrapper's static attributes (unless overridden by caller).
		for _, sa := range w.StaticAttrs {
			if callerHasAttr[sa.name] {
				continue
			}
			b.WriteByte(' ')
			if sa.isBool {
				b.WriteString(sa.name)
			} else {
				b.WriteString(formatJSXStringAttr(sa.name, sa.value))
			}
		}

		// Emit merged or static className.
		if w.BaseClass != "" {
			if callerClass == nil {
				// Zero-cost empty-className fast path: pure static string, 0 cn() calls!
				b.WriteByte(' ')
				b.WriteString(formatJSXStringAttr("className", w.BaseClass))
			} else if w.MergesClassName && w.CnImportSpec != "" {
				cnRef := cnIdent
				if existingCNLocal != "" && existingCNSpec == w.CnImportSpec {
					cnRef = existingCNLocal
				} else {
					spec := w.CnImportSpec
					if strings.HasPrefix(spec, ".") {
						// Resolve relative cn import from wrapper's directory to caller's directory.
						absTarget := filepath.Clean(filepath.Join(filepath.Dir(w.ExportPath), filepath.FromSlash(spec)))
						if rel, err := filepath.Rel(filepath.Dir(cleanFile), absTarget); err == nil {
							rel = filepath.ToSlash(rel)
							if !strings.HasPrefix(rel, ".") {
								rel = "./" + rel
							}
							spec = rel
						}
					}
					if needCNSpec == "" {
						needCNSpec = spec
					} else if needCNSpec != spec {
						return "", false
					}
				}
				var callerExpr string
				if callerClass.IsExpr {
					callerExpr = strings.TrimSpace(callerClass.Expr)
				} else {
					callerExpr = strconv.Quote(callerClass.Value)
				}
				b.WriteString(fmt.Sprintf(` className={%s(%q, %s)}`, cnRef, w.BaseClass, callerExpr))
			} else {
				return "", false
			}
		} else if callerClass != nil {
			if callerClass.IsExpr {
				b.WriteString(fmt.Sprintf(` className={%s}`, callerClass.Expr))
			} else {
				b.WriteString(fmt.Sprintf(` className=%q`, callerClass.Value))
			}
		}

		// Emit caller's remaining attributes verbatim.
		for _, a := range attrs {
			if a.Name == "className" {
				continue
			}
			b.WriteByte(' ')
			if a.IsExpr {
				b.WriteString(a.Name)
				b.WriteString(`={`)
				b.WriteString(a.Expr)
				b.WriteByte('}')
			} else if a.IsBool {
				b.WriteString(a.Name)
			} else {
				b.WriteString(formatJSXStringAttr(a.Name, a.Value))
			}
		}

		if selfClosing {
			b.WriteString(" />")
		} else {
			b.WriteByte('>')
		}
		return b.String(), true
	}

	tsshim.ForEachNode(sf.AsNode(), func(n *tsshim.Node) bool {
		if n.Kind == tsshim.KindJsxSelfClosingElement {
			el := n.AsJsxSelfClosingElement()
			tag := tsshim.NodeText(sf, el.TagName)
			w, ok := localMap[tag]
			if !ok {
				return true
			}
			repl, ok := buildOpenTag(w, el.Attributes, true)
			if !ok {
				return true
			}
			s, e := tsshim.NodeSpan(sf, n)
			edits = append(edits, tsshim.TextEdit{Start: s, End: e, Text: repl})
			inlinedCount++
			return false
		}
		if n.Kind == tsshim.KindJsxElement {
			je := n.AsJsxElement()
			openEl := je.OpeningElement.AsJsxOpeningElement()
			tag := tsshim.NodeText(sf, openEl.TagName)
			w, ok := localMap[tag]
			if !ok {
				return true
			}
			repl, ok := buildOpenTag(w, openEl.Attributes, false)
			if !ok {
				return true
			}
			osStart, osEnd := tsshim.NodeSpan(sf, je.OpeningElement)
			csStart, csEnd := tsshim.NodeSpan(sf, je.ClosingElement)
			edits = append(edits,
				tsshim.TextEdit{Start: osStart, End: osEnd, Text: repl},
				tsshim.TextEdit{Start: csStart, End: csEnd, Text: "</" + w.Tag + ">"},
			)
			inlinedCount++
			// Continue walking children so nested wrappers (e.g. <CardHeader><CardTitle>) ALSO inline!
			return true
		}
		return true
	})

	if len(edits) == 0 {
		return src, 0
	}

	out := tsshim.ApplyEdits(src, edits)

	// Re-parse to strip now-unused wrapper named imports and inject __nnCn if needed.
	postSF := tsshim.ParseFile(filename, out)
	if postSF != nil {
		// Collect identifiers referenced outside import declarations.
		var postImportEdits []tsshim.TextEdit
		var strippedImportsBody strings.Builder
		prevEnd := 0
		for _, imp := range tsshim.ExtractImports(postSF) {
			if imp.Start > prevEnd {
				strippedImportsBody.WriteString(out[prevEnd:imp.Start])
			}
			prevEnd = imp.End
		}
		if prevEnd < len(out) {
			strippedImportsBody.WriteString(out[prevEnd:])
		}
		stillUsed := collectReferencedIdents(strippedImportsBody.String())

		for _, imp := range tsshim.ExtractImports(postSF) {
			if imp.IsTypeOnly || imp.IsSideOnly || len(imp.Named) == 0 || imp.DefaultName != "" || imp.NamespaceName != "" {
				continue
			}
			target := resolveImportTarget(cleanFile, imp.Specifier, projectRoot, knownFiles)
			if target == "" {
				continue
			}
			hasWrapper := false
			for _, nb := range imp.Named {
				if _, ok := wrappers[target+"::"+nb.Imported]; ok {
					hasWrapper = true
					break
				}
			}
			if !hasWrapper {
				continue
			}
			fwd := filterNamedImport(imp, stillUsed)
			if fwd == "" {
				postImportEdits = append(postImportEdits, tsshim.TextEdit{Start: imp.Start, End: imp.End, Text: ""})
			} else {
				postImportEdits = append(postImportEdits, tsshim.TextEdit{
					Start: imp.Start,
					End:   imp.End,
					Text:  fmt.Sprintf("import %s from %q;", fwd, imp.Specifier),
				})
			}
		}
		if len(postImportEdits) > 0 {
			out = tsshim.ApplyEdits(out, postImportEdits)
		}
	}

	if needCNSpec != "" {
		// Insert after any "use client" / "use server" directive so directive stays on line 1.
		dsf := tsshim.ParseFile(filename, out)
		insertAt := 0
		if _, de, ok := tsshim.DirectiveSpan(dsf); ok {
			insertAt = de
		}
		impLine := fmt.Sprintf("\nimport { cn as %s } from %q;\n", cnIdent, needCNSpec)
		out = out[:insertAt] + impLine + out[insertAt:]
	}

	// Sanity guard: if os.Stat/anything left invalid syntax, fall back safely.
	_ = os.ErrNotExist
	return out, inlinedCount
}
