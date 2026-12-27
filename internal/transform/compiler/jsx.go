package compiler

import (
	"fmt"
	"html"
	"sort"
	"strings"
	"unicode"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// jsxNode is a minimal, reviewable AST node for JSX lowering.
type jsxNode struct {
	isText     bool
	isExpr     bool
	isFragment bool
	tag        string
	text       string
	expr       string
	attrs      []jsxAttr
	children   []*jsxNode
}

type jsxAttr struct {
	name     string
	value    string // string literal value (when !isExpr && !isBool)
	expr     string // JS expression (when isExpr)
	isExpr   bool
	isBool   bool
	isSpread bool
}

// lowerContext collects hoisted templates, DOM binding statements, and runtime imports.
type lowerContext struct {
	templates    []string
	bindings     []string
	helpers      map[string]bool
	nextHelpers  map[string]bool
	signals      map[string]string // stateVar -> setter
	memos        map[string]bool
	refs         map[string]bool   // local useRef bindings (guaranteed stable { current } object, 0 bits)
	staticArrays map[string][]staticItem
	propName      string
	propsMap      map[string]string // destructured prop local name -> default expr ("" if none)
	propKeys      map[string]string // destructured prop local name -> external prop key (when renamed)
	propBits      map[string]int    // destructured prop local name -> static bit (1 << i)
	nextPropBit   int               // next available bit index in `_m` for prop-dependent cached memos
	propMemoMasks map[string]int    // prop-derived memo name -> union of prop bits
	propUpdates   []bitUpdate       // DOM updaters triggered via `el.$u(propMask)`
	bit           *bitState         // shared component-level bitmask state (nil or !enabled in legacy $f mode)
	localVars     map[string]bool   // AST-declared local variables in enclosing scope (may hold string tags like `const Tag = "h2"`)
	lucideIcons   map[string]*lucideIconDef // Tier 0 static lucide-react icon geometry map
	nodeID       *int
	tmplID       *int
	isSub        bool
	file         string
	diags        *[]Diagnostic
	usesFrame    *bool
	propDecls     *[]string // hoisted `let _p$N;` declarations so Suspense retries reuse prop objects (e.g. Promise seeds)
	effects       []string  // post-DOM useEffect setups emitted after template cloning & ref assignment
	hoistDisposes []string  // $hoistHead cleanups for stateless AOT components
	hasSubCleanup bool      // true if any non-root descendant in emitRoot can have refs/disposes/components
}

func (c *lowerContext) markFrame() {
	if c.usesFrame != nil {
		*c.usesFrame = true
	}
	c.use("$f")
	c.use("$d")
}

func (c *lowerContext) hasTreeDeps(deps []string) (hasTree bool, boxDeps []string) {
	for _, d := range deps {
		if strings.HasPrefix(c.signals[d], "#") || strings.HasPrefix(c.signals[d], "@") || c.memos[d] {
			hasTree = true
		} else {
			boxDeps = append(boxDeps, d)
		}
	}
	return hasTree, boxDeps
}

func (c *lowerContext) use(helper string) {
	c.helpers[helper] = true
}

func (c *lowerContext) useNext(helper string) {
	if c.nextHelpers != nil {
		c.nextHelpers[helper] = true
	}
}

func (c *lowerContext) nextVar(prefix string) string {
	*c.nodeID++
	return fmt.Sprintf("_%s$%d", prefix, *c.nodeID)
}

func (c *lowerContext) addTemplate(htmlStr string, isSVG bool) string {
	id := fmt.Sprintf("_tmpl$%d", *c.tmplID)
	*c.tmplID++
	c.use("template")
	// Lazy <template> hoisting backed by WeakRef in runtime.js: parses HTML only on first
	// component mount and lets GC reclaim unmounted prototype DOM subtrees.
	if isSVG {
		c.templates = append(c.templates, fmt.Sprintf("const %s = template(%q, true);", id, htmlStr))
	} else {
		c.templates = append(c.templates, fmt.Sprintf("const %s = template(%q);", id, htmlStr))
	}
	return id
}

// parseJSX parses a JSX element or fragment using Microsoft's official TypeScript/tsc AST parser.
func parseJSX(src string) (*jsxNode, int, bool) {
	node, ok := parseJSXViaAST(src)
	if !ok {
		return nil, 0, false
	}
	return node, len(src), true
}

// normalizeJSXText collapses formatting whitespace identically for <template> and SSR.
func normalizeJSXText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		if strings.Contains(raw, "\n") {
			return ""
		}
		return " "
	}
	var b strings.Builder
	inSpace := false
	for _, r := range raw {
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
		} else {
			b.WriteRune(r)
			inSpace = false
		}
	}
	return b.String()
}

// emitRoot lowers a root JSX node into a hoisted <template> + DOM setup statements,
// returning the JS expression producing the DOM node.
func (c *lowerContext) emitRoot(n *jsxNode) string {
	n = foldLucideIconsInTree(n, c.lucideIcons)
	// Real Next.js App Router RootLayout wraps UI in <html><body>...</body></html>.
	// Since <template> strips document-level tags, preserve <html>/<body> attributes on
	// document.documentElement / document.body via applyDocAttrs and unwrap to body's children.
	if n.tag == "html" {
		var bodyNode *jsxNode
		for _, ch := range n.children {
			if ch.tag == "body" {
				bodyNode = ch
				break
			}
		}
		if bodyNode != nil {
			htmlObj := c.emitDocAttrsObject(n.attrs)
			bodyObj := c.emitDocAttrsObject(bodyNode.attrs)
			if htmlObj != "null" || bodyObj != "null" {
				c.use("applyDocAttrs")
				c.bindings = append(c.bindings, fmt.Sprintf("applyDocAttrs(%s, %s);", htmlObj, bodyObj))
			}
			if len(bodyNode.children) == 1 {
				return c.emitRoot(bodyNode.children[0])
			}
			return c.emitRoot(&jsxNode{isFragment: true, children: bodyNode.children})
		}
	}
	if n.isExpr || n.isText {
		return c.emitChildStandalone(n)
	}
	if n.isFragment {
		c.use("fragment")
		var items []string
		for _, ch := range n.children {
			items = append(items, c.emitChildStandalone(ch))
		}
		return fmt.Sprintf("fragment([%s])", strings.Join(items, ", "))
	}
	if isComponentTag(n.tag) {
		if c.isBitMode() {
			rootVar := c.nextVar("el")
			expr := c.emitComponentCall(n)
			c.bindings = append(c.bindings, fmt.Sprintf("let %s: any = (%s); while (%s && %s.$$nn) %s = %s.__nnRender();", rootVar, expr, rootVar, rootVar, rootVar, rootVar))
			tagExpr := c.rewriteExpr(n.tag)
			totalMask, pmExpr := c.buildPerPropMaskExpr(tagExpr, n.attrs)
			if totalMask > 0 {
				uVar := c.nextVar("u")
				c.bindings = append(c.bindings, fmt.Sprintf(
					"const %s = (_cm: number = 0): void => { const _t: any = Array.isArray(%s) ? %s[%s.length - 1] : %s; if (_t && _t.__nnProv && _t.__nnProv.has(%s)) { _t.__nnProv.get(%s)(); return; } if (_t && typeof _t.$u === 'function') { const _pm = %s; if (_pm) _t.$u(_pm); } else if (_t && typeof _t.__nnUpdateProps === 'function') { const _desc: any = (%s); _t.__nnUpdateProps(_desc && _desc.$$nn ? _desc.props : {}); } };",
					uVar, rootVar, rootVar, rootVar, rootVar, tagExpr, tagExpr, pmExpr, expr,
				))
				if c.isSub {
					c.bit.hasDynSubs = true
					c.bindings = append(c.bindings, fmt.Sprintf(
						"const %s_e: [number, (_c?: number) => void] = [%d, %s]; _ds.push(%s_e); if (%s) { const _od = %s.__nnDispose; %s.__nnDispose = (): void => { const _di = _ds.indexOf(%s_e); if (_di >= 0) { const _dl = _ds.pop()!; if (_di < _ds.length) _ds[_di] = _dl; } if (typeof _od === 'function') _od(); }; }",
						uVar, totalMask, uVar, uVar, rootVar, rootVar, rootVar, uVar,
					))
				} else {
					c.bit.domUpdates = append(c.bit.domUpdates, bitUpdate{mask: totalMask, fn: uVar})
				}
			}
			return rootVar
		}
		return c.emitComponentCall(n)
	}

	var htmlBuf strings.Builder
	var walks []string
	rootVar := c.nextVar("el")
	c.hasSubCleanup = false
	c.buildTemplate(n, &htmlBuf, rootVar, &walks, true)

	// Hybrid K = 1 direct createElement fast path: for single-element HTML leaves
	// (0 child elements/anchors, non-SVG, non-custom-element, non-head-hoisted), bypass
	// <template> HTML parsing, cloneNode(true), and prototype DOM retention completely.
	rawHTML := htmlBuf.String()
	directInit, useDirect := buildDirectSingleElement(n, rootVar, rawHTML)
	if useDirect {
		if c.isSub {
			c.bindings = append(c.bindings, fmt.Sprintf("const %s: any = document.createElement(%q);", rootVar, n.tag))
			c.bindings = append(c.bindings, directInit...)
		} else {
			if len(directInit) == 0 {
				c.bindings = append(c.bindings, fmt.Sprintf("const %s: any = $h instanceof Node ? $h : document.createElement(%q);", rootVar, n.tag))
			} else {
				c.bindings = append(c.bindings, fmt.Sprintf("let %s: any = $h instanceof Node ? $h : null; if (!%s) { %s = document.createElement(%q); %s }", rootVar, rootVar, rootVar, n.tag, strings.Join(directInit, " ")))
			}
			if !c.isBitMode() && c.usesFrame != nil && *c.usesFrame {
				c.use("$d")
				c.bindings = append(c.bindings, fmt.Sprintf("%s.__nnDispose = (): void => $d($);", rootVar))
			}
		}
	} else {
		// Bare SVG child tags (e.g. <defs>, <g>, <rect>, <pattern>, <linearGradient>) must be
		// wrapped in <svg> inside <template> so the HTML5 parser enters foreign SVG namespace
		// and preserves camelCase SVG attributes (patternUnits, viewBox, etc.).
		cloneExpr := ""
		if isSVGChildTag(n.tag) {
			tmplID := c.addTemplate("<svg>"+rawHTML+"</svg>", true)
			cloneExpr = fmt.Sprintf("%s()", tmplID)
		} else {
			tmplID := c.addTemplate(rawHTML, false)
			cloneExpr = fmt.Sprintf("%s()", tmplID)
		}
		// Unified CSR + Hydration: top-level component root attaches to $h ONLY when $h is a real
		// DOM Node (never when third-party callbacks like Recharts `shape(props, index)` pass a
		// non-Node 2nd argument); nested branches always clone.
		if c.isSub {
			c.bindings = append(c.bindings, fmt.Sprintf("const %s: any = %s;", rootVar, cloneExpr))
		} else {
			c.bindings = append(c.bindings, fmt.Sprintf("const %s: any = $h instanceof Node ? $h : %s;", rootVar, cloneExpr))
			if !c.isBitMode() && c.usesFrame != nil && *c.usesFrame {
				c.use("$d")
				c.bindings = append(c.bindings, fmt.Sprintf("%s.__nnDispose = (): void => $d($);", rootVar))
			}
		}
	}
	c.bindings = append(c.bindings, walks...)
	if shouldHoistHead(n.tag, n.attrs) {
		c.use("$hoistHead")
		hcVar := c.nextVar("hc")
		phVar := c.nextVar("ph")
		disp := fmt.Sprintf("if (typeof %s === 'function') %s();", hcVar, hcVar)
		c.bindings = append(c.bindings,
			fmt.Sprintf("const %s = $hoistHead(%s);", hcVar, rootVar),
			fmt.Sprintf("const %s: any = document.createComment('');", phVar),
		)
		if c.isBitMode() && !c.isSub {
			c.bit.disposes = append(c.bit.disposes, disp)
		} else {
			c.bindings = append(c.bindings, fmt.Sprintf("%s.__nnDispose = (): void => { %s };", phVar, disp))
		}
		rootVar = phVar
	}
	if !c.isSub && !c.isBitMode() && len(c.hoistDisposes) > 0 {
		c.bindings = append(c.bindings, fmt.Sprintf(
			"{ const _od = %s.__nnDispose; %s.__nnDispose = (): void => { %s if (typeof _od === 'function') _od(); }; }",
			rootVar, rootVar, strings.Join(c.hoistDisposes, " "),
		))
	}
	if !c.hasSubCleanup && len(n.children) > 0 {
		c.bindings = append(c.bindings, fmt.Sprintf("%s.__nnLeaf = 1;", rootVar))
	}
	return rootVar
}

