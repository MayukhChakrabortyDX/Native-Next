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
	t2OpText  = 0
	t2OpClass = 1
	t2OpAttr  = 2
	t2OpProp  = 3
	t2OpEvent = 4
	t2OpStyle = 5
	t2OpHole  = 6
	t2OpList  = 7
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
}

func isTier2SafeHTMLTag(tag string) bool {
	if tag == "" || isComponentTag(tag) {
		return false
	}
	if tag == "svg" || tag == "math" || tag == "html" || tag == "body" || tag == "head" ||
		tag == "title" || tag == "meta" || tag == "link" || tag == "script" || tag == "style" ||
		tag == "form" || tag == "select" || tag == "option" ||
		strings.Contains(tag, "-") || isSVGChildTag(tag) {
		return false
	}
	return true
}

func countTier2StaticHTML(n *jsxNode) int {
	if n == nil || n.isText || n.isExpr || n.isFragment || !isTier2SafeHTMLTag(n.tag) {
		return 0
	}
	cnt := 1
	for _, ch := range n.children {
		if !ch.isText && !ch.isExpr && !ch.isFragment && isTier2SafeHTMLTag(ch.tag) {
			cnt += countTier2StaticHTML(ch)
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
func buildTier2Block(n *jsxNode, hoistedTemplates *[]string, blkID *int) (string, bool) {
	id, vals, ok := buildTier2BlockParts(n, hoistedTemplates, blkID, 2)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%s([%s])", id, strings.Join(vals, ", ")), true
}

func buildTier2BlockParts(n *jsxNode, hoistedTemplates *[]string, blkID *int, minTags int) (string, []string, bool) {
	if n == nil || !isTier2SafeHTMLTag(n.tag) || countTier2StaticHTML(n) < minTags {
		return "", nil, false
	}
	tb := &tier2Builder{
		nextEl:           1,
		hoistedTemplates: hoistedTemplates,
		blkID:            blkID,
	}
	tb.emitElem(n, 0)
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
	if !ok || rowNode == nil || !isTier2SafeHTMLTag(rowNode.tag) {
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
	rowBlkID, rowVals, ok := buildTier2BlockParts(rowNode, tb.hoistedTemplates, tb.blkID, 1)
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

func (tb *tier2Builder) emitElem(n *jsxNode, elIdx int) {
	if tb.aborted {
		return
	}
	if !isTier2SafeHTMLTag(n.tag) {
		tb.aborted = true
		return
	}
	tb.htmlBuf.WriteByte('<')
	tb.htmlBuf.WriteString(n.tag)

	var dynAttrs []jsxAttr
	for _, a := range n.attrs {
		if a.name == "key" {
			continue
		}
		if a.isSpread || a.name == "ref" || a.name == "dangerouslySetInnerHTML" || a.name == "action" || a.name == "formAction" {
			tb.aborted = true
			return
		}
		if a.isBool {
			tb.htmlBuf.WriteByte(' ')
			tb.htmlBuf.WriteString(htmlAttrName(a.name))
		} else if !a.isExpr {
			tb.htmlBuf.WriteByte(' ')
			tb.htmlBuf.WriteString(htmlAttrName(a.name))
			tb.htmlBuf.WriteString(`="`)
			tb.htmlBuf.WriteString(html.EscapeString(a.value))
			tb.htmlBuf.WriteByte('"')
		} else {
			dynAttrs = append(dynAttrs, a)
		}
	}

	for _, a := range dynAttrs {
		if a.name == "className" || a.name == "class" {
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
		} else if isTier2BoolProp(a.name) {
			tb.addOp(elIdx, t2OpProp, strconv.Quote(a.name), a.expr)
		} else {
			tb.addOp(elIdx, t2OpAttr, strconv.Quote(htmlAttrName(a.name)), a.expr)
		}
	}

	if isVoidTag(n.tag) {
		tb.htmlBuf.WriteByte('>')
		return
	}
	tb.htmlBuf.WriteByte('>')

	// Fast path 1: Sole-child keyed `.map()` -> opaque OP_LIST + $reconcile LIS (zero _nnH / morphDOM!).
	if tb.tryEmitListChild(n, elIdx) {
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
		if !ch.isExpr && !ch.isFragment && isTier2SafeHTMLTag(ch.tag) {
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
			tb.emitElem(ch, childIdx)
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
func lowerTier2CompatReturns(src string, hoistedTemplates *[]string, blkID *int) (string, bool) {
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
				if callCode, ok := buildTier2Block(jNode, hoistedTemplates, blkID); ok {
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
