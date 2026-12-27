package compiler

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// Tier 2 Block AOT opcodes (matching react_compat.js $blk interpreter).
const (
	t2OpText   = 0
	t2OpClass  = 1
	t2OpAttr   = 2
	t2OpProp   = 3
	t2OpEvent  = 4
	t2OpStyle  = 5
	t2OpHole   = 6
	t2OpList   = 7
	t2OpSpread = 8
	t2OpRef    = 9
)

type tier2Builder struct {
	htmlBuf          strings.Builder
	walks            []int    // pairs of (parentElIdx, hopCode)
	ops              []string // triples of (elIdx, opCode, argJS)
	vals             []string // JS value expressions for v[0..k-1]
	nextEl           int
	aborted          bool
	hoistedTemplates *[]string
	blkID            *int
	lucideIcons      map[string]*lucideIconDef
}

func isTier2SafeHTMLTag(tag string, inSVG bool) bool {
	if tag == "" || isComponentTag(tag) {
		return false
	}
	if inSVG {
		return tag == "svg" || isSVGChildTag(tag)
	}
	if tag == "math" || tag == "html" || tag == "body" || tag == "head" ||
		tag == "title" || tag == "meta" || tag == "link" || tag == "script" || tag == "style" ||
		tag == "select" || tag == "option" ||
		strings.Contains(tag, "-") || isSVGChildTag(tag) {
		return false
	}
	return true
}