func buildDirectSingleElement(n *jsxNode, elVar, rawHTML string) ([]string, bool) {
	if n == nil || n.isText || n.isExpr || n.isFragment || isComponentTag(n.tag) {
		return nil, false
	}
	if n.tag == "svg" || n.tag == "math" || isSVGChildTag(n.tag) || strings.Contains(n.tag, "-") || shouldHoistHead(n.tag, n.attrs) {
		return nil, false
	}
	expectedLT := 2
	if isVoidTag(n.tag) {
		expectedLT = 1
	}
	if strings.Count(rawHTML, "<") != expectedLT {
		return nil, false
	}
	var stmts []string
	for _, a := range n.attrs {
		if a.name == "key" || a.isExpr || a.isSpread {
			continue
		}
		attrName := htmlAttrName(a.name)
		if a.isBool {
			stmts = append(stmts, fmt.Sprintf("%s.setAttribute(%q, '');", elVar, attrName))
		} else if attrName == "class" {
			stmts = append(stmts, fmt.Sprintf("%s.className = %q;", elVar, a.value))
		} else if attrName == "id" {
			stmts = append(stmts, fmt.Sprintf("%s.id = %q;", elVar, a.value))
		} else {
			stmts = append(stmts, fmt.Sprintf("%s.setAttribute(%q, %q);", elVar, attrName, a.value))
		}
	}
	if !isVoidTag(n.tag) {
		openEnd := strings.IndexByte(rawHTML, '>')
		closeStart := strings.LastIndexByte(rawHTML, '<')
		if openEnd >= 0 && closeStart > openEnd+1 {
			txt := html.UnescapeString(rawHTML[openEnd+1 : closeStart])
			stmts = append(stmts, fmt.Sprintf("%s.textContent = %q;", elVar, txt))
		}
	}
	return stmts, true
}

func isSVGChildTag(tag string) bool {
	switch tag {
	case "g", "defs", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon",
		"text", "tspan", "linearGradient", "radialGradient", "stop", "pattern", "clipPath",
		"mask", "symbol", "use", "filter", "foreignObject", "image",
		"feGaussianBlur", "feDisplacementMap", "feColorMatrix", "feBlend", "feComposite",
		"feMerge", "feMergeNode", "feOffset", "feFlood":
		return true
	}
	return false
}

func (c *lowerContext) emitChildStandalone(n *jsxNode) string {
	if n.isText {
		return fmt.Sprintf("document.createTextNode(%q)", n.text)
	}
	if n.isExpr {
		if c.isBitMode() && len(c.collectDeps(n.expr)) > 0 {
			aVar := c.nextVar("a")
			fVar := c.nextVar("fr")
			var walks []string
			sub := c.childContext()
			sub.emitDynamicChild(aVar, n.expr, &walks, anchorBefore, false)
			c.templates = append(c.templates, sub.templates...)
			return fmt.Sprintf("(() => { const %s = document.createDocumentFragment(); const %s = document.createComment(''); %s.append(%s); %s return %s; })()",
				fVar, aVar, fVar, aVar, strings.Join(walks, " "), fVar)
		}
		c.use("toNodes")
		c.use("fragment")
		rewritten := c.rewriteExpr(n.expr)
		return fmt.Sprintf("(() => { const _ns = toNodes(%s); return _ns.length === 1 ? _ns[0] : fragment(_ns); })()", rewritten)
	}
	sub := c.childContext()
	root := sub.emitRoot(n)
	c.templates = append(c.templates, sub.templates...)
	if len(sub.bindings) > 0 {
		return fmt.Sprintf("(() => { %s return %s; })()", strings.Join(sub.bindings, " "), root)
	}
	return root
}

func (c *lowerContext) emitComponentCall(n *jsxNode) string {
	var props []string
	for _, a := range n.attrs {
		if a.name == "key" {
			continue
		}
		if a.isSpread {
			props = append(props, "..."+c.rewriteExpr(a.expr))
		} else if a.isBool {
			props = append(props, fmt.Sprintf("%s: true", propKey(a.name)))
		} else if a.isExpr {
			rewritten := c.rewriteExpr(a.expr)
			if !isStaticInlineHandler(a) && (len(c.collectDeps(a.expr)) > 0 || c.propMaskForExpr(a.expr) > 0) {
				props = append(props, fmt.Sprintf("get %s() { return %s; }", propKey(a.name), rewritten))
			} else {
				props = append(props, fmt.Sprintf("%s: %s", propKey(a.name), rewritten))
			}
		} else {
			props = append(props, fmt.Sprintf("%s: %q", propKey(a.name), a.value))
		}
	}
	var propsExpr string
	if len(n.children) > 0 {
		var chExprs []string
		for _, ch := range n.children {
			chExprs = append(chExprs, c.emitChildStandalone(ch))
		}
		var chBody string
		if len(chExprs) == 1 {
			chBody = chExprs[0]
		} else {
			chBody = "[" + strings.Join(chExprs, ", ") + "]"
		}
		// Lazy $$nn descriptor ensures children evaluate ONLY once the enclosing
		// Context.Provider has set `_value`. Never cache the returned DocumentFragment
		// because appending a DocumentFragment empties it on first mount, which would
		// wipe out children on subsequent compat re-renders (e.g. InputOTP / Radix).
		props = append(props, fmt.Sprintf("children: { $$nn: true, __nnRender(): any { return %s; } }", chBody))
	}
	propsExpr = fmt.Sprintf("{ %s }", strings.Join(props, ", "))
	if c.localVars[n.tag] {
		c.use("dynTag")
		tagExpr := c.rewriteExpr(n.tag)
		if c.propDecls != nil && len(n.attrs) > 0 {
			pVar := c.nextVar("p")
			*c.propDecls = append(*c.propDecls, fmt.Sprintf("let %s: any;", pVar))
			return fmt.Sprintf("dynTag(%s, %s ?? (%s = %s))", tagExpr, pVar, pVar, propsExpr)
		}
		return fmt.Sprintf("dynTag(%s, %s)", tagExpr, propsExpr)
	}
	tagExpr := c.rewriteExpr(n.tag)
	// Cache component props object in enclosing component scope so Suspense retries
	// pass the exact same prop references (e.g. Promise seeds for React 19 `use()`).
	callWrap := func(pArg string) string {
		return fmt.Sprintf("((_t: any, _p: any) => typeof _t === 'function' && !_t.__nnNative && typeof (globalThis as any).__nnCompatCall === 'function' ? (globalThis as any).__nnCompatCall(_t, _p) : _t(_p))(%s, %s)", tagExpr, pArg)
	}
	if c.propDecls != nil && len(n.attrs) > 0 {
		pVar := c.nextVar("p")
		*c.propDecls = append(*c.propDecls, fmt.Sprintf("let %s: any;", pVar))
		return callWrap(fmt.Sprintf("%s ?? (%s = %s)", pVar, pVar, propsExpr))
	}
	return callWrap(propsExpr)
}

const (
	anchorBefore        = 0 // insert before targetVar (fixed sibling Element or fallback <!> comment)
	anchorContainerSole = 1 // targetVar is parent container AND sole child (safe for textContent="" / replaceChildren)
	anchorContainerEnd  = 2 // targetVar is parent container AND last child after preceding siblings (append only, never wipe container)
)

