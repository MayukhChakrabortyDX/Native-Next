package compiler

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// lucideSVGAttr is a single static attribute on an SVG child primitive (path, circle, rect, etc.).
type lucideSVGAttr struct {
	name  string
	value string
}

// lucideSVGNode is a single SVG child primitive inside a Lucide icon's __iconData.node array.
type lucideSVGNode struct {
	tag   string
	attrs []lucideSVGAttr
}

// lucideIconDef holds the resolved static SVG geometry for one lucide-react icon.
type lucideIconDef struct {
	name  string // kebab-case canonical icon name (e.g. "chevron-right")
	size  string // default width/height (typically "24")
	nodes []lucideSVGNode
}

type lucideIndex struct {
	esmDir       string
	exportToFile map[string]string // ExportName -> absolute path to icons/<slug>.(m)js
	iconCache    sync.Map          // filePath -> *lucideIconDef (or nil sentinel)
}

var (
	lucideIndexCache sync.Map // esmDir -> *lucideIndex
	lucideDirCache   sync.Map // startDir -> esmDir ("" if not found)
)

// findLucideESMDir walks upward from the directory of filename to locate
// `node_modules/lucide-react/dist/esm`. Cached per directory.
func findLucideESMDir(filename string) string {
	if filename == "" {
		return ""
	}
	dir := filepath.Dir(filename)
	if dir == "" || dir == "." {
		return ""
	}
	if cached, ok := lucideDirCache.Load(dir); ok {
		return cached.(string)
	}
	cur := dir
	found := ""
	for i := 0; i < 16; i++ {
		cand := filepath.Join(cur, "node_modules", "lucide-react", "dist", "esm")
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			found = cand
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	lucideDirCache.Store(dir, found)
	return found
}

// loadLucideIndex parses `lucide-react.mjs` / `lucide-react.js` once per node_modules directory
// using Microsoft's official tsgo AST parser to map every exported icon identifier (including
// aliases like MoreVertical, FingerprintIcon, LucideSearch, ArrowDownAZ) to its icon file.
func loadLucideIndex(esmDir string) *lucideIndex {
	if esmDir == "" {
		return nil
	}
	if cached, ok := lucideIndexCache.Load(esmDir); ok {
		return cached.(*lucideIndex)
	}
	idx := &lucideIndex{
		esmDir:       esmDir,
		exportToFile: map[string]string{},
	}
	candidates := []string{
		filepath.Join(esmDir, "lucide-react.mjs"),
		filepath.Join(esmDir, "lucide-react.js"),
		filepath.Join(esmDir, "icons", "index.mjs"),
		filepath.Join(esmDir, "icons", "index.js"),
	}
	var entryPath string
	var raw []byte
	for _, p := range candidates {
		if b, err := os.ReadFile(p); err == nil {
			entryPath = p
			raw = b
			break
		}
	}
	if len(raw) > 0 {
		sf := tsshim.Parse(entryPath, string(raw), tsshim.ScriptKindJS)
		if sf != nil && sf.Statements != nil {
			baseDir := filepath.Dir(entryPath)
			for _, stmt := range sf.Statements.Nodes {
				if stmt == nil || stmt.Kind != tsshim.KindExportDeclaration {
					continue
				}
				ed := stmt.AsExportDeclaration()
				if ed == nil || ed.ModuleSpecifier == nil || ed.ModuleSpecifier.Kind != tsshim.KindStringLiteral {
					continue
				}
				modSpec := ed.ModuleSpecifier.Text()
				if !strings.Contains(modSpec, "/icons/") && !strings.HasPrefix(modSpec, "./") {
					continue
				}
				targetPath := filepath.Clean(filepath.Join(baseDir, modSpec))
				if ed.ExportClause == nil || ed.ExportClause.Kind != tsshim.KindNamedExports {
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
					if expName != "" && expName != "default" && expName != "icons" {
						idx.exportToFile[expName] = targetPath
					}
				}
			}
		}
	}
	actual, _ := lucideIndexCache.LoadOrStore(esmDir, idx)
	return actual.(*lucideIndex)
}

type lucideIconSentinel struct {
	def *lucideIconDef
}

func (idx *lucideIndex) resolveIcon(exportName string) (*lucideIconDef, bool) {
	if idx == nil {
		return nil, false
	}
	filePath, ok := idx.exportToFile[exportName]
	if !ok || filePath == "" {
		return nil, false
	}
	return idx.loadIconFile(filePath, 0)
}

func (idx *lucideIndex) loadIconFile(filePath string, depth int) (*lucideIconDef, bool) {
	if depth > 4 {
		return nil, false
	}
	if cached, ok := idx.iconCache.Load(filePath); ok {
		s := cached.(lucideIconSentinel)
		return s.def, s.def != nil
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		idx.iconCache.Store(filePath, lucideIconSentinel{})
		return nil, false
	}
	sf := tsshim.Parse(filePath, string(raw), tsshim.ScriptKindJS)
	if sf == nil || sf.Statements == nil {
		idx.iconCache.Store(filePath, lucideIconSentinel{})
		return nil, false
	}

	var def *lucideIconDef
	var reexportTarget string

	for _, stmt := range sf.Statements.Nodes {
		if stmt == nil {
			continue
		}
		if stmt.Kind == tsshim.KindExportDeclaration {
			ed := stmt.AsExportDeclaration()
			if ed != nil && ed.ModuleSpecifier != nil && ed.ModuleSpecifier.Kind == tsshim.KindStringLiteral {
				reexportTarget = filepath.Clean(filepath.Join(filepath.Dir(filePath), ed.ModuleSpecifier.Text()))
			}
			continue
		}
		if stmt.Kind != tsshim.KindVariableStatement {
			continue
		}
		vs := stmt.AsVariableStatement()
		if vs == nil || vs.DeclarationList == nil {
			continue
		}
		vdl := vs.DeclarationList.AsVariableDeclarationList()
		if vdl == nil || vdl.Declarations == nil {
			continue
		}
		for _, d := range vdl.Declarations.Nodes {
			if d == nil || d.Kind != tsshim.KindVariableDeclaration {
				continue
			}
			vd := d.AsVariableDeclaration()
			if vd == nil || vd.Name() == nil || vd.Initializer == nil {
				continue
			}
			varName := vd.Name().Text()
			if varName == "__iconData" && vd.Initializer.Kind == tsshim.KindObjectLiteralExpression {
				if parsed := parseLucideIconDataObj(vd.Initializer, filePath); parsed != nil {
					def = parsed
				}
			} else if varName == "__iconNode" && vd.Initializer.Kind == tsshim.KindArrayLiteralExpression {
				if nodes := parseLucideNodeArray(vd.Initializer); len(nodes) > 0 {
					stem := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
					def = &lucideIconDef{name: stem, size: "24", nodes: nodes}
				}
			}
		}
	}

	if def == nil && reexportTarget != "" {
		if resolved, ok := idx.loadIconFile(reexportTarget, depth+1); ok {
			def = resolved
		}
	}

	idx.iconCache.Store(filePath, lucideIconSentinel{def: def})
	return def, def != nil
}

func parseLucideIconDataObj(objNode *tsshim.Node, filePath string) *lucideIconDef {
	obj := objNode.AsObjectLiteralExpression()
	if obj == nil || obj.Properties == nil {
		return nil
	}
	stem := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	def := &lucideIconDef{
		name: stem,
		size: "24",
	}
	for _, prop := range obj.Properties.Nodes {
		if prop == nil || prop.Kind != tsshim.KindPropertyAssignment {
			continue
		}
		pa := prop.AsPropertyAssignment()
		if pa == nil || pa.Name() == nil || pa.Initializer == nil {
			continue
		}
		switch pa.Name().Text() {
		case "name":
			if pa.Initializer.Kind == tsshim.KindStringLiteral {
				def.name = pa.Initializer.Text()
			}
		case "size":
			if pa.Initializer.Kind == tsshim.KindNumericLiteral || pa.Initializer.Kind == tsshim.KindStringLiteral {
				def.size = pa.Initializer.Text()
			}
		case "node":
			if pa.Initializer.Kind == tsshim.KindArrayLiteralExpression {
				def.nodes = parseLucideNodeArray(pa.Initializer)
			}
		}
	}
	if len(def.nodes) == 0 {
		return nil
	}
	return def
}

func parseLucideNodeArray(arrNode *tsshim.Node) []lucideSVGNode {
	arr := arrNode.AsArrayLiteralExpression()
	if arr == nil || arr.Elements == nil {
		return nil
	}
	var out []lucideSVGNode
	for _, el := range arr.Elements.Nodes {
		if el == nil || el.Kind != tsshim.KindArrayLiteralExpression {
			continue
		}
		tuple := el.AsArrayLiteralExpression()
		if tuple == nil || tuple.Elements == nil || len(tuple.Elements.Nodes) < 2 {
			continue
		}
		tagNode := tuple.Elements.Nodes[0]
		attrsNode := tuple.Elements.Nodes[1]
		if tagNode == nil || tagNode.Kind != tsshim.KindStringLiteral || attrsNode == nil || attrsNode.Kind != tsshim.KindObjectLiteralExpression {
			continue
		}
		tag := tagNode.Text()
		if !isSVGChildTag(tag) {
			return nil
		}
		var attrs []lucideSVGAttr
		aObj := attrsNode.AsObjectLiteralExpression()
		if aObj != nil && aObj.Properties != nil {
			for _, p := range aObj.Properties.Nodes {
				if p == nil || p.Kind != tsshim.KindPropertyAssignment {
					continue
				}
				pa := p.AsPropertyAssignment()
				if pa == nil || pa.Name() == nil || pa.Initializer == nil {
					continue
				}
				k := pa.Name().Text()
				if k == "key" || k == "" {
					continue
				}
				if pa.Initializer.Kind != tsshim.KindStringLiteral && pa.Initializer.Kind != tsshim.KindNumericLiteral {
					return nil
				}
				attrs = append(attrs, lucideSVGAttr{name: k, value: pa.Initializer.Text()})
			}
		}
		out = append(out, lucideSVGNode{tag: tag, attrs: attrs})
	}
	return out
}

// resolveLucideImports maps local JSX component identifiers imported from `lucide-react`
// to their static SVG geometry definitions.
func resolveLucideImports(filename string, imports []tsshim.ImportInfo) map[string]*lucideIconDef {
	if len(imports) == 0 {
		return nil
	}
	esmDir := findLucideESMDir(filename)
	if esmDir == "" {
		return nil
	}
	idx := loadLucideIndex(esmDir)
	if idx == nil {
		return nil
	}
	var out map[string]*lucideIconDef
	for _, imp := range imports {
		for _, nb := range imp.Named {
			if nb.IsTypeOnly {
				continue
			}
			local := nb.Local
			if local == "" {
				local = nb.Imported
			}
			if def, ok := idx.resolveIcon(nb.Imported); ok {
				if out == nil {
					out = map[string]*lucideIconDef{}
				}
				out[local] = def
			}
		}
	}
	return out
}

// parseStaticNumberOrString extracts a literal string or number from a JSX attribute value/expr.
func parseStaticNumberOrString(a jsxAttr) (string, bool) {
	if a.isBool || a.isSpread {
		return "", false
	}
	if !a.isExpr {
		return a.value, true
	}
	raw := strings.TrimSpace(a.expr)
	if raw == "" {
		return "", false
	}
	if _, err := strconv.ParseFloat(raw, 64); err == nil {
		return raw, true
	}
	if len(raw) >= 2 && ((raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\'' && raw[len(raw)-1] == '\'')) {
		if uq, err := strconv.Unquote(`"` + strings.ReplaceAll(raw[1:len(raw)-1], `"`, `\"`) + `"`); err == nil {
			return uq, true
		}
	}
	return "", false
}

// foldLucideIconNode converts a `<LucideIcon ... />` JSX element with static props
// (or static props + dynamic `className`) into an inline `<svg>...</svg>` jsxNode,
// completely eliminating the React/Compat component wrapper and tree-shaking `lucide-react`.
func foldLucideIconNode(n *jsxNode, icons map[string]*lucideIconDef) (*jsxNode, bool) {
	if n == nil || len(icons) == 0 || n.isText || n.isExpr || n.isFragment || len(n.children) > 0 {
		return nil, false
	}
	def, ok := icons[n.tag]
	if !ok || def == nil {
		return nil, false
	}

	width := def.size
	if width == "" {
		width = "24"
	}
	height := width
	viewBox := "0 0 24 24"
	fill := "none"
	stroke := "currentColor"
	strokeWidth := "2"
	strokeLinecap := "round"
	strokeLinejoin := "round"

	baseClass := "lucide lucide-" + def.name
	staticClass := ""
	dynClassExpr := ""
	hasA11y := false
	hasAriaHidden := false
	var extraAttrs []jsxAttr

	for _, a := range n.attrs {
		if a.name == "key" {
			extraAttrs = append(extraAttrs, a)
			continue
		}
		if a.isSpread || a.name == "ref" || a.name == "dangerouslySetInnerHTML" || a.name == "absoluteStrokeWidth" {
			return nil, false
		}
		if strings.HasPrefix(a.name, "on") && len(a.name) > 2 && a.name[2] >= 'A' && a.name[2] <= 'Z' {
			return nil, false
		}
		switch a.name {
		case "size":
			v, ok := parseStaticNumberOrString(a)
			if !ok {
				return nil, false
			}
			width = v
			height = v
		case "width":
			v, ok := parseStaticNumberOrString(a)
			if !ok {
				return nil, false
			}
			width = v
		case "height":
			v, ok := parseStaticNumberOrString(a)
			if !ok {
				return nil, false
			}
			height = v
		case "viewBox":
			v, ok := parseStaticNumberOrString(a)
			if !ok {
				return nil, false
			}
			viewBox = v
		case "fill":
			v, ok := parseStaticNumberOrString(a)
			if !ok {
				return nil, false
			}
			fill = v
		case "color", "stroke":
			v, ok := parseStaticNumberOrString(a)
			if !ok {
				return nil, false
			}
			stroke = v
		case "strokeWidth", "stroke-width":
			v, ok := parseStaticNumberOrString(a)
			if !ok {
				return nil, false
			}
			strokeWidth = v
		case "strokeLinecap", "stroke-linecap":
			v, ok := parseStaticNumberOrString(a)
			if !ok {
				return nil, false
			}
			strokeLinecap = v
		case "strokeLinejoin", "stroke-linejoin":
			v, ok := parseStaticNumberOrString(a)
			if !ok {
				return nil, false
			}
			strokeLinejoin = v
		case "className", "class":
			if a.isExpr {
				dynClassExpr = strings.TrimSpace(a.expr)
			} else if !a.isBool {
				staticClass = strings.TrimSpace(a.value)
			}
		case "aria-label", "aria-labelledby", "title":
			hasA11y = true
			extraAttrs = append(extraAttrs, a)
		case "aria-hidden":
			hasAriaHidden = true
			extraAttrs = append(extraAttrs, a)
		default:
			// Pass through static data-*/aria-*/id/role/tabIndex/style attributes; bail on unknown dynamic props.
			if a.isExpr {
				return nil, false
			}
			extraAttrs = append(extraAttrs, a)
		}
	}

	svgAttrs := []jsxAttr{
		{name: "width", value: width},
		{name: "height", value: height},
		{name: "viewBox", value: viewBox},
		{name: "fill", value: fill},
		{name: "stroke", value: stroke},
		{name: "stroke-width", value: strokeWidth},
		{name: "stroke-linecap", value: strokeLinecap},
		{name: "stroke-linejoin", value: strokeLinejoin},
	}
	if dynClassExpr != "" {
		svgAttrs = append(svgAttrs, jsxAttr{
			name:   "className",
			isExpr: true,
			expr:   fmtLucideDynClass(baseClass, dynClassExpr),
		})
	} else {
		cls := baseClass
		if staticClass != "" {
			cls = baseClass + " " + staticClass
		}
		svgAttrs = append(svgAttrs, jsxAttr{name: "className", value: cls})
	}
	if !hasA11y && !hasAriaHidden {
		svgAttrs = append(svgAttrs, jsxAttr{name: "aria-hidden", value: "true"})
	}
	svgAttrs = append(svgAttrs, extraAttrs...)

	children := make([]*jsxNode, 0, len(def.nodes))
	for _, sn := range def.nodes {
		chAttrs := make([]jsxAttr, 0, len(sn.attrs))
		for _, sa := range sn.attrs {
			chAttrs = append(chAttrs, jsxAttr{name: sa.name, value: sa.value})
		}
		children = append(children, &jsxNode{
			tag:   sn.tag,
			attrs: chAttrs,
		})
	}

	return &jsxNode{
		tag:      "svg",
		attrs:    svgAttrs,
		children: children,
	}, true
}

func fmtLucideDynClass(baseClass, dynExpr string) string {
	return strconv.Quote(baseClass+" ") + " + ((" + dynExpr + ") || \"\")"
}

// foldLucideIconsInTree recursively folds all eligible `<LucideIcon ... />` elements
// in a JSX tree into inline `<svg>` nodes.
func foldLucideIconsInTree(n *jsxNode, icons map[string]*lucideIconDef) *jsxNode {
	if n == nil || len(icons) == 0 {
		return n
	}
	if folded, ok := foldLucideIconNode(n, icons); ok {
		return folded
	}
	if len(n.children) == 0 {
		return n
	}
	for i, ch := range n.children {
		n.children[i] = foldLucideIconsInTree(ch, icons)
	}
	return n
}

// filterNamedImport re-emits only the named specifiers from imp that are still referenced
// in stillUsed (e.g. non-JSX value references like `icon: Search` or unfolded spread icons).
func filterNamedImport(imp tsshim.ImportInfo, stillUsed map[string]bool) string {
	var kept []string
	for _, nb := range imp.Named {
		local := nb.Local
		if local == "" {
			local = nb.Imported
		}
		if stillUsed[local] {
			prefix := ""
			if nb.IsTypeOnly {
				prefix = "type "
			}
			if nb.Local != "" && nb.Local != nb.Imported {
				kept = append(kept, prefix+nb.Imported+" as "+nb.Local)
			} else {
				kept = append(kept, prefix+nb.Imported)
			}
		}
	}
	if len(kept) == 0 {
		return ""
	}
	return "{ " + strings.Join(kept, ", ") + " }"
}