func tier2AttrName(name string, inSVG bool) string {
	if !inSVG {
		return htmlAttrName(name)
	}
	switch name {
	case "className":
		return "class"
	case "xlinkHref":
		return "href"
	case "viewBox", "preserveAspectRatio", "gradientUnits", "gradientTransform",
		"patternUnits", "patternTransform", "clipPathUnits", "maskUnits", "filterUnits",
		"stdDeviation", "baseFrequency", "numOctaves", "tableValues", "markerWidth",
		"markerHeight", "refX", "refY", "spreadMethod", "startOffset", "textLength",
		"lengthAdjust", "pathLength":
		return name
	}
	// Convert camelCase SVG presentation attributes (strokeWidth -> stroke-width, etc.)
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if ch >= 'A' && ch <= 'Z' {
			b.WriteByte('-')
			b.WriteByte(ch + ('a' - 'A'))
		} else {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func countTier2StaticHTML(n *jsxNode, inSVG bool) int {
	if n == nil || n.isText || n.isExpr || n.isFragment || !isTier2SafeHTMLTag(n.tag, inSVG) {
		return 0
	}
	childSVG := inSVG || n.tag == "svg"
	cnt := 1
	for _, ch := range n.children {
		if !ch.isText && !ch.isExpr && !ch.isFragment && isTier2SafeHTMLTag(ch.tag, childSVG) {
			cnt += countTier2StaticHTML(ch, childSVG)
		}
	}
	return cnt
}

func isTier2BoolProp(name string) bool {
	switch name {
	case "disabled", "checked", "readOnly", "hidden", "multiple", "required", "selected", "open":
		return true
	}
	return false
}

// isTier2ScalarTextChildren reports whether all children of an element are static text or
// simple non-JSX scalar expressions safe to coalesce into direct `el.textContent = ...` (OP_TEXT).
func isTier2ScalarTextChildren(children []*jsxNode) (string, bool) {
	if len(children) == 0 {
		return "", false
	}
	hasExpr := false
	for _, ch := range children {
		if ch.isText {
			continue
		}
		if !ch.isExpr {
			return "", false
		}
		e := strings.TrimSpace(ch.expr)
		if e == "" || e == "children" || strings.HasSuffix(e, ".children") ||
			strings.Contains(e, "<") || strings.Contains(e, "_nnH(") || strings.Contains(e, "_blk$") ||
			isMapExpr(e) || isConditionalExpr(e) {
			return "", false
		}
		hasExpr = true
	}
	if !hasExpr {
		return "", false
	}
	if len(children) == 1 && children[0].isExpr {
		return strings.TrimSpace(children[0].expr), true
	}
	var b strings.Builder
	b.WriteByte('`')
	for _, ch := range children {
		if ch.isText {
			esc := strings.ReplaceAll(ch.text, `\`, `\\`)
			esc = strings.ReplaceAll(esc, "`", "\\`")
			esc = strings.ReplaceAll(esc, "${", "\\${")
			b.WriteString(esc)
		} else {
			b.WriteString("${(")
			b.WriteString(strings.TrimSpace(ch.expr))
			b.WriteString(`) ?? ""}`)
		}
	}
	b.WriteByte('`')
	return b.String(), true
}

func (tb *tier2Builder) addOp(elIdx, op int, argJS, valExpr string) {
	tb.ops = append(tb.ops, strconv.Itoa(elIdx), strconv.Itoa(op), argJS)
	tb.vals = append(tb.vals, valExpr)
}

// buildTier2Block compiles a Compat component's root HTML JSX node into a hoisted
// `const _blk$N = $blk(html, walks, ops);` descriptor and returns `_blk$N([vals...])`.
// minTags=1 is safe because buildTier2BlockParts requires at least 1 dynamic op (len(tb.vals) > 0).
func buildTier2Block(n *jsxNode, hoistedTemplates *[]string, blkID *int, lucideIcons map[string]*lucideIconDef) (string, bool) {
	id, vals, ok := buildTier2BlockParts(n, hoistedTemplates, blkID, 1, lucideIcons)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%s([%s])", id, strings.Join(vals, ", ")), true
}

func buildTier2BlockParts(n *jsxNode, hoistedTemplates *[]string, blkID *int, minTags int, lucideIcons map[string]*lucideIconDef) (string, []string, bool) {
	n = foldLucideIconsInTree(n, lucideIcons)
	if n == nil || !isTier2SafeHTMLTag(n.tag, false) || countTier2StaticHTML(n, false) < minTags {
		return "", nil, false
	}
	tb := &tier2Builder{
		nextEl:           1,
		hoistedTemplates: hoistedTemplates,
		blkID:            blkID,
		lucideIcons:      lucideIcons,
	}
	tb.emitElem(n, 0, false)
	if tb.aborted || len(tb.vals) == 0 {
		return "", nil, false
	}

	id := fmt.Sprintf("_blk$%d", *blkID)
	*blkID++
	walkStrs := make([]string, len(tb.walks))
	for i, w := range tb.walks {
		walkStrs[i] = strconv.Itoa(w)
	}
	decl := fmt.Sprintf("const %s = $blk(%q, [%s], [%s]);",
		id,
		tb.htmlBuf.String(),
		strings.Join(walkStrs, ","),
		strings.Join(tb.ops, ","),
	)
	*hoistedTemplates = append(*hoistedTemplates, decl)
	return id, tb.vals, true
}

func (tb *tier2Builder) tryEmitListChild(n *jsxNode, elIdx int) bool {
	if len(n.children) != 1 || !n.children[0].isExpr {
		return false
	}
	mc, ok := tsshim.ParseMapCall(n.children[0].expr)
	if !ok || mc.ItemParam == "" {
		return false
	}
	rowNode, _, ok := parseJSX(mc.BodyText)
	if !ok || rowNode == nil {
		return false
	}
	rowNode = foldLucideIconsInTree(rowNode, tb.lucideIcons)
	if !isTier2SafeHTMLTag(rowNode.tag, false) {
		return false
	}
	// Require an explicit `key={...}` prop for sound keyed LIS reconciliation.
	keyExpr := ""
	for _, a := range rowNode.attrs {
		if a.name == "key" && a.isExpr && strings.TrimSpace(a.expr) != "" {
			keyExpr = strings.TrimSpace(a.expr)
			break
		}
	}
	if keyExpr == "" {
		return false
	}
	rowBlkID, rowVals, ok := buildTier2BlockParts(rowNode, tb.hoistedTemplates, tb.blkID, 1, tb.lucideIcons)
	if !ok {
		return false
	}
	params := mc.ItemParam + ": any"
	if mc.IdxParam != "" {
		params += ", " + mc.IdxParam + ": number"
	}
	listExpr := fmt.Sprintf("((%s) || []).map((%s) => %s.k((%s), [%s]))",
		mc.ArrayExpr, params, rowBlkID, keyExpr, strings.Join(rowVals, ", "))
	tb.addOp(elIdx, t2OpList, "0", listExpr)
	return true
}

func (tb *tier2Builder) emitElem(n *jsxNode, elIdx int, inSVG bool) {
	if tb.aborted {
		return
	}
	if !isTier2SafeHTMLTag(n.tag, inSVG) {
		tb.aborted = true
		return
	}
	curSVG := inSVG || n.tag == "svg"
	tb.htmlBuf.WriteByte('<')
	tb.htmlBuf.WriteString(n.tag)

	var dynAttrs []jsxAttr
	seenSpread := false
	for _, a := range n.attrs {
		if a.name == "key" {
			continue
		}
		if a.name == "dangerouslySetInnerHTML" || a.name == "action" || a.name == "formAction" {
			tb.aborted = true
			return
		}
		if a.isSpread {
			seenSpread = true
			dynAttrs = append(dynAttrs, a)
			continue
		}
		if a.name == "ref" {
			if !a.isExpr {
				tb.aborted = true
				return
			}
			dynAttrs = append(dynAttrs, a)
			continue
		}
		if seenSpread {
			// Preserve React's left-to-right prop precedence when attributes follow `{...spread}`.
			if a.isBool {
				dynAttrs = append(dynAttrs, jsxAttr{name: a.name, isExpr: true, expr: "true"})
			} else if !a.isExpr {
				dynAttrs = append(dynAttrs, jsxAttr{name: a.name, isExpr: true, expr: strconv.Quote(a.value)})
			} else {
				dynAttrs = append(dynAttrs, a)
			}
			continue
		}
		if a.isBool {
			tb.htmlBuf.WriteByte(' ')
			tb.htmlBuf.WriteString(tier2AttrName(a.name, curSVG))
		} else if !a.isExpr {
			tb.htmlBuf.WriteByte(' ')
			tb.htmlBuf.WriteString(tier2AttrName(a.name, curSVG))
			tb.htmlBuf.WriteString(`="`)
			tb.htmlBuf.WriteString(html.EscapeString(a.value))
			tb.htmlBuf.WriteByte('"')
		} else {
			dynAttrs = append(dynAttrs, a)
		}
	}

	for _, a := range dynAttrs {
		if a.isSpread {
			tb.addOp(elIdx, t2OpSpread, "0", a.expr)
		} else if a.name == "ref" {
			tb.addOp(elIdx, t2OpRef, "0", a.expr)
		} else if a.name == "className" || a.name == "class" {
			tb.addOp(elIdx, t2OpClass, "0", a.expr)
		} else if a.name == "style" {
			tb.addOp(elIdx, t2OpStyle, "0", a.expr)
		} else if strings.HasPrefix(a.name, "on") && len(a.name) > 2 && a.name[2] >= 'A' && a.name[2] <= 'Z' {
			if strings.HasSuffix(a.name, "Capture") && len(a.name) > 9 {
				tb.aborted = true
				return
			}
			rawEv := strings.ToLower(a.name[2:])
			if rawEv == "doubleclick" {
				rawEv = "dblclick"
			} else if rawEv == "change" {
				isNativeChange := n.tag == "select"
				if n.tag == "input" {
					for _, ia := range n.attrs {
						if ia.name == "type" && (ia.value == "checkbox" || ia.value == "radio" || ia.value == "file") {
							isNativeChange = true
						}
					}
				}
				if !isNativeChange {
					rawEv = "input"
				}
			}
			tb.addOp(elIdx, t2OpEvent, strconv.Quote(rawEv), a.expr)
		} else if !curSVG && isTier2BoolProp(a.name) {
			tb.addOp(elIdx, t2OpProp, strconv.Quote(a.name), a.expr)
		} else {
			tb.addOp(elIdx, t2OpAttr, strconv.Quote(tier2AttrName(a.name, curSVG)), a.expr)
		}
	}

	if !curSVG && isVoidTag(n.tag) {
		tb.htmlBuf.WriteByte('>')
		return
	}
	tb.htmlBuf.WriteByte('>')

	// Fast path 1: Sole-child keyed `.map()` -> opaque OP_LIST + $reconcile LIS (zero _nnH / morphDOM!).
	if !curSVG && tb.tryEmitListChild(n, elIdx) {
		tb.htmlBuf.WriteString("</")
		tb.htmlBuf.WriteString(n.tag)
		tb.htmlBuf.WriteByte('>')
		return
	}

	// Fast path 2: Pure scalar text + expression children -> direct OP_TEXT (`el.textContent = ...`, 0 anchors!).
	if textExpr, ok := isTier2ScalarTextChildren(n.children); ok {
		tb.addOp(elIdx, t2OpText, "0", textExpr)
		tb.htmlBuf.WriteString("</")
		tb.htmlBuf.WriteString(n.tag)
		tb.htmlBuf.WriteByte('>')
		return
	}

	prevNodeIdx := -1
	prevDomPos := -1
	prevElemIdx := -1
	elemCount := 0
	domPos := 0

	for _, ch := range n.children {
		if ch.isText {
			if ch.text == "" {
				continue
			}
			tb.htmlBuf.WriteString(html.EscapeString(ch.text))
			domPos++
			continue
		}
		if !ch.isExpr && !ch.isFragment && isTier2SafeHTMLTag(ch.tag, curSVG) {
			childIdx := tb.nextEl
			tb.nextEl++
			if elemCount == 0 {
				tb.walks = append(tb.walks, elIdx, -1) // firstElementChild
			} else {
				tb.walks = append(tb.walks, prevElemIdx, -2) // nextElementSibling
			}
			prevElemIdx = childIdx
			prevNodeIdx = childIdx
			prevDomPos = domPos
			elemCount++
			domPos++
			tb.emitElem(ch, childIdx, curSVG)
			if tb.aborted {
				return
			}
			continue
		}
		// Dynamic expression, Component, or Fragment -> Hole-3 comment anchor
		tb.htmlBuf.WriteString("<!>")
		holeIdx := tb.nextEl
		tb.nextEl++
		if domPos == 0 {
			tb.walks = append(tb.walks, elIdx, 0) // firstChild
		} else if prevNodeIdx >= 0 {
			tb.walks = append(tb.walks, prevNodeIdx, domPos-prevDomPos) // nextSibling x gap
		} else {
			tb.walks = append(tb.walks, elIdx, 0) // firstChild
			for g := 0; g < domPos; g++ {
				nextIdx := tb.nextEl
				tb.nextEl++
				tb.walks = append(tb.walks, holeIdx, 1)
				holeIdx = nextIdx
			}
		}
		prevNodeIdx = holeIdx
		prevDomPos = domPos
		domPos++

		var expr string
		if ch.isExpr {
			expr = ch.expr
		} else {
			expr = emitCompatJSX(ch)
		}
		tb.addOp(holeIdx, t2OpHole, "0", expr)
	}

	tb.htmlBuf.WriteString("</")
	tb.htmlBuf.WriteString(n.tag)
	tb.htmlBuf.WriteByte('>')
}

// lowerTier2CompatReturns compiles direct `return <JSX>` expressions of Compat-bailed
// PascalCase components into hoisted Tier 2 `$blk(...)` descriptors before general `_nnH` lowering.
func lowerTier2CompatReturns(src string, hoistedTemplates *[]string, blkID *int, lucideIcons map[string]*lucideIconDef) (string, bool) {
	sf := tsshim.ParseFile("t2.tsx", src)
	if sf == nil {
		return src, false
	}
	var edits []tsshim.TextEdit
	for _, fn := range tsshim.TopLevelFunctions(sf) {
		if len(fn.Name) == 0 || fn.Name[0] < 'A' || fn.Name[0] > 'Z' || fn.IsAsync {
			continue
		}
		if fn.BodyStart <= 0 || fn.BodyEnd > len(src) {
			continue
		}
		bodyOff := fn.BodyStart + 1
		body := src[bodyOff:fn.BodyEnd]
		if !strings.Contains(body, "<") {
			continue
		}
		const prefix = "function __nn_t2__() {\n"
		wrapped := prefix + body + "\n}"
		bsf := tsshim.ParseFile("t2b.tsx", wrapped)
		if bsf == nil || bsf.Statements == nil || len(bsf.Statements.Nodes) == 0 {
			continue
		}
		blk := bsf.Statements.Nodes[0].AsFunctionDeclaration().Body
		if blk == nil {
			continue
		}
		var collectReturnJSX func(expr *tsshim.Node)
		collectReturnJSX = func(expr *tsshim.Node) {
			expr = tsshim.UnwrapParens(expr)
			if expr == nil {
				return
			}
			if expr.Kind == tsshim.KindConditionalExpression {
				ce := expr.AsConditionalExpression()
				if ce != nil {
					collectReturnJSX(ce.WhenTrue)
					collectReturnJSX(ce.WhenFalse)
				}
				return
			}
			if expr.Kind == tsshim.KindJsxElement || expr.Kind == tsshim.KindJsxSelfClosingElement {
				jNode := convertTSXNode(bsf, expr)
				if jNode == nil {
					return
				}
				if callCode, ok := buildTier2Block(jNode, hoistedTemplates, blkID, lucideIcons); ok {
					s, e := tsshim.NodeSpan(bsf, expr)
					if s >= len(prefix) && e <= len(prefix)+len(body) && s < e {
						edits = append(edits, tsshim.TextEdit{
							Start: bodyOff + (s - len(prefix)),
							End:   bodyOff + (e - len(prefix)),
							Text:  callCode,
						})
					}
				}
			}
		}

		tsshim.ForEachNode(blk, func(n *tsshim.Node) bool {
			if n == nil {
				return false
			}
			switch n.Kind {
			case tsshim.KindFunctionDeclaration, tsshim.KindFunctionExpression, tsshim.KindArrowFunction:
				return false
			case tsshim.KindReturnStatement:
				rs := n.AsReturnStatement()
				if rs != nil && rs.Expression != nil {
					collectReturnJSX(rs.Expression)
				}
				return false
			}
			return true
		})
	}
	if len(edits) == 0 {
		return src, false
	}
	return tsshim.ApplyEdits(src, edits), true
}