// buildTemplate emits static HTML into htmlBuf and appends DOM walk/binding statements into walks.
func (c *lowerContext) buildTemplate(n *jsxNode, htmlBuf *strings.Builder, elVar string, walks *[]string, isRoot bool) {
	if isComponentTag(n.tag) || n.isFragment {
		htmlBuf.WriteString("<!>")
		c.use("when")
		var childExpr string
		if n.isFragment {
			childExpr = c.emitRoot(n)
		} else {
			childExpr = c.emitComponentCall(n)
		}
		*walks = append(*walks, fmt.Sprintf("when(%s, () => true, () => %s);", elVar, childExpr))
		return
	}

	htmlBuf.WriteByte('<')
	htmlBuf.WriteString(n.tag)

	// Static attributes go directly inside the <template> string for fastest parsing.
	var dynAttrs []jsxAttr
	for _, a := range n.attrs {
		if a.name == "key" {
			continue
		}
		if a.isBool {
			htmlBuf.WriteByte(' ')
			htmlBuf.WriteString(htmlAttrName(a.name))
		} else if !a.isExpr && !a.isSpread {
			htmlBuf.WriteByte(' ')
			htmlBuf.WriteString(htmlAttrName(a.name))
			htmlBuf.WriteString(`="`)
			htmlBuf.WriteString(html.EscapeString(a.value))
			htmlBuf.WriteByte('"')
		} else {
			dynAttrs = append(dynAttrs, a)
		}
	}

	// For `<form>`, allocate a shared `$formCtx` cell so any descendant calling
	// `useFormStatus()` subscribes to live submission status from either `<form action={fn}>`
	// or a descendant `<button formAction={fn}>`.
	formCellVar := ""
	if strings.EqualFold(n.tag, "form") {
		c.use("$formCtx")
		formCellVar = c.nextVar("fc")
		*walks = append(*walks, fmt.Sprintf("const %s: any = { v: $formCtx._value, s: new Set() }; (%s as any).$$nnFormCell = %s; $formCtx._cellStack.push(%s);", formCellVar, elVar, formCellVar, formCellVar))
	}

	if !isRoot {
		if shouldHoistHead(n.tag, n.attrs) {
			c.hasSubCleanup = true
		}
		for _, a := range dynAttrs {
			if a.name == "ref" || a.isSpread {
				c.hasSubCleanup = true
				break
			}
		}
	}

	if isVoidTag(n.tag) {
		htmlBuf.WriteByte('>')
	} else {
		htmlBuf.WriteByte('>')
		// Fast path: if ALL children of this element are static text + coalescable reactive
		// text expressions (e.g. `<p>This is a str {v1} {v2}</p>`), emit zero `<!>` markers
		// and update the element's single native Text node via `el.textContent = \`...\``.
		if formCellVar == "" && len(n.children) > 0 && c.allCoalescableText(n.children) {
			htmlBuf.WriteString("</")
			htmlBuf.WriteString(n.tag)
			htmlBuf.WriteByte('>')
			c.emitCoalescedTextBinding(elVar+".textContent", n.children, walks)
			for _, a := range dynAttrs {
				c.emitDynamicAttr(elVar, n.tag, n.attrs, a, walks)
			}
			return
		}

		// Anchorless single-child container fast-path: when an element's ONLY child is a single
		// dynamic expression (loop, conditional, reactive value, or static slot) with zero
		// adjacent siblings, emit NO `<!>` comment node — bind directly to the container element!
		if formCellVar == "" && len(n.children) == 1 && n.children[0].isExpr {
			ch := n.children[0]
			if _, ok := c.tryUnrollStaticMap(ch.expr, htmlBuf); ok {
				htmlBuf.WriteString("</")
				htmlBuf.WriteString(n.tag)
				htmlBuf.WriteByte('>')
				for _, a := range dynAttrs {
					c.emitDynamicAttr(elVar, n.tag, n.attrs, a, walks)
				}
				return
			}
			htmlBuf.WriteString("</")
			htmlBuf.WriteString(n.tag)
			htmlBuf.WriteByte('>')
			c.hasSubCleanup = true
			c.emitDynamicChild(elVar, ch.expr, walks, anchorContainerSole, false)
			for _, a := range dynAttrs {
				c.emitDynamicAttr(elVar, n.tag, n.attrs, a, walks)
			}
			return
		}

		// Plan child slots first so we know which dynamic slots can anchor directly on a fixed
		// next sibling element or at the end of the parent container — emitting ZERO `<!>` comments
		// unless a dynamic slot is immediately followed by another dynamic/coalesced slot.
		type childSlot struct {
			node           *jsxNode
			coalescedRun   []*jsxNode
			isStaticEl     bool
			isDynamic      bool
			emitsDOM       bool
			domVar         string
			subWalks       []string
			anchorMode     int
			anchorSlotIdx  int // >= 0 when anchored on a fixed next sibling slot
			isFixedSibling bool
		}
		var slots []childSlot
		for ci := 0; ci < len(n.children); ci++ {
			ch := n.children[ci]
			if ch.isText || (ch.isExpr && c.isCoalescableTextExpr(ch.expr)) {
				end := ci
				exprCount := 0
				for end < len(n.children) {
					cand := n.children[end]
					if cand.isText {
						end++
					} else if cand.isExpr && c.isCoalescableTextExpr(cand.expr) {
						exprCount++
						end++
					} else {
						break
					}
				}
				if exprCount > 0 && end-ci >= 2 {
					slots = append(slots, childSlot{
						node:         &jsxNode{isExpr: true},
						coalescedRun: n.children[ci:end],
						emitsDOM:     true,
					})
					ci = end - 1
					continue
				}
			}
			if ch.isText {
				slots = append(slots, childSlot{node: ch, emitsDOM: true})
				continue
			}
			if ch.isExpr || isComponentTag(ch.tag) || ch.isFragment {
				slots = append(slots, childSlot{node: ch, isDynamic: true, anchorSlotIdx: -1})
				continue
			}
			slots = append(slots, childSlot{node: ch, isStaticEl: true, emitsDOM: true})
		}

		// Decide anchor strategy for every dynamic slot:
		// 1. Sole slot -> anchorContainerSole (0 comments)
		// 2. Next slot is a fixed static HTML element -> anchorBefore on next slot's DOM var (0 comments!)
		// 3. Last slot -> anchorContainerEnd on parent elVar (0 comments!)
		// 4. Otherwise (adjacent dynamic/coalesced slot) -> single fallback <!> comment.
		for si := range slots {
			if !slots[si].isDynamic {
				continue
			}
			if len(slots) == 1 {
				slots[si].anchorMode = anchorContainerSole
				slots[si].emitsDOM = false
			} else if si+1 < len(slots) && slots[si+1].isStaticEl {
				slots[si].anchorMode = anchorBefore
				slots[si].anchorSlotIdx = si + 1
				slots[si].isFixedSibling = true
				slots[si].emitsDOM = false
			} else if si == len(slots)-1 {
				slots[si].anchorMode = anchorContainerEnd
				slots[si].emitsDOM = false
			} else {
				slots[si].anchorMode = anchorBefore
				slots[si].emitsDOM = true
			}
		}

		// Emit static template HTML and record exact DOM child positions for Pass 1 walks.
		type domEntry struct {
			slotIdx     int
			varName     string
			isElem      bool
			unknownElem bool
		}
		var domEntries []domEntry
		for si := range slots {
			sl := &slots[si]
			if sl.coalescedRun != nil {
				htmlBuf.WriteString("<!>")
				sl.domVar = c.nextVar("t")
				domEntries = append(domEntries, domEntry{slotIdx: si, varName: sl.domVar})
				continue
			}
			if sl.node.isText {
				htmlBuf.WriteString(html.EscapeString(sl.node.text))
				domEntries = append(domEntries, domEntry{slotIdx: si, varName: ""})
				continue
			}
			if sl.isDynamic {
				if sl.node.isExpr {
					// Compile-time static loop unrolling: lay non-state .map() directly inside <template>!
					if nEmitted, ok := c.tryUnrollStaticMap(sl.node.expr, htmlBuf); ok {
						sl.isDynamic = false
						sl.node = &jsxNode{isText: true}
						for k := 0; k < nEmitted; k++ {
							domEntries = append(domEntries, domEntry{slotIdx: si, varName: "", unknownElem: true})
						}
						continue
					}
				}
				if sl.emitsDOM {
					htmlBuf.WriteString("<!>")
					if sl.node.isExpr && !isMapExpr(sl.node.expr) && !isConditionalExpr(sl.node.expr) {
						sl.domVar = c.nextVar("t")
					} else {
						sl.domVar = c.nextVar("a")
					}
					domEntries = append(domEntries, domEntry{slotIdx: si, varName: sl.domVar})
				}
				continue
			}
			// Static HTML element
			sl.domVar = c.nextVar("el")
			var subWalks []string
			c.buildTemplate(sl.node, htmlBuf, sl.domVar, &subWalks, false)
			sl.subWalks = subWalks
			domEntries = append(domEntries, domEntry{slotIdx: si, varName: sl.domVar, isElem: true})
		}
		htmlBuf.WriteString("</")
		htmlBuf.WriteString(n.tag)
		htmlBuf.WriteByte('>')

		// Pass 1: Emit ALL DOM path walks FIRST while the cloned template tree is untouched.
		// Prefer firstElementChild/nextElementSibling for element-only hops (12% faster than
		// firstChild/nextSibling and 2.0x faster than childNodes[N]).
		if len(domEntries) > 0 {
			var prevVar string
			prevIdx := -1
			var prevElemVar string
			seenUnknownElem := false
			elemCount := 0
			for domIdx, de := range domEntries {
				if de.unknownElem {
					seenUnknownElem = true
					prevElemVar = ""
					continue
				}
				if de.varName != "" {
					var pathExpr string
					if de.isElem && !seenUnknownElem {
						if elemCount == 0 {
							pathExpr = elVar + ".firstElementChild"
						} else if prevElemVar != "" {
							pathExpr = prevElemVar + ".nextElementSibling"
						}
					}
					if pathExpr == "" {
						if domIdx == 0 {
							pathExpr = elVar + ".firstChild"
						} else if prevVar != "" && domIdx-prevIdx <= 6 {
							pathExpr = prevVar + strings.Repeat(".nextSibling", domIdx-prevIdx)
						} else if domIdx <= 4 {
							pathExpr = elVar + ".firstChild" + strings.Repeat(".nextSibling", domIdx)
						} else {
							pathExpr = fmt.Sprintf("%s.childNodes[%d]", elVar, domIdx)
						}
					}
					*walks = append(*walks, fmt.Sprintf("const %s: any = %s;", de.varName, pathExpr))
					prevVar = de.varName
					prevIdx = domIdx
					if de.isElem {
						prevElemVar = de.varName
						elemCount++
					}
				} else if de.isElem {
					prevElemVar = ""
					elemCount++
				}
			}
		}

		// Pass 2: Now that every DOM handle is captured, emit nested walks, replaceWith, and bindings.
		for si := range slots {
			sl := &slots[si]
			ch := sl.node
			if len(sl.subWalks) > 0 {
				*walks = append(*walks, sl.subWalks...)
			} else if sl.coalescedRun != nil {
				txtVar := c.nextVar("txt")
				*walks = append(*walks, fmt.Sprintf("const %s: Text = document.createTextNode(\"\"); %s.replaceWith(%s);", txtVar, sl.domVar, txtVar))
				c.emitCoalescedTextBinding(txtVar+".data", sl.coalescedRun, walks)
			} else if sl.isDynamic {
				c.hasSubCleanup = true
				targetVar := sl.domVar
				if sl.anchorMode == anchorContainerSole || sl.anchorMode == anchorContainerEnd {
					targetVar = elVar
				} else if sl.anchorSlotIdx >= 0 {
					targetVar = slots[sl.anchorSlotIdx].domVar
				}
				if ch.isExpr {
					c.emitDynamicChild(targetVar, ch.expr, walks, sl.anchorMode, sl.isFixedSibling)
				} else if isComponentTag(ch.tag) || ch.isFragment {
					var attrDeps []string
					var reactiveProps []string
					if isComponentTag(ch.tag) {
						seenDep := map[string]bool{}
						for _, a := range ch.attrs {
							if !a.isExpr || isStaticInlineHandler(a) {
								continue
							}
							ad := c.collectDeps(a.expr)
							if len(ad) > 0 {
								reactiveProps = append(reactiveProps, a.name)
								for _, d := range ad {
									if !seenDep[d] {
										seenDep[d] = true
										attrDeps = append(attrDeps, d)
									}
								}
							}
						}
					}
					sub := c.childContext()
					if len(attrDeps) > 0 {
						sub.propDecls = nil
					}
					var expr string
					if isComponentTag(ch.tag) && len(attrDeps) > 0 {
						expr = sub.emitComponentCall(ch)
					} else {
						expr = sub.emitRoot(ch)
					}
					c.templates = append(c.templates, sub.templates...)
					if len(sub.bindings) > 0 {
						*walks = append(*walks, sub.bindings...)
					}
					isCont := sl.anchorMode == anchorContainerSole || sl.anchorMode == anchorContainerEnd
					if len(attrDeps) > 0 {
						nsVar := c.nextVar("cn")
						tagExpr := c.rewriteExpr(ch.tag)
						var pmParts []string
						for _, pn := range reactiveProps {
							pmParts = append(pmParts, fmt.Sprintf("((%s as any)?.$m?.[%q] || 0)", tagExpr, pn))
						}
						pmExpr := "0"
						if len(pmParts) > 0 {
							pmExpr = strings.Join(pmParts, " | ")
						}
						c.use("toNodes")
						mountStmt := fmt.Sprintf("if (%s.parentNode && _ns.length > 0) { %s = _ns; if ((%s as any)?.__nnNative) %s_n = true; %s.before(..._ns); }", targetVar, nsVar, tagExpr, nsVar, targetVar)
						if isCont {
							if sl.anchorMode == anchorContainerSole {
								mountStmt = fmt.Sprintf("if (_ns.length > 0) { %s = _ns; if ((%s as any)?.__nnNative) %s_n = true; %s.replaceChildren(..._ns); }", nsVar, tagExpr, nsVar, targetVar)
							} else {
								mountStmt = fmt.Sprintf("if (_ns.length > 0) { %s = _ns; if ((%s as any)?.__nnNative) %s_n = true; %s.append(..._ns); }", nsVar, tagExpr, nsVar, targetVar)
							}
						}
						if c.isBitMode() {
							c.use("$unmount")
							_, exactPmExpr := c.buildPerPropMaskExpr(tagExpr, ch.attrs)
							*walks = append(*walks, fmt.Sprintf("let %s: Node[] = []; let %s_n = false;", nsVar, nsVar))
							fnBody := fmt.Sprintf(
								"const _last: any = %s.length > 0 ? %s[%s.length - 1] : null; if (_last && _last.__nnProv && _last.__nnProv.has(%s)) { _last.__nnProv.get(%s)(); return; } if (_last && typeof _last.$u === 'function') { const _pm = _cm ? (%s) : (%s); if (_pm) _last.$u(_pm); return; } if (%s_n) return; if (_last && typeof _last.__nnUpdateProps === 'function') { const _desc: any = (%s); _last.__nnUpdateProps(_desc && _desc.$$nn ? _desc.props : {}); return; } for (let _i = 0; _i < %s.length; _i++) $unmount(%s[_i]); %s = []; let _r: any = (%s); const _ns = toNodes(_r); %s",
								nsVar, nsVar, nsVar, tagExpr, tagExpr, exactPmExpr, pmExpr, nsVar, expr, nsVar, nsVar, nsVar, expr, mountStmt,
							)
							c.emitBitWatch(attrDeps, fnBody, walks)
							dispStmt := fmt.Sprintf("for (let _i = 0; _i < %s.length; _i++) $unmount(%s[_i]); %s = [];", nsVar, nsVar, nsVar)
							if c.isSub {
								c.use("onCleanup")
								*walks = append(*walks, fmt.Sprintf("onCleanup(() => { %s });", dispStmt))
							} else {
								c.bit.disposes = append(c.bit.disposes, dispStmt)
							}
						} else {
							c.markFrame()
							c.use("$w")
							c.use("untrack")
							c.use("$unmount")
							var depReads []string
							for _, d := range attrDeps {
								if slot, ok := c.signals[d]; ok && strings.HasPrefix(slot, "#") {
									c.use("$g")
									depReads = append(depReads, fmt.Sprintf("$g($, %s);", slot[1:]))
								}
							}
							*walks = append(*walks, fmt.Sprintf(
								"let %s: Node[] = []; let %s_n = false; $w($, () => { %s untrack(() => { const _last: any = %s.length > 0 ? %s[%s.length - 1] : null; if (_last && typeof _last.$u === 'function') { const _pm = %s; if (_pm) _last.$u(_pm); return; } if (%s_n) return; if (_last && typeof _last.__nnUpdateProps === 'function') { const _desc: any = (%s); _last.__nnUpdateProps(_desc && _desc.$$nn ? _desc.props : {}); return; } for (let _i = 0; _i < %s.length; _i++) $unmount(%s[_i]); %s = []; let _r: any = (%s); const _ns = toNodes(_r); %s }); }); $.c.push(() => { for (let _i = 0; _i < %s.length; _i++) $unmount(%s[_i]); });",
								nsVar, nsVar, strings.Join(depReads, " "), nsVar, nsVar, nsVar, pmExpr, nsVar, expr, nsVar, nsVar, nsVar, expr, mountStmt, nsVar, nsVar,
							))
						}
					} else {
						c.use("toNodes")
						rVar := c.nextVar("r")
						if isCont {
							*walks = append(*walks, fmt.Sprintf("let %s: any = (%s); if (%s && typeof %s.then === 'function') { %s.then((_x: any) => { const _ns = toNodes(_x); if (_ns.length > 0) %s.append(..._ns); }); } else { const _ns = toNodes(%s); if (_ns.length > 0) %s.append(..._ns); }",
								rVar, expr, rVar, rVar, rVar, targetVar, rVar, targetVar))
						} else if sl.isFixedSibling {
							*walks = append(*walks, fmt.Sprintf("let %s: any = (%s); if (%s && typeof %s.then === 'function') { %s.then((_x: any) => { const _ns = toNodes(_x); if (%s.parentNode && _ns.length > 0) %s.before(..._ns); }); } else { const _ns = toNodes(%s); if (_ns.length > 0) %s.before(..._ns); }",
								rVar, expr, rVar, rVar, rVar, targetVar, targetVar, rVar, targetVar))
						} else {
							*walks = append(*walks, fmt.Sprintf("let %s: any = (%s); if (%s && typeof %s.then === 'function') { %s.then((_x: any) => { const _ns = toNodes(_x); if (%s.parentNode && _ns.length > 0) %s.replaceWith(..._ns); }); } else { const _ns = toNodes(%s); if (_ns.length > 0) %s.replaceWith(..._ns); else %s.remove(); }",
								rVar, expr, rVar, rVar, rVar, targetVar, targetVar, rVar, targetVar, targetVar))
						}
					}
				}
			}
		}
	}

	if formCellVar != "" {
		*walks = append(*walks, "$formCtx._cellStack.pop();")
	}

	// Emit dynamic attributes, events, refs, and spreads for this element.
	for _, a := range dynAttrs {
		if formCellVar != "" && a.name == "action" {
			c.use("$formAct")
			rewritten := c.rewriteExpr(a.expr)
			applyAct := fmt.Sprintf("$formAct(%s, %s, %s);", elVar, rewritten, formCellVar)
			deps := c.collectDeps(a.expr)
			if len(deps) > 0 {
				hasTree, boxDeps := c.hasTreeDeps(deps)
				if c.isBitMode() && hasTree {
					c.emitBitWatch(deps, applyAct, walks)
				} else if hasTree && len(boxDeps) == 0 {
					c.markFrame()
					c.use("$w")
					*walks = append(*walks, fmt.Sprintf("$w($, () => { %s });", applyAct))
				} else {
					*walks = append(*walks, applyAct)
				}
			} else if pm := c.propMaskForExpr(a.expr); !c.isSub && pm > 0 {
				*walks = append(*walks, applyAct)
				c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, body: applyAct})
			} else {
				*walks = append(*walks, applyAct)
			}
			continue
		}
		if !isRoot && (a.name == "ref" || a.isSpread) {
			c.hasSubCleanup = true
		}
		c.emitDynamicAttr(elVar, n.tag, n.attrs, a, walks)
	}
	if !isRoot && shouldHoistHead(n.tag, n.attrs) {
		c.hasSubCleanup = true
		c.use("$hoistHead")
		hcVar := c.nextVar("hc")
		*walks = append(*walks, fmt.Sprintf("const %s = $hoistHead(%s);", hcVar, elVar))
		disp := fmt.Sprintf("if (typeof %s === 'function') %s();", hcVar, hcVar)
		if c.isBitMode() && !c.isSub {
			c.bit.disposes = append(c.bit.disposes, disp)
		} else if !c.isSub {
			c.hoistDisposes = append(c.hoistDisposes, disp)
		} else {
			c.use("onCleanup")
			*walks = append(*walks, fmt.Sprintf("onCleanup(() => { %s });", disp))
		}
	}
}

func shouldHoistHead(tag string, attrs []jsxAttr) bool {
	t := strings.ToLower(tag)
	if t != "title" && t != "meta" && t != "link" && t != "style" && t != "script" {
		return false
	}
	hasHref := false
	hasPrec := false
	hasAsync := false
	hasSrc := false
	for _, a := range attrs {
		switch a.name {
		case "itemProp", "itemprop":
			return false
		case "href":
			hasHref = true
		case "precedence":
			hasPrec = true
		case "async":
			hasAsync = true
		case "src":
			hasSrc = true
		}
	}
	if t == "style" {
		return hasHref && hasPrec
	}
	if t == "script" {
		return hasAsync && hasSrc
	}
	return true
}

func (c *lowerContext) isCoalescableTextExpr(rawExpr string) bool {
	trimmed := strings.TrimSpace(rawExpr)
	if trimmed == "" || trimmed == "children" || strings.HasSuffix(trimmed, ".children") {
		return false
	}
	if isMapExpr(trimmed) || isConditionalExpr(trimmed) {
		return false
	}
	return len(c.collectDeps(trimmed)) > 0
}

func (c *lowerContext) allCoalescableText(children []*jsxNode) bool {
	hasExpr := false
	for _, ch := range children {
		if ch.isText {
			continue
		}
		if ch.isExpr && c.isCoalescableTextExpr(ch.expr) {
			hasExpr = true
			continue
		}
		return false
	}
	return hasExpr
}

func escapeTemplateChunk(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "`", "\\`")
	s = strings.ReplaceAll(s, "${", `\${`)
	return s
}

func isStringOrTemplateLit(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return false
	}
	return (s[0] == '`' && s[len(s)-1] == '`') ||
		(s[0] == '"' && s[len(s)-1] == '"') ||
		(s[0] == '\'' && s[len(s)-1] == '\'')
}

func (c *lowerContext) emitCoalescedTextBinding(targetLHS string, run []*jsxNode, walks *[]string) {
	seenDep := map[string]bool{}
	var deps []string
	var rhs string
	if len(run) == 1 && run[0].isExpr {
		rewritten := c.rewriteExpr(run[0].expr)
		for _, d := range c.collectDeps(run[0].expr) {
			if !seenDep[d] {
				seenDep[d] = true
				deps = append(deps, d)
			}
		}
		if isStringOrTemplateLit(rewritten) {
			rhs = rewritten
		} else {
			rhs = fmt.Sprintf("`${(%s) ?? \"\"}`", rewritten)
		}
	} else {
		var tmpl strings.Builder
		tmpl.WriteByte('`')
		for _, ch := range run {
			if ch.isText {
				tmpl.WriteString(escapeTemplateChunk(ch.text))
			} else if ch.isExpr {
				rewritten := c.rewriteExpr(ch.expr)
				if isStringOrTemplateLit(rewritten) {
					tmpl.WriteString("${")
					tmpl.WriteString(rewritten)
					tmpl.WriteByte('}')
				} else {
					tmpl.WriteString("${(")
					tmpl.WriteString(rewritten)
					tmpl.WriteString(") ?? \"\"}")
				}
				for _, d := range c.collectDeps(ch.expr) {
					if !seenDep[d] {
						seenDep[d] = true
						deps = append(deps, d)
					}
				}
			}
		}
		tmpl.WriteByte('`')
		rhs = tmpl.String()
	}
	assign := fmt.Sprintf("%s = %s;", targetLHS, rhs)
	hasTree, boxDeps := c.hasTreeDeps(deps)
	if c.isBitMode() && hasTree {
		c.emitBitWatch(deps, assign, walks)
		return
	}
	if hasTree && len(boxDeps) == 0 {
		c.markFrame()
		c.use("$w")
		*walks = append(*walks, fmt.Sprintf("$w($, () => { %s });", assign))
		return
	}
	uVar := c.nextVar("u")
	*walks = append(*walks, fmt.Sprintf("const %s = (): void => { %s };", uVar, assign))
	for _, d := range boxDeps {
		*walks = append(*walks, fmt.Sprintf("%s.s.add(%s);", d, uVar))
	}
	if hasTree {
		c.markFrame()
		c.use("$w")
		*walks = append(*walks, fmt.Sprintf("$w($, %s);", uVar))
	} else {
		*walks = append(*walks, fmt.Sprintf("%s();", uVar))
	}
}

func (c *lowerContext) emitDynamicChild(targetVar, rawExpr string, walks *[]string, anchorMode int, isFixedSibling bool) {
	if emitted, ok := c.tryLowerMap(targetVar, rawExpr, anchorMode); ok {
		*walks = append(*walks, emitted)
		return
	}
	isContainer := anchorMode == anchorContainerSole || anchorMode == anchorContainerEnd
	if emitted, ok := c.tryLowerConditional(targetVar, rawExpr, isContainer); ok {
		*walks = append(*walks, emitted)
		return
	}
	rewritten := c.rewriteExpr(rawExpr)
	deps := c.collectDeps(rawExpr)
	if len(deps) == 0 {
		// Borrowed parent signal classification: if this expression reads a non-children prop
		// (`$p.x` or destructured prop), run inside a zero-frame `$w(null, ...)` so if the parent
		// passed a reactive getter (`get x() { return $g(parentFrame, slot); }`), this DOM slot
		// subscribes DIRECTLY to the parent's state frame with ZERO child slots allocated!
		// If the parent passed a static literal, `$w` detects 0 deps and drops itself immediately.
		if c.isBorrowedPropExpr(rawExpr) {
			c.use("insert")
			insVar := c.nextVar("ins")
			if pm := c.propMaskForExpr(rawExpr); !c.isSub && pm > 0 {
				uVar := c.nextVar("u")
				*walks = append(*walks, fmt.Sprintf("const %s: Node[] = []; const %s = (): void => { insert(%s, (%s), %s, %d); }; %s();", insVar, uVar, targetVar, rewritten, insVar, anchorMode, uVar))
				c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, fn: uVar})
				return
			}
			c.use("$w")
			*walks = append(*walks, fmt.Sprintf("const %s: Node[] = []; $w(null, () => { insert(%s, (%s), %s, %d); });", insVar, targetVar, rewritten, insVar, anchorMode))
			return
		}
		// Non-reactive slot: materialize lazy $$nn compat elements, DOM Nodes, nested Arrays
		// (e.g. `.map(() => <Fragment>...</Fragment>)`), and Promises directly via `toNodes`.
		c.use("toNodes")
		vVar := c.nextVar("v")
		if isContainer {
			*walks = append(*walks, fmt.Sprintf(
				"let %s: any = (%s); if (%s && typeof %s.then === 'function') { %s.then((_r: any) => { const _ns = toNodes(_r); if (_ns.length > 0) %s.append(..._ns); }, (_e: any) => { if (_e && String(_e.message || '').startsWith('NEXT_REDIRECT:') && _e.url && typeof window !== 'undefined') { window.history.replaceState(null, '', _e.url); window.dispatchEvent(new PopStateEvent('popstate')); } else console.error('[native-next] async slot error:', _e); }); } else { const _ns = toNodes(%s); if (_ns.length > 0) %s.append(..._ns); }",
				vVar, rewritten, vVar, vVar, vVar, targetVar, vVar, targetVar,
			))
		} else if isFixedSibling {
			*walks = append(*walks, fmt.Sprintf(
				"let %s: any = (%s); if (%s && typeof %s.then === 'function') { %s.then((_r: any) => { const _ns = toNodes(_r); if (%s.parentNode && _ns.length > 0) %s.before(..._ns); }, (_e: any) => { if (_e && String(_e.message || '').startsWith('NEXT_REDIRECT:') && _e.url && typeof window !== 'undefined') { window.history.replaceState(null, '', _e.url); window.dispatchEvent(new PopStateEvent('popstate')); } else console.error('[native-next] async slot error:', _e); }); } else { const _ns = toNodes(%s); if (_ns.length > 0) %s.before(..._ns); }",
				vVar, rewritten, vVar, vVar, vVar, targetVar, targetVar, vVar, targetVar,
			))
		} else {
			*walks = append(*walks, fmt.Sprintf(
				"let %s: any = (%s); if (%s && typeof %s.then === 'function') { %s.then((_r: any) => { const _ns = toNodes(_r); if (%s.parentNode && _ns.length > 0) %s.replaceWith(..._ns); else if (%s.parentNode) %s.remove(); }, (_e: any) => { if (_e && String(_e.message || '').startsWith('NEXT_REDIRECT:') && _e.url && typeof window !== 'undefined') { window.history.replaceState(null, '', _e.url); window.dispatchEvent(new PopStateEvent('popstate')); } else console.error('[native-next] async slot error:', _e); }); } else { const _ns = toNodes(%s); if (_ns.length > 0) %s.replaceWith(..._ns); else %s.remove(); }",
				vVar, rewritten, vVar, vVar, vVar, targetVar, targetVar, targetVar, targetVar, vVar, targetVar, targetVar,
			))
		}
		return
	}
	// Reactive child slot: use `insert(anchor, val, prev, mode)` so primitives update a single Text node
	// in-place while DOM Nodes / Fragments / $$nn descriptors / Arrays mount properly without stringifying.
	c.use("insert")
	insVar := c.nextVar("ins")
	*walks = append(*walks, fmt.Sprintf("const %s: Node[] = [];", insVar))
	hasTree, boxDeps := c.hasTreeDeps(deps)
	if c.isBitMode() && hasTree {
		c.emitBitWatch(deps, fmt.Sprintf("insert(%s, (%s), %s, %d);", targetVar, rewritten, insVar, anchorMode), walks)
		return
	}
	if hasTree && len(boxDeps) == 0 {
		c.markFrame()
		c.use("$w")
		*walks = append(*walks, fmt.Sprintf("$w($, () => { insert(%s, (%s), %s, %d); });", targetVar, rewritten, insVar, anchorMode))
		return
	}
	uVar := c.nextVar("u")
	*walks = append(*walks, fmt.Sprintf("const %s = (): void => { insert(%s, (%s), %s, %d); };", uVar, targetVar, rewritten, insVar, anchorMode))
	for _, d := range boxDeps {
		*walks = append(*walks, fmt.Sprintf("%s.s.add(%s);", d, uVar))
	}
	if hasTree {
		c.markFrame()
		c.use("$w")
		*walks = append(*walks, fmt.Sprintf("$w($, %s);", uVar))
	} else {
		*walks = append(*walks, fmt.Sprintf("%s();", uVar))
	}
}

func usesNativeChangeEvent(tag string, attrs []jsxAttr) bool {
	if strings.EqualFold(tag, "select") {
		return true
	}
	if strings.EqualFold(tag, "input") {
		for _, a := range attrs {
			if a.name == "type" && !a.isExpr && !a.isBool {
				switch strings.ToLower(a.value) {
				case "checkbox", "radio", "file":
					return true
				}
			}
		}
	}
	return false
}

func (c *lowerContext) emitDynamicAttr(elVar, tag string, attrs []jsxAttr, a jsxAttr, walks *[]string) {
	if a.isSpread {
		c.use("spread")
		*walks = append(*walks, fmt.Sprintf("spread(%s, () => (%s));", elVar, c.rewriteExpr(a.expr)))
		return
	}
	if a.name == "formAction" && (strings.EqualFold(tag, "button") || strings.EqualFold(tag, "input")) {
		c.use("$formBtnAct")
		rewritten := c.rewriteExpr(a.expr)
		applyBtnAct := fmt.Sprintf("$formBtnAct(%s, %s);", elVar, rewritten)
		deps := c.collectDeps(a.expr)
		if len(deps) > 0 {
			hasTree, boxDeps := c.hasTreeDeps(deps)
			if c.isBitMode() && hasTree {
				c.emitBitWatch(deps, applyBtnAct, walks)
			} else if hasTree && len(boxDeps) == 0 {
				c.markFrame()
				c.use("$w")
				*walks = append(*walks, fmt.Sprintf("$w($, () => { %s });", applyBtnAct))
			} else {
				*walks = append(*walks, applyBtnAct)
			}
		} else if pm := c.propMaskForExpr(a.expr); !c.isSub && pm > 0 {
			*walks = append(*walks, applyBtnAct)
			c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, body: applyBtnAct})
		} else {
			*walks = append(*walks, applyBtnAct)
		}
		return
	}
	if a.name == "ref" {
		raw := strings.TrimSpace(a.expr)
		if c.isBitMode() && !c.isSub && c.refs[raw] {
			// Zero-overhead fast path for top-level local `useRef` objects:
			// 1 property write on mount, 1 null write on component dispose.
			*walks = append(*walks, fmt.Sprintf("%s.current = %s;", raw, elVar))
			c.bit.refDisposes = append(c.bit.refDisposes, fmt.Sprintf("%s.current = null;", raw))
			return
		}
		c.use("$ref")
		rewritten := c.rewriteExpr(a.expr)
		deps := c.collectDeps(a.expr)
		pm := c.propMaskForExpr(a.expr)
		applyRef := fmt.Sprintf("$ref(%s, %s);", elVar, rewritten)
		// If this is a reactive inline callback ref (arrow or function expr) that reads
		// reactive state/props/memos, snapshot those values via an IIFE parameter list so
		// React 19's returned ref cleanup function always sees the OLD render's values.
		if (len(deps) > 0 || pm > 0) && (strings.Contains(raw, "=>") || strings.HasPrefix(raw, "function")) {
			var snapNames []string
			seenSnap := map[string]bool{}
			for _, d := range deps {
				if isValidIdent(d) && d != c.propName && !seenSnap[d] {
					seenSnap[d] = true
					snapNames = append(snapNames, d)
				}
			}
			if len(c.propsMap) > 0 {
				propSym := make(map[string]string, len(c.propsMap))
				for pn := range c.propsMap {
					if isValidIdent(pn) && pn != "children" {
						propSym[pn] = "prop"
					}
				}
				for _, pn := range tsshim.CollectExprDeps(raw, propSym, nil) {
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
					args = append(args, c.rewriteExpr(sn))
				}
				applyRef = fmt.Sprintf("((%s) => { $ref(%s, %s); })(%s);", strings.Join(params, ", "), elVar, raw, strings.Join(args, ", "))
			}
		}
		if len(deps) > 0 {
			hasTree, boxDeps := c.hasTreeDeps(deps)
			if c.isBitMode() && hasTree {
				c.emitBitWatch(deps, applyRef, walks)
			} else if hasTree && len(boxDeps) == 0 {
				c.markFrame()
				c.use("$w")
				*walks = append(*walks, fmt.Sprintf("$w($, () => { %s });", applyRef))
			} else {
				uVar := c.nextVar("u")
				*walks = append(*walks, fmt.Sprintf("const %s = () => { %s };", uVar, applyRef))
				for _, d := range boxDeps {
					*walks = append(*walks, fmt.Sprintf("%s.s.add(%s);", d, uVar))
				}
				if hasTree {
					c.markFrame()
					c.use("$w")
					*walks = append(*walks, fmt.Sprintf("$w($, %s);", uVar))
				} else {
					*walks = append(*walks, fmt.Sprintf("%s();", uVar))
				}
			}
		} else if !c.isSub && pm > 0 {
			uVar := c.nextVar("u")
			*walks = append(*walks, fmt.Sprintf("const %s = (): void => { %s }; %s();", uVar, applyRef, uVar))
			c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, fn: uVar})
		} else {
			*walks = append(*walks, applyRef)
		}
		return
	}
	if a.name == "dangerouslySetInnerHTML" {
		rewritten := c.rewriteExpr(a.expr)
		*walks = append(*walks, fmt.Sprintf("{ const _h = (%s); if (_h && _h.__html != null) %s.innerHTML = String(_h.__html); }", rewritten, elVar))
		return
	}
	if strings.HasPrefix(a.name, "on") && len(a.name) > 2 && unicode.IsUpper(rune(a.name[2])) {
		rawName := a.name[2:]
		capture := false
		if strings.HasSuffix(rawName, "Capture") && len(rawName) > len("Capture") {
			capture = true
			rawName = rawName[:len(rawName)-len("Capture")]
		}
		isCustomEl := strings.Contains(tag, "-")
		ev := strings.ToLower(rawName)
		if isCustomEl {
			if ev != "click" && ev != "input" && ev != "change" && ev != "focus" && ev != "blur" {
				ev = rawName
			}
		} else if ev == "change" && !usesNativeChangeEvent(tag, attrs) {
			ev = "input"
		} else if ev == "doubleclick" {
			ev = "dblclick"
		}
		rewrittenEv := c.rewriteExpr(a.expr)
		evDeps := c.collectDeps(a.expr)
		evPM := c.propMaskForExpr(a.expr)
		isReactiveEvRef := !isStaticInlineHandler(a) && (len(evDeps) > 0 || evPM > 0)
		if capture {
			if isReactiveEvRef {
				*walks = append(*walks, fmt.Sprintf("%s.addEventListener(%q, (_e: any) => { const _fn: any = (%s); if (typeof _fn === 'function') return _fn(_e); }, true);", elVar, ev, rewrittenEv))
			} else {
				*walks = append(*walks, fmt.Sprintf("%s.addEventListener(%q, %s, true);", elVar, ev, rewrittenEv))
			}
		} else if !isCustomEl && isDelegatedEvent(ev) {
			// Single-handler root event delegation: store directly on DOM node as `el.$$<ev>`.
			if isReactiveEvRef {
				setEv := fmt.Sprintf("%s.$$%s = %s;", elVar, ev, rewrittenEv)
				if len(evDeps) > 0 {
					hasTree, boxDeps := c.hasTreeDeps(evDeps)
					if c.isBitMode() && hasTree {
						c.emitBitWatch(evDeps, setEv, walks)
					} else if hasTree && len(boxDeps) == 0 {
						c.markFrame()
						c.use("$w")
						*walks = append(*walks, fmt.Sprintf("$w($, () => { %s });", setEv))
					} else {
						uVar := c.nextVar("u")
						*walks = append(*walks, fmt.Sprintf("const %s = () => { %s };", uVar, setEv))
						for _, d := range boxDeps {
							*walks = append(*walks, fmt.Sprintf("%s.s.add(%s);", d, uVar))
						}
						if hasTree {
							c.markFrame()
							c.use("$w")
							*walks = append(*walks, fmt.Sprintf("$w($, %s);", uVar))
						} else {
							*walks = append(*walks, fmt.Sprintf("%s();", uVar))
						}
					}
				} else if !c.isSub && evPM > 0 {
					uVar := c.nextVar("u")
					*walks = append(*walks, fmt.Sprintf("const %s = (): void => { %s }; %s();", uVar, setEv, uVar))
					c.propUpdates = append(c.propUpdates, bitUpdate{mask: evPM, fn: uVar})
				} else {
					*walks = append(*walks, setEv)
				}
			} else {
				*walks = append(*walks, fmt.Sprintf("%s.$$%s = %s;", elVar, ev, rewrittenEv))
			}
		} else {
			if isReactiveEvRef {
				*walks = append(*walks, fmt.Sprintf("%s.addEventListener(%q, (_e: any) => { const _fn: any = (%s); if (typeof _fn === 'function') return _fn(_e); });", elVar, ev, rewrittenEv))
			} else {
				*walks = append(*walks, fmt.Sprintf("%s.addEventListener(%q, %s);", elVar, ev, rewrittenEv))
			}
		}
		return
	}
	if a.name == "style" {
		rewritten := c.rewriteExpr(a.expr)
		deps := c.collectDeps(a.expr)
		applyStyle := fmt.Sprintf(
			"{ const _st = (%s); if (typeof _st === 'string') %s.setAttribute('style', _st); else if (_st && typeof _st === 'object') for (const _sk in _st) { const _sv = _st[_sk]; if (_sv == null) %s.style.removeProperty(_sk); else if (_sk.startsWith('--')) %s.style.setProperty(_sk, String(_sv)); else %s.style[_sk] = (typeof _sv === 'number' && _sv !== 0 && !/^(opacity|zIndex|fontWeight|lineHeight|flex|flexGrow|flexShrink|order|scale|columnCount|fillOpacity|strokeOpacity|zoom)$/.test(_sk)) ? _sv + 'px' : String(_sv); } }",
			rewritten, elVar, elVar, elVar, elVar,
		)
		if len(deps) > 0 {
			hasTree, boxDeps := c.hasTreeDeps(deps)
			if c.isBitMode() && hasTree {
				c.emitBitWatch(deps, applyStyle, walks)
			} else if hasTree && len(boxDeps) == 0 {
				c.markFrame()
				c.use("$w")
				*walks = append(*walks, fmt.Sprintf("$w($, () => %s);", applyStyle))
			} else {
				uVar := c.nextVar("u")
				*walks = append(*walks, fmt.Sprintf("const %s = () => %s;", uVar, applyStyle))
				for _, d := range boxDeps {
					*walks = append(*walks, fmt.Sprintf("%s.s.add(%s);", d, uVar))
				}
				if hasTree {
					c.markFrame()
					c.use("$w")
					*walks = append(*walks, fmt.Sprintf("$w($, %s);", uVar))
				} else {
					*walks = append(*walks, fmt.Sprintf("%s();", uVar))
				}
			}
		} else if pm := c.propMaskForExpr(a.expr); !c.isSub && pm > 0 {
			uVar := c.nextVar("u")
			*walks = append(*walks, fmt.Sprintf("const %s = (): void => %s; %s();", uVar, applyStyle, uVar))
			c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, fn: uVar})
		} else {
			*walks = append(*walks, applyStyle)
		}
		return
	}
	rewritten := c.rewriteExpr(a.expr)
	deps := c.collectDeps(a.expr)
	if isDOMProp(a.name) {
		propAssign := fmt.Sprintf("%s.%s = (%s) ?? '';", elVar, a.name, rewritten)
		if len(deps) > 0 {
			hasTree, boxDeps := c.hasTreeDeps(deps)
			if c.isBitMode() && hasTree {
				c.emitBitWatch(deps, propAssign, walks)
			} else if hasTree && len(boxDeps) == 0 {
				c.markFrame()
				c.use("$w")
				*walks = append(*walks, fmt.Sprintf("$w($, () => { %s });", propAssign))
			} else {
				uVar := c.nextVar("u")
				*walks = append(*walks, fmt.Sprintf("const %s = () => { %s };", uVar, propAssign))
				for _, d := range boxDeps {
					*walks = append(*walks, fmt.Sprintf("%s.s.add(%s);", d, uVar))
				}
				if hasTree {
					c.markFrame()
					c.use("$w")
					*walks = append(*walks, fmt.Sprintf("$w($, %s);", uVar))
				} else {
					*walks = append(*walks, fmt.Sprintf("%s();", uVar))
				}
			}
		} else if pm := c.propMaskForExpr(a.expr); !c.isSub && pm > 0 {
			uVar := c.nextVar("u")
			*walks = append(*walks, fmt.Sprintf("const %s = (): void => { %s }; %s();", uVar, propAssign, uVar))
			c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, fn: uVar})
		} else {
			*walks = append(*walks, propAssign)
		}
		return
	}
	attrName := htmlAttrName(a.name)
	isReactiveAttr := len(deps) > 0 || (!c.isSub && c.propMaskForExpr(a.expr) > 0)
	var attrBody string
	if strings.Contains(tag, "-") && a.name != "className" && a.name != "class" && a.name != "htmlFor" {
		c.use("$cprop")
		attrBody = fmt.Sprintf("$cprop(%s, %q, %s);", elVar, a.name, rewritten)
	} else if isReactiveAttr {
		paVar := c.nextVar("pa")
		*walks = append(*walks, fmt.Sprintf("let %s: any;", paVar))
		attrBody = fmt.Sprintf("const _v: any = (%s); if (_v !== %s) { %s = _v; if (_v == null || _v === false) %s.removeAttribute(%q); else %s.setAttribute(%q, _v === true ? '' : String(_v)); }", rewritten, paVar, paVar, elVar, attrName, elVar, attrName)
	} else {
		attrBody = fmt.Sprintf("const _v: any = (%s); if (_v == null || _v === false) %s.removeAttribute(%q); else %s.setAttribute(%q, _v === true ? '' : String(_v));", rewritten, elVar, attrName, elVar, attrName)
	}
	if len(deps) > 0 {
		hasTree, boxDeps := c.hasTreeDeps(deps)
		if c.isBitMode() && hasTree {
			c.emitBitWatch(deps, attrBody, walks)
		} else if hasTree && len(boxDeps) == 0 {
			c.markFrame()
			c.use("$w")
			*walks = append(*walks, fmt.Sprintf("$w($, () => { %s });", attrBody))
		} else {
			uVar := c.nextVar("u")
			*walks = append(*walks, fmt.Sprintf("const %s = () => { %s };", uVar, attrBody))
			for _, d := range boxDeps {
				*walks = append(*walks, fmt.Sprintf("%s.s.add(%s);", d, uVar))
			}
			if hasTree {
				c.markFrame()
				c.use("$w")
				*walks = append(*walks, fmt.Sprintf("$w($, %s);", uVar))
			} else {
				*walks = append(*walks, fmt.Sprintf("%s();", uVar))
			}
		}
	} else if pm := c.propMaskForExpr(a.expr); !c.isSub && pm > 0 {
		uVar := c.nextVar("u")
		*walks = append(*walks, fmt.Sprintf("const %s = (): void => { %s }; %s();", uVar, attrBody, uVar))
		c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, fn: uVar})
	} else {
		*walks = append(*walks, fmt.Sprintf("{ %s }", attrBody))
	}
}

func isMapExpr(expr string) bool {
	_, ok := tsshim.ParseMapCall(expr)
	return ok
}

func (c *lowerContext) tryLowerMap(anchorVar, expr string, anchorMode int) (string, bool) {
	mc, ok := tsshim.ParseMapCall(expr)
	if !ok {
		return "", false
	}
	arrExpr := mc.ArrayExpr
	itemName := mc.ItemParam
	idxName := mc.IdxParam
	node, _, ok := parseJSX(mc.BodyText)
	if !ok {
		return "", false
	}

	// Extract explicit React key prop if present
	keyExpr := ""
	for _, a := range node.attrs {
		if a.name == "key" {
			if a.isExpr {
				keyExpr = a.expr
			} else {
				keyExpr = fmt.Sprintf("%q", a.value)
			}
			break
		}
	}
	if keyExpr == "" {
		*c.diags = append(*c.diags, diagWarn("NN-W002", c.file, 0, ".map() rendered without an explicit key prop; falling back to index key"))
		keyExpr = idxName
	}

	// Rewrite key expression via official AST so bare `item` -> `_raw` and `idx` -> `_j` cleanly.
	keyOnRaw := tsshim.RewriteExprIdentifiers(keyExpr, map[string]string{itemName: "", idxName: ""}, nil, nil, "")
	keyOnRaw = strings.ReplaceAll(keyOnRaw, itemName+".v", "_raw")
	keyOnRaw = strings.ReplaceAll(keyOnRaw, idxName+".v", "_j")

	// Lower item JSX inside a nested context where itemName/idxName are signals.
	// Disable propDecls hoisting so .map() iterations never share a cached props object.
	sub := c.childContext()
	sub.propDecls = nil
	sub.signals[itemName] = ""
	sub.signals[idxName] = ""

	itemRoot := sub.emitRoot(node)
	c.templates = append(c.templates, sub.templates...)
	arrRewritten := c.rewriteExpr(arrExpr)
	deps := c.collectDeps(arrExpr)

	// Emit a keyed list updater subscribed via the flat state tree ($w).
	uVar := c.nextVar("u")
	entriesVar := c.nextVar("e")

	subBindingsStr := strings.Join(sub.bindings, " ")
	usesIdx := strings.Contains(subBindingsStr, idxName+".v") || strings.Contains(subBindingsStr, idxName+".s") || strings.Contains(itemRoot, idxName+".v")

	var b strings.Builder
	b.WriteString(fmt.Sprintf("let %s: any[] = []; const %s_pm = new Map<any, any>(); const %s_sn = new Set<any>();\n", entriesVar, uVar, uVar))
	if usesIdx {
		b.WriteString(fmt.Sprintf("const _mk%s = (_raw: any, _j: number): any => { const %s: { v: any; s: Set<() => void> } = { v: _raw, s: new Set() }; const %s: { v: number; s: Set<() => void> } = { v: _j, s: new Set() }; const _key = (%s); %s; let _rn: any = %s; while (_rn && _rn.$$nn) _rn = _rn.__nnRender(); return { k: _key, n: _rn, it: %s, ix: %s }; };\n",
			uVar, itemName, idxName, keyOnRaw, subBindingsStr, itemRoot, itemName, idxName))
	} else {
		b.WriteString(fmt.Sprintf("const _mk%s = (_raw: any, _j: number): any => { const %s: { v: any; s: Set<() => void> } = { v: _raw, s: new Set() }; const _key = (%s); %s; let _rn: any = %s; while (_rn && _rn.$$nn) _rn = _rn.__nnRender(); return { k: _key, n: _rn, it: %s }; };\n",
			uVar, itemName, keyOnRaw, subBindingsStr, itemRoot, itemName))
	}
	b.WriteString(fmt.Sprintf("const %s = (_cm?: number): void => {\n", uVar))
	c.use("$unmount")
	b.WriteString(fmt.Sprintf("  const _list: any[] = (%s) || [];\n", arrRewritten))
	if anchorMode == anchorContainerSole {
		c.use("$dispose")
		b.WriteString(fmt.Sprintf("  if (_list.length === 0) { for (let _k = 0; _k < %s.length; _k++) $dispose(%s[_k].n); if (%s.length > 0) %s.textContent = ''; %s = []; return; }\n", entriesVar, entriesVar, entriesVar, anchorVar, entriesVar))
	}
	b.WriteString(fmt.Sprintf("  %s_pm.clear(); %s_sn.clear();\n  for (let _k = 0; _k < %s.length; _k++) %s_pm.set(%s[_k].k, %s[_k]);\n", uVar, uVar, entriesVar, uVar, entriesVar, entriesVar))
	b.WriteString("  const _next: any[] = new Array(_list.length); let _dirty: Set<() => void> | null = null; let _reused = 0;\n")
	b.WriteString("  for (let _j = 0; _j < _list.length; _j++) {\n")
	b.WriteString("    const _raw = _list[_j];\n")
	b.WriteString(fmt.Sprintf("    const _key = (%s); %s_sn.add(_key);\n", keyOnRaw, uVar))
	b.WriteString(fmt.Sprintf("    let _en = %s_pm.get(_key);\n", uVar))
	if usesIdx {
		b.WriteString("    if (_en) { _reused++; if (!Object.is(_en.it.v, _raw)) { _en.it.v = _raw; if (_en.it.s.size > 0) { if (!_dirty) _dirty = new Set(); for (const _f of _en.it.s) _dirty.add(_f); } } if (_en.ix.v !== _j) { _en.ix.v = _j; if (_en.ix.s.size > 0) { if (!_dirty) _dirty = new Set(); for (const _f of _en.ix.s) _dirty.add(_f); } } }\n")
	} else {
		b.WriteString("    if (_en) { _reused++; if (!Object.is(_en.it.v, _raw)) { _en.it.v = _raw; if (_en.it.s.size > 0) { if (!_dirty) _dirty = new Set(); for (const _f of _en.it.s) _dirty.add(_f); } } }\n")
	}
	b.WriteString(fmt.Sprintf("    else { _en = _mk%s(_raw, _j); }\n", uVar))
	b.WriteString("    _next[_j] = _en;\n  }\n")
	b.WriteString("  if (_dirty) { for (const _f of _dirty) _f(); }\n")
	if anchorMode == anchorContainerSole {
		c.use("$dispose")
		b.WriteString(fmt.Sprintf("  if (_reused === 0 && _next.length <= 8192) { for (let _k = 0; _k < %s.length; _k++) $dispose(%s[_k].n); %s.replaceChildren(..._next.map((_x: any) => _x.n)); %s = _next; %s_pm.clear(); %s_sn.clear(); return; }\n", entriesVar, entriesVar, anchorVar, entriesVar, uVar, uVar))
	} else if anchorMode == anchorContainerEnd {
		b.WriteString(fmt.Sprintf("  if (%s.length === 0 && _next.length > 0 && _next.length <= 8192) { %s.append(..._next.map((_x: any) => _x.n)); %s = _next; %s_pm.clear(); %s_sn.clear(); return; }\n", entriesVar, anchorVar, entriesVar, uVar, uVar))
	} else {
		b.WriteString(fmt.Sprintf("  if (%s.length === 0 && _next.length > 0 && _next.length <= 8192 && %s.parentNode) { %s.before(..._next.map((_x: any) => _x.n)); %s = _next; %s_pm.clear(); %s_sn.clear(); return; }\n", entriesVar, anchorVar, anchorVar, entriesVar, uVar, uVar))
	}
	b.WriteString(fmt.Sprintf("  for (let _k = 0; _k < %s.length; _k++) if (!%s_sn.has(%s[_k].k)) $unmount(%s[_k].n);\n", entriesVar, uVar, entriesVar, entriesVar))
	if anchorMode == anchorContainerSole || anchorMode == anchorContainerEnd {
		b.WriteString(fmt.Sprintf("  let _ref: any = null; const _p = %s;\n", anchorVar))
	} else {
		b.WriteString(fmt.Sprintf("  let _ref: any = %s; const _p = %s.parentNode;\n", anchorVar, anchorVar))
	}
	c.use("$reconcile")
	b.WriteString(fmt.Sprintf("  if (_p) $reconcile(_p, %s, _next, _ref, false);\n", entriesVar))
	b.WriteString(fmt.Sprintf("  %s_pm.clear(); %s_sn.clear(); %s = _next;\n};\n", uVar, uVar, entriesVar))
	hasTree, boxDeps := c.hasTreeDeps(deps)
	for _, d := range boxDeps {
		b.WriteString(fmt.Sprintf("%s.s.add(%s);\n", d, uVar))
	}
	if c.isBitMode() && hasTree {
		b.WriteString(fmt.Sprintf("%s();\n", uVar))
		if !c.isSub {
			c.use("$unmount")
			c.bit.disposes = append(c.bit.disposes, fmt.Sprintf("for (let _k = 0; _k < %s.length; _k++) $unmount(%s[_k].n); %s = [];", entriesVar, entriesVar, entriesVar))
		}
		if mask := c.depsBitmask(deps); mask > 0 {
			if c.isSub {
				c.bit.hasDynSubs = true
				c.use("onCleanup")
				b.WriteString(fmt.Sprintf("const %s_e: [number, (_c?: number) => void] = [%d, %s]; _ds.push(%s_e); onCleanup(() => { const _di = _ds.indexOf(%s_e); if (_di >= 0) { const _dl = _ds.pop()!; if (_di < _ds.length) _ds[_di] = _dl; } });\n", uVar, mask, uVar, uVar, uVar))
			} else {
				c.bit.domUpdates = append(c.bit.domUpdates, bitUpdate{mask: mask, fn: uVar})
			}
		}
	} else if hasTree {
		c.markFrame()
		c.use("$w")
		b.WriteString(fmt.Sprintf("$w($, %s);", uVar))
	} else {
		b.WriteString(fmt.Sprintf("%s();", uVar))
		if pm := c.propMaskForExpr(arrExpr); !c.isSub && pm > 0 {
			c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, fn: uVar})
		}
	}
	return b.String(), true
}

func isConditionalExpr(expr string) bool {
	if _, _, ok := tsshim.ParseLogicalAnd(expr); ok {
		return true
	}
	_, _, _, ok := tsshim.ParseTernary(expr)
	return ok
}

// emitRootConditional lowers a root-level conditional/ternary return (including normalized
// early-return guard chains `if (c1) return e1; if (c2) return e2; return e3;`) into a
// Bitmask AOT branch switcher anchored on a single comment node `anchorVar` and returning
// `[...curNodesVar, anchorVar]`.
func (c *lowerContext) emitRootConditional(expr string) (anchorVar string, curNodesVar string, ok bool) {
	type condBranch struct {
		cond string // "" for final else branch
		expr string
	}
	var branches []condBranch
	cur := strings.TrimSpace(expr)
	for len(branches) < 16 {
		if condExpr, rhs, isAnd := tsshim.ParseLogicalAnd(cur); isAnd {
			branches = append(branches, condBranch{cond: condExpr, expr: rhs})
			branches = append(branches, condBranch{cond: "", expr: "null"})
			break
		}
		if condExpr, consExpr, altExpr, isTern := tsshim.ParseTernary(cur); isTern {
			branches = append(branches, condBranch{cond: condExpr, expr: consExpr})
			cur = strings.TrimSpace(altExpr)
			continue
		}
		if len(branches) == 0 {
			return "", "", false
		}
		branches = append(branches, condBranch{cond: "", expr: cur})
		break
	}
	if len(branches) < 2 {
		return "", "", false
	}

	c.use("toNodes")
	c.use("untrack")
	c.use("$unmount")

	anchorVar = c.nextVar("a")
	curNodesVar = c.nextVar("rn")
	branchVar := c.nextVar("br")
	uVar := c.nextVar("u")

	var condDeps []string
	seenDep := map[string]bool{}
	var condChain strings.Builder
	propMask := 0
	for i, br := range branches {
		if br.cond == "" {
			fmt.Fprintf(&condChain, "%d", i)
			continue
		}
		for _, d := range c.collectDeps(br.cond) {
			if !seenDep[d] {
				seenDep[d] = true
				condDeps = append(condDeps, d)
			}
		}
		propMask |= c.propMaskForExpr(br.cond)
		fmt.Fprintf(&condChain, "(%s) ? %d : ", c.rewriteExpr(br.cond), i)
	}

	var casesBuf strings.Builder
	for i, br := range branches {
		trimmed := strings.TrimSpace(br.expr)
		if trimmed == "null" || trimmed == "false" || trimmed == "undefined" {
			continue
		}
		if node, _, isJSX := parseJSX(trimmed); isJSX {
			sub := c.childContext()
			rv := sub.emitRoot(node)
			c.templates = append(c.templates, sub.templates...)
			fmt.Fprintf(&casesBuf, "    case %d: { %s _val = %s; break; }\n", i, strings.Join(sub.bindings, " "), rv)
		} else {
			fmt.Fprintf(&casesBuf, "    case %d: { _val = (%s); break; }\n", i, c.rewriteExpr(trimmed))
		}
	}

	c.bindings = append(c.bindings, fmt.Sprintf("const %s: any = document.createComment('');", anchorVar))
	c.bindings = append(c.bindings, fmt.Sprintf("let %s: Node[] = []; let %s: number = -1;", curNodesVar, branchVar))
	fnDef := fmt.Sprintf(
		"const %s = (): void => { const _nb = %s; if (_nb === %s) return; %s = _nb; for (let _i = 0; _i < %s.length; _i++) $unmount(%s[_i]); %s = []; untrack(() => { let _val: any = null; switch (_nb) {\n%s  } const _ns = toNodes(_val); %s = _ns; if (%s.parentNode && _ns.length > 0) %s.before(..._ns); }); };",
		uVar, condChain.String(), branchVar, branchVar, curNodesVar, curNodesVar, curNodesVar, casesBuf.String(), curNodesVar, anchorVar, anchorVar,
	)
	c.bindings = append(c.bindings, fnDef)
	c.bindings = append(c.bindings, fmt.Sprintf("%s();", uVar))

	dispStmt := fmt.Sprintf("for (let _i = 0; _i < %s.length; _i++) $unmount(%s[_i]); %s = [];", curNodesVar, curNodesVar, curNodesVar)
	if c.isBitMode() {
		c.bit.disposes = append(c.bit.disposes, dispStmt)
		if mask := c.depsBitmask(condDeps); mask > 0 {
			c.bit.domUpdates = append(c.bit.domUpdates, bitUpdate{mask: mask, fn: uVar})
		}
	} else {
		c.hoistDisposes = append(c.hoistDisposes, dispStmt)
		if len(condDeps) > 0 {
			c.markFrame()
			c.use("$w")
			c.bindings = append(c.bindings, fmt.Sprintf("$w($, %s);", uVar))
		}
	}
	if propMask > 0 {
		c.propUpdates = append(c.propUpdates, bitUpdate{mask: propMask, fn: uVar})
	}
	return anchorVar, curNodesVar, true
}

func (c *lowerContext) tryLowerConditional(anchorVar, expr string, isContainer bool) (string, bool) {
	if condExpr, rhs, ok := tsshim.ParseLogicalAnd(expr); ok {
		node, _, ok := parseJSX(rhs)
		if !ok {
			return "", false
		}
		sub := c.childContext()
		rootVar := sub.emitRoot(node)
		c.templates = append(c.templates, sub.templates...)
		return c.emitInlineWhen(anchorVar, condExpr, strings.Join(sub.bindings, " "), rootVar, "", "", isContainer), true
	}
	if condExpr, thenStr, elseStr, ok := tsshim.ParseTernary(expr); ok {
		thenNode, _, okThen := parseJSX(thenStr)
		elseNode, _, okElse := parseJSX(elseStr)
		if !okThen && !okElse {
			return "", false
		}
		var thenSetup, thenRoot, elseSetup, elseRoot string
		if okThen {
			sub := c.childContext()
			thenRoot = sub.emitRoot(thenNode)
			c.templates = append(c.templates, sub.templates...)
			thenSetup = strings.Join(sub.bindings, " ")
		} else {
			thenRoot = fmt.Sprintf("document.createTextNode(String((%s) ?? ''))", c.rewriteExpr(thenStr))
		}
		if okElse {
			sub := c.childContext()
			elseRoot = sub.emitRoot(elseNode)
			c.templates = append(c.templates, sub.templates...)
			elseSetup = strings.Join(sub.bindings, " ")
		} else if elseStr != "null" && elseStr != "false" && elseStr != "undefined" {
			elseRoot = fmt.Sprintf("document.createTextNode(String((%s) ?? ''))", c.rewriteExpr(elseStr))
		}
		return c.emitInlineWhen(anchorVar, condExpr, thenSetup, thenRoot, elseSetup, elseRoot, isContainer), true
	}
	return "", false
}

// emitInlineWhen emits a zero-runtime conditional branch swap subscribed directly to signal.s.
func (c *lowerContext) emitInlineWhen(anchorVar, condExpr, thenSetup, thenRoot, elseSetup, elseRoot string, isContainer bool) string {
	uVar := c.nextVar("w")
	kVar := c.nextVar("k")
	nVar := c.nextVar("n")
	deps := c.collectDeps(condExpr)
	rewrittenCond := c.rewriteExpr(condExpr)

	c.use("untrack")
	c.use("toNodes")
	c.use("$unmount")
	var b strings.Builder
	b.WriteString(fmt.Sprintf("let %s: boolean | undefined; let %s: Node[] = [];\n", kVar, nVar))
	b.WriteString(fmt.Sprintf("const %s = (_cm?: number): void => {\n", uVar))
	b.WriteString(fmt.Sprintf("  const _next = Boolean(%s);\n", rewrittenCond))
	b.WriteString(fmt.Sprintf("  if (_next === %s) return;\n", kVar))
	b.WriteString(fmt.Sprintf("  for (let _i = 0; _i < %s.length; _i++) $unmount(%s[_i]);\n  %s = [];\n", nVar, nVar, nVar))
	b.WriteString(fmt.Sprintf("  %s = _next;\n", kVar))
	b.WriteString("  untrack(() => {\n")
	b.WriteString("    let _raw: any = null;\n")
	b.WriteString(fmt.Sprintf("    if (_next) { %s _raw = %s; }\n", thenSetup, thenRoot))
	if elseRoot != "" {
		b.WriteString(fmt.Sprintf("    else { %s _raw = %s; }\n", elseSetup, elseRoot))
	}
	if isContainer {
		b.WriteString(fmt.Sprintf("    const _ns = toNodes(_raw);\n    if (_ns.length > 0) { %s = _ns; %s.append(..._ns); }\n", nVar, anchorVar))
	} else {
		b.WriteString(fmt.Sprintf("    const _ns = toNodes(_raw);\n    if (%s.parentNode && _ns.length > 0) { %s = _ns; for (let _j = 0; _j < _ns.length; _j++) %s.parentNode.insertBefore(_ns[_j], %s); }\n", anchorVar, nVar, anchorVar, anchorVar))
	}
	b.WriteString("  });\n")
	b.WriteString("};\n")
	hasTree, boxDeps := c.hasTreeDeps(deps)
	for _, d := range boxDeps {
		b.WriteString(fmt.Sprintf("%s.s.add(%s);\n", d, uVar))
	}
	if c.isBitMode() && hasTree {
		b.WriteString(fmt.Sprintf("%s();\n", uVar))
		if !c.isSub {
			c.use("$unmount")
			c.bit.disposes = append(c.bit.disposes, fmt.Sprintf("for (let _i = 0; _i < %s.length; _i++) $unmount(%s[_i]); %s = [];", nVar, nVar, nVar))
		}
		if mask := c.depsBitmask(deps); mask > 0 {
			if c.isSub {
				c.bit.hasDynSubs = true
				c.use("onCleanup")
				b.WriteString(fmt.Sprintf("const %s_e: [number, (_c?: number) => void] = [%d, %s]; _ds.push(%s_e); onCleanup(() => { const _di = _ds.indexOf(%s_e); if (_di >= 0) { const _dl = _ds.pop()!; if (_di < _ds.length) _ds[_di] = _dl; } });\n", uVar, mask, uVar, uVar, uVar))
			} else {
				c.bit.domUpdates = append(c.bit.domUpdates, bitUpdate{mask: mask, fn: uVar})
			}
		}
	} else if hasTree {
		c.markFrame()
		c.use("$w")
		b.WriteString(fmt.Sprintf("$w($, %s);\n", uVar))
	} else {
		b.WriteString(fmt.Sprintf("%s();", uVar))
		if pm := c.propMaskForExpr(condExpr); !c.isSub && pm > 0 {
			c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, fn: uVar})
		}
	}
	return b.String()
}

func (c *lowerContext) childContext() *lowerContext {
	return &lowerContext{
		helpers:       c.helpers,
		signals:       cloneMap(c.signals),
		memos:         c.memos,
		refs:          c.refs,
		staticArrays:  c.staticArrays,
		propName:      c.propName,
		propsMap:      c.propsMap,
		propKeys:      c.propKeys,
		propBits:      c.propBits,
		propMemoMasks: c.propMemoMasks,
		bit:           c.bit,
		localVars:     c.localVars,
		lucideIcons:   c.lucideIcons,
		nodeID:        c.nodeID,
		tmplID:        c.tmplID,
		isSub:         true,
		file:          c.file,
		diags:         c.diags,
		usesFrame:     c.usesFrame,
		propDecls:     c.propDecls,
	}
}

// --- Expression Helpers ---

func isComponentTag(tag string) bool {
	if tag == "" {
		return false
	}
	return (tag[0] >= 'A' && tag[0] <= 'Z') || strings.ContainsRune(tag, '.')
}

// isBorrowedPropExpr classifies whether rawExpr reads a non-children component prop
// or prop-derived memo (potential borrowed parent state slot in the Flat State Tree $T).
func (c *lowerContext) isBorrowedPropExpr(rawExpr string) bool {
	trimmed := strings.TrimSpace(rawExpr)
	if trimmed == "" || trimmed == "children" || trimmed == c.propName+".children" {
		return false
	}
	if len(c.propsMap) > 0 {
		if _, ok := c.propsMap[trimmed]; ok {
			return true
		}
	}
	if c.propName != "" && strings.HasPrefix(trimmed, c.propName+".") {
		return true
	}
	if len(c.propsMap) > 0 || len(c.memos) > 0 {
		depKeys := make(map[string]string, len(c.propsMap)+len(c.memos))
		for k := range c.propsMap {
			if k != "children" {
				depKeys[k] = "prop"
			}
		}
		for k := range c.memos {
			depKeys[k] = "memo"
		}
		if len(depKeys) > 0 && len(tsshim.CollectExprDeps(rawExpr, depKeys, nil)) > 0 {
			return true
		}
	}
	return false
}

func isVoidTag(tag string) bool {
	switch strings.ToLower(tag) {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}

func isStaticInlineHandler(a jsxAttr) bool {
	if !strings.HasPrefix(a.name, "on") {
		return false
	}
	raw := strings.TrimSpace(a.expr)
	return strings.Contains(raw, "=>") || strings.HasPrefix(raw, "function")
}

func isDelegatedEvent(ev string) bool {
	switch ev {
	case "click", "input", "keydown", "keyup", "change", "submit", "pointerdown", "pointerup":
		return true
	}
	return false
}

func isDOMProp(name string) bool {
	switch name {
	case "value", "checked", "selected", "textContent", "innerHTML":
		return true
	}
	return false
}

func htmlAttrName(name string) string {
	switch name {
	case "className":
		return "class"
	case "htmlFor":
		return "for"
	case "defaultValue":
		return "value"
	case "defaultChecked":
		return "checked"
	}
	return name
}

func propKey(name string) string {
	if strings.ContainsAny(name, "-:") {
		return fmt.Sprintf("%q", name)
	}
	return name
}

func cloneMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (c *lowerContext) emitDocAttrsObject(attrs []jsxAttr) string {
	var parts []string
	for _, a := range attrs {
		if a.isSpread {
			parts = append(parts, "..."+c.rewriteExpr(a.expr))
			continue
		}
		if a.name == "suppressHydrationWarning" || a.name == "key" || a.name == "ref" {
			continue
		}
		k := propKey(a.name)
		if a.isBool {
			parts = append(parts, fmt.Sprintf("%s: true", k))
		} else if a.isExpr {
			parts = append(parts, fmt.Sprintf("%s: %s", k, c.rewriteExpr(a.expr)))
		} else {
			parts = append(parts, fmt.Sprintf("%s: %q", k, a.value))
		}
	}
	if len(parts) == 0 {
		return "null"
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

// emitCompatJSX lowers a JSX node cleanly into standard React 19 `createElement` (`_nnH`)
// calls for components that use custom hooks, `useContext`, `use(promise)`, or early
// conditional returns and therefore run under `react_compat`'s live `_currentInst`.
func emitCompatJSX(n *jsxNode) string {
	if n == nil {
		return "null"
	}
	if n.isText {
		return fmt.Sprintf("%q", n.text)
	}
	if n.isExpr {
		return "(" + n.expr + ")"
	}
	var tagExpr string
	if n.isFragment {
		tagExpr = "_nnF"
	} else if isComponentTag(n.tag) {
		tagExpr = n.tag
	} else {
		tagExpr = fmt.Sprintf("%q", n.tag)
	}

	propsExpr := "null"
	if !n.isFragment && len(n.attrs) > 0 {
		var parts []string
		for _, a := range n.attrs {
			if a.isSpread {
				parts = append(parts, "...("+a.expr+")")
				continue
			}
			k := propKey(a.name)
			if a.isBool {
				parts = append(parts, fmt.Sprintf("%s: true", k))
			} else if a.isExpr {
				parts = append(parts, fmt.Sprintf("%s: (%s)", k, a.expr))
			} else {
				parts = append(parts, fmt.Sprintf("%s: %q", k, a.value))
			}
		}
		propsExpr = "{ " + strings.Join(parts, ", ") + " }"
	}

	args := []string{tagExpr, propsExpr}
	for _, ch := range n.children {
		if ch.isText && ch.text == "" {
			continue
		}
		args = append(args, emitCompatJSX(ch))
	}
	return "_nnH(" + strings.Join(args, ", ") + ")"
}
