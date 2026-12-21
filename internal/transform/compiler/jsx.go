package compiler

import (
	"fmt"
	"html"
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
	signals      map[string]string // stateVar -> setter
	memos        map[string]bool
	staticArrays map[string][]staticItem
	propName     string
	propsMap     map[string]string // destructured prop local name -> default expr ("" if none)
	propKeys     map[string]string // destructured prop local name -> external prop key (when renamed)
	localVars    map[string]bool   // AST-declared local variables in enclosing scope (may hold string tags like `const Tag = "h2"`)
	nodeID       *int
	tmplID       *int
	unrolled     int
	idCounter    int
	isSub        bool
	file         string
	diags        *[]Diagnostic
	inReactive   bool
	usesFrame    *bool
	propDecls    *[]string // hoisted `let _p$N;` declarations so Suspense retries reuse prop objects (e.g. Promise seeds)
	effects      []string  // post-DOM useEffect setups emitted after template cloning & ref assignment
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
		if strings.HasPrefix(c.signals[d], "#") || c.memos[d] {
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

func (c *lowerContext) nextVar(prefix string) string {
	*c.nodeID++
	return fmt.Sprintf("_%s$%d", prefix, *c.nodeID)
}

func (c *lowerContext) addTemplate(htmlStr string) string {
	id := fmt.Sprintf("_tmpl$%d", *c.tmplID)
	*c.tmplID++
	// Zero-runtime native <template> hoisting: parsed once at module scope.
	c.templates = append(c.templates, fmt.Sprintf("const %s: HTMLTemplateElement = document.createElement(\"template\");\n%s.innerHTML = %q;", id, id, htmlStr))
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
	if n.isFragment {
		c.use("fragment")
		var items []string
		for _, ch := range n.children {
			items = append(items, c.emitChildStandalone(ch))
		}
		return fmt.Sprintf("fragment([%s])", strings.Join(items, ", "))
	}
	if isComponentTag(n.tag) {
		return c.emitComponentCall(n)
	}

	var htmlBuf strings.Builder
	var walks []string
	rootVar := c.nextVar("el")
	c.buildTemplate(n, &htmlBuf, rootVar, &walks, true)

	tmplID := c.addTemplate(htmlBuf.String())
	// Unified CSR + Hydration: top-level component root attaches to $h when passed; nested branches always clone.
	if c.isSub {
		c.bindings = append(c.bindings, fmt.Sprintf("const %s: any = %s.content.firstChild!.cloneNode(true);", rootVar, tmplID))
	} else {
		c.bindings = append(c.bindings, fmt.Sprintf("const %s: any = $h || %s.content.firstChild!.cloneNode(true);", rootVar, tmplID))
		if c.usesFrame != nil && *c.usesFrame {
			c.use("$d")
			c.bindings = append(c.bindings, fmt.Sprintf("%s.__nnDispose = (): void => $d($);", rootVar))
		}
	}
	c.bindings = append(c.bindings, walks...)
	return rootVar
}

func (c *lowerContext) emitChildStandalone(n *jsxNode) string {
	if n.isText {
		return fmt.Sprintf("document.createTextNode(%q)", n.text)
	}
	if n.isExpr {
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
			if len(c.collectDeps(a.expr)) > 0 && !strings.HasPrefix(a.name, "on") {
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
		if c.propDecls != nil && len(n.attrs) > 0 {
			pVar := c.nextVar("p")
			*c.propDecls = append(*c.propDecls, fmt.Sprintf("let %s: any;", pVar))
			return fmt.Sprintf("dynTag(%s, %s ?? (%s = %s))", n.tag, pVar, pVar, propsExpr)
		}
		return fmt.Sprintf("dynTag(%s, %s)", n.tag, propsExpr)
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

	if isVoidTag(n.tag) {
		htmlBuf.WriteByte('>')
	} else {
		htmlBuf.WriteByte('>')
		// Fast path: if ALL children of this element are static text + coalescable reactive
		// text expressions (e.g. `<p>This is a str {v1} {v2}</p>`), emit zero `<!>` markers
		// and update the element's single native Text node via `el.textContent = \`...\``.
		if len(n.children) > 0 && c.allCoalescableText(n.children) {
			htmlBuf.WriteString("</")
			htmlBuf.WriteString(n.tag)
			htmlBuf.WriteByte('>')
			c.emitCoalescedTextBinding(elVar+".textContent", n.children, walks)
			for _, a := range dynAttrs {
				c.emitDynamicAttr(elVar, n.tag, n.attrs, a, walks)
			}
			_ = isRoot
			return
		}

		// Anchorless single-child container fast-path: when an element's ONLY child is a single
		// dynamic expression (loop, conditional, reactive value, or static slot) with zero
		// adjacent siblings, emit NO `<!>` comment node — bind directly to the container element!
		if len(n.children) == 1 && n.children[0].isExpr {
			ch := n.children[0]
			if _, ok := c.tryUnrollStaticMap(ch.expr, htmlBuf); ok {
				c.unrolled++
				htmlBuf.WriteString("</")
				htmlBuf.WriteString(n.tag)
				htmlBuf.WriteByte('>')
				for _, a := range dynAttrs {
					c.emitDynamicAttr(elVar, n.tag, n.attrs, a, walks)
				}
				_ = isRoot
				return
			}
			htmlBuf.WriteString("</")
			htmlBuf.WriteString(n.tag)
			htmlBuf.WriteByte('>')
			c.emitDynamicChild(elVar, ch.expr, walks, true)
			for _, a := range dynAttrs {
				c.emitDynamicAttr(elVar, n.tag, n.attrs, a, walks)
			}
			_ = isRoot
			return
		}

		var childVars []string
		var childNodes []*jsxNode
		var childSubWalks [][]string
		var coalescedRuns map[int][]*jsxNode
		for ci := 0; ci < len(n.children); ci++ {
			ch := n.children[ci]
			// Coalesce contiguous mixed text + reactive text-expression runs into a single Text node.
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
					htmlBuf.WriteString("<!>")
					v := c.nextVar("t")
					if coalescedRuns == nil {
						coalescedRuns = map[int][]*jsxNode{}
					}
					coalescedRuns[len(childNodes)] = n.children[ci:end]
					childVars = append(childVars, v)
					childNodes = append(childNodes, &jsxNode{isExpr: true})
					childSubWalks = append(childSubWalks, nil)
					ci = end - 1
					continue
				}
			}
			if ch.isText {
				htmlBuf.WriteString(html.EscapeString(ch.text))
				childVars = append(childVars, "")
				childNodes = append(childNodes, ch)
				childSubWalks = append(childSubWalks, nil)
				continue
			}
			if ch.isExpr {
				// Compile-time static loop unrolling: lay non-state .map() directly inside <template>!
				if nEmitted, ok := c.tryUnrollStaticMap(ch.expr, htmlBuf); ok {
					c.unrolled++
					for k := 0; k < nEmitted; k++ {
						childVars = append(childVars, "")
						childNodes = append(childNodes, &jsxNode{isText: true})
						childSubWalks = append(childSubWalks, nil)
					}
					continue
				}
				htmlBuf.WriteString("<!>")
				var v string
				if isMapExpr(ch.expr) || isConditionalExpr(ch.expr) {
					v = c.nextVar("a")
				} else {
					v = c.nextVar("t")
				}
				childVars = append(childVars, v)
				childNodes = append(childNodes, ch)
				childSubWalks = append(childSubWalks, nil)
				continue
			}
			if isComponentTag(ch.tag) || ch.isFragment {
				htmlBuf.WriteString("<!>")
				aVar := c.nextVar("a")
				childVars = append(childVars, aVar)
				childNodes = append(childNodes, ch)
				childSubWalks = append(childSubWalks, nil)
				continue
			}
			cVar := c.nextVar("el")
			childVars = append(childVars, cVar)
			childNodes = append(childNodes, ch)
			var subWalks []string
			c.buildTemplate(ch, htmlBuf, cVar, &subWalks, false)
			childSubWalks = append(childSubWalks, subWalks)
		}
		htmlBuf.WriteString("</")
		htmlBuf.WriteString(n.tag)
		htmlBuf.WriteByte('>')

		// Pass 1: Emit ALL DOM path walks FIRST while the cloned template tree is untouched.
		// (Calling replaceWith() before reading prevVar.nextSibling would yield null!)
		if len(childVars) > 0 {
			var prevVar string
			for idx := range childNodes {
				cv := childVars[idx]
				var pathExpr string
				if idx == 0 {
					pathExpr = elVar + ".firstChild"
				} else if prevVar != "" {
					pathExpr = prevVar + ".nextSibling"
				} else {
					pathExpr = fmt.Sprintf("%s.childNodes[%d]", elVar, idx)
				}
				if cv != "" {
					*walks = append(*walks, fmt.Sprintf("const %s: any = %s;", cv, pathExpr))
					prevVar = cv
				} else {
					prevVar = ""
				}
			}

			// Pass 2: Now that every handle is captured, emit nested walks, replaceWith, and bindings.
			for idx, ch := range childNodes {
				cv := childVars[idx]
				if len(childSubWalks[idx]) > 0 {
					*walks = append(*walks, childSubWalks[idx]...)
				} else if run, ok := coalescedRuns[idx]; ok {
					txtVar := c.nextVar("txt")
					*walks = append(*walks, fmt.Sprintf("const %s: Text = document.createTextNode(\"\"); %s.replaceWith(%s);", txtVar, cv, txtVar))
					c.emitCoalescedTextBinding(txtVar+".data", run, walks)
				} else if ch.isExpr {
					c.emitDynamicChild(cv, ch.expr, walks, false)
				} else if !ch.isText && (isComponentTag(ch.tag) || ch.isFragment) {
					// Collect reactive signal deps on non-event props of a child component
					// so modals (`<ForgotPasswordModal open={open} />`) and compat controls update reactively.
					var attrDeps []string
					if isComponentTag(ch.tag) {
						seenDep := map[string]bool{}
						for _, a := range ch.attrs {
							if !a.isExpr || strings.HasPrefix(a.name, "on") {
								continue
							}
							for _, d := range c.collectDeps(a.expr) {
								if !seenDep[d] {
									seenDep[d] = true
									attrDeps = append(attrDeps, d)
								}
							}
						}
					}
					sub := c.childContext()
					if len(attrDeps) > 0 {
						// Do not cache props object when reactive props need fresh evaluation on signal changes.
						sub.propDecls = nil
					}
					expr := sub.emitRoot(ch)
					c.templates = append(c.templates, sub.templates...)
					if len(sub.bindings) > 0 {
						*walks = append(*walks, sub.bindings...)
					}
					if len(attrDeps) > 0 {
						nsVar := c.nextVar("cn")
						c.markFrame()
						c.use("$w")
						c.use("untrack")
						// Touch only the parent's prop dependencies inside $w so the child's own internal
						// state ($g calls inside child components / effects) NEVER leaks into this watcher.
						var depReads []string
						for _, d := range attrDeps {
							if slot, ok := c.signals[d]; ok && strings.HasPrefix(slot, "#") {
								c.use("$g")
								depReads = append(depReads, fmt.Sprintf("$g($, %s);", slot[1:]))
							}
						}
						c.use("toNodes")
						*walks = append(*walks, fmt.Sprintf(
							"let %s: Node[] = []; let %s_n = false; $w($, () => { %s untrack(() => { if (%s_n) return; const _last: any = %s.length > 0 ? %s[%s.length - 1] : null; if (_last && typeof _last.__nnUpdateProps === 'function') { const _desc: any = (%s); _last.__nnUpdateProps(_desc && _desc.$$nn ? _desc.props : {}); return; } for (let _i = 0; _i < %s.length; _i++) { const _old: any = %s[_i]; if (_old && _old.__nnDispose) _old.__nnDispose(); if (_old && _old.parentNode) _old.remove(); } %s = []; let _r: any = (%s); const _ns = toNodes(_r); if (%s.parentNode && _ns.length > 0) { %s = _ns; if ((%s as any)?.__nnNative) %s_n = true; for (let _j = 0; _j < _ns.length; _j++) %s.parentNode.insertBefore(_ns[_j], %s); } }); }); $.c.push(() => { for (let _i = 0; _i < %s.length; _i++) { const _old: any = %s[_i]; if (_old && _old.__nnDispose) _old.__nnDispose(); if (_old && _old.parentNode) _old.remove(); } });",
							nsVar, nsVar, strings.Join(depReads, " "), nsVar, nsVar, nsVar, nsVar, expr, nsVar, nsVar, nsVar, expr, cv, nsVar, c.rewriteExpr(ch.tag), nsVar, cv, cv, nsVar, nsVar,
						))
					} else {
						c.use("toNodes")
						rVar := c.nextVar("r")
						*walks = append(*walks, fmt.Sprintf("let %s: any = (%s); if (%s && typeof %s.then === 'function') { %s.then((_x: any) => { const _ns = toNodes(_x); if (%s.parentNode && _ns.length > 0) %s.replaceWith(..._ns); }); } else { const _ns = toNodes(%s); if (_ns.length > 0) %s.replaceWith(..._ns); else %s.remove(); }",
							rVar, expr, rVar, rVar, rVar, cv, cv, rVar, cv, cv))
					}
				}
			}
		}
	}

	// Emit dynamic attributes, events, refs, and spreads for this element.
	for _, a := range dynAttrs {
		c.emitDynamicAttr(elVar, n.tag, n.attrs, a, walks)
	}
	_ = isRoot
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

func (c *lowerContext) emitCoalescedTextBinding(targetLHS string, run []*jsxNode, walks *[]string) {
	var tmpl strings.Builder
	tmpl.WriteByte('`')
	seenDep := map[string]bool{}
	var deps []string
	for _, ch := range run {
		if ch.isText {
			tmpl.WriteString(escapeTemplateChunk(ch.text))
		} else if ch.isExpr {
			rewritten := c.rewriteExpr(ch.expr)
			tmpl.WriteString("${(")
			tmpl.WriteString(rewritten)
			tmpl.WriteString(") ?? \"\"}")
			for _, d := range c.collectDeps(ch.expr) {
				if !seenDep[d] {
					seenDep[d] = true
					deps = append(deps, d)
				}
			}
		}
	}
	tmpl.WriteByte('`')
	assign := fmt.Sprintf("%s = %s;", targetLHS, tmpl.String())
	hasTree, boxDeps := c.hasTreeDeps(deps)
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

func (c *lowerContext) emitDynamicChild(targetVar, rawExpr string, walks *[]string, isContainer bool) {
	if emitted, ok := c.tryLowerMap(targetVar, rawExpr); ok {
		*walks = append(*walks, emitted)
		return
	}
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
			c.use("$w")
			insVar := c.nextVar("ins")
			*walks = append(*walks, fmt.Sprintf("const %s: Node[] = []; $w(null, () => { insert(%s, (%s), %s); });", insVar, targetVar, rewritten, insVar))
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
		} else {
			*walks = append(*walks, fmt.Sprintf(
				"let %s: any = (%s); if (%s && typeof %s.then === 'function') { %s.then((_r: any) => { const _ns = toNodes(_r); if (%s.parentNode && _ns.length > 0) %s.replaceWith(..._ns); else if (%s.parentNode) %s.remove(); }, (_e: any) => { if (_e && String(_e.message || '').startsWith('NEXT_REDIRECT:') && _e.url && typeof window !== 'undefined') { window.history.replaceState(null, '', _e.url); window.dispatchEvent(new PopStateEvent('popstate')); } else console.error('[native-next] async slot error:', _e); }); } else { const _ns = toNodes(%s); if (_ns.length > 0) %s.replaceWith(..._ns); else %s.remove(); }",
				vVar, rewritten, vVar, vVar, vVar, targetVar, targetVar, targetVar, targetVar, vVar, targetVar, targetVar,
			))
		}
		return
	}
	// Reactive child slot: use `insert(anchor, val, prev)` so primitives update a single Text node
	// in-place while DOM Nodes / Fragments / $$nn descriptors / Arrays mount properly without stringifying.
	c.use("insert")
	insVar := c.nextVar("ins")
	*walks = append(*walks, fmt.Sprintf("const %s: Node[] = [];", insVar))
	hasTree, boxDeps := c.hasTreeDeps(deps)
	if hasTree && len(boxDeps) == 0 {
		c.markFrame()
		c.use("$w")
		*walks = append(*walks, fmt.Sprintf("$w($, () => { insert(%s, (%s), %s); });", targetVar, rewritten, insVar))
		return
	}
	uVar := c.nextVar("u")
	*walks = append(*walks, fmt.Sprintf("const %s = (): void => { insert(%s, (%s), %s); };", uVar, targetVar, rewritten, insVar))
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
	if a.name == "ref" {
		rewritten := c.rewriteExpr(a.expr)
		*walks = append(*walks, fmt.Sprintf("{ const _ref: any = (%s); if (typeof _ref === 'function') _ref(%s); else if (_ref) _ref.current = %s; }", rewritten, elVar, elVar))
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
		ev := strings.ToLower(rawName)
		if ev == "change" && !usesNativeChangeEvent(tag, attrs) {
			ev = "input"
		} else if ev == "doubleclick" {
			ev = "dblclick"
		}
		rewrittenEv := c.rewriteExpr(a.expr)
		if capture {
			*walks = append(*walks, fmt.Sprintf("%s.addEventListener(%q, %s, true);", elVar, ev, rewrittenEv))
		} else if isDelegatedEvent(ev) {
			// Single-handler root event delegation: store directly on DOM node as `el.$$<ev>`.
			*walks = append(*walks, fmt.Sprintf("%s.$$%s = %s;", elVar, ev, rewrittenEv))
		} else {
			*walks = append(*walks, fmt.Sprintf("%s.addEventListener(%q, %s);", elVar, ev, rewrittenEv))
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
			if hasTree && len(boxDeps) == 0 {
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
		} else {
			*walks = append(*walks, applyStyle)
		}
		return
	}
	rewritten := c.rewriteExpr(a.expr)
	deps := c.collectDeps(a.expr)
	if isDOMProp(a.name) {
		if len(deps) > 0 {
			hasTree, boxDeps := c.hasTreeDeps(deps)
			if hasTree && len(boxDeps) == 0 {
				c.markFrame()
				c.use("$w")
				*walks = append(*walks, fmt.Sprintf("$w($, () => { %s.%s = (%s) ?? ''; });", elVar, a.name, rewritten))
			} else {
				uVar := c.nextVar("u")
				*walks = append(*walks, fmt.Sprintf("const %s = () => { %s.%s = (%s) ?? ''; };", uVar, elVar, a.name, rewritten))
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
		} else {
			*walks = append(*walks, fmt.Sprintf("%s.%s = (%s) ?? '';", elVar, a.name, rewritten))
		}
		return
	}
	attrName := htmlAttrName(a.name)
	if len(deps) > 0 {
		hasTree, boxDeps := c.hasTreeDeps(deps)
		if hasTree && len(boxDeps) == 0 {
			c.markFrame()
			c.use("$w")
			*walks = append(*walks, fmt.Sprintf("$w($, () => { const _v: any = (%s); if (_v == null || _v === false) %s.removeAttribute(%q); else %s.setAttribute(%q, _v === true ? '' : String(_v)); });", rewritten, elVar, attrName, elVar, attrName))
		} else {
			uVar := c.nextVar("u")
			*walks = append(*walks, fmt.Sprintf("const %s = () => { const _v: any = (%s); if (_v == null || _v === false) %s.removeAttribute(%q); else %s.setAttribute(%q, _v === true ? '' : String(_v)); };", uVar, rewritten, elVar, attrName, elVar, attrName))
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
	} else {
		*walks = append(*walks, fmt.Sprintf("{ const _v: any = (%s); if (_v == null || _v === false) %s.removeAttribute(%q); else %s.setAttribute(%q, _v === true ? '' : String(_v)); }", rewritten, elVar, attrName, elVar, attrName))
	}
}

func isMapExpr(expr string) bool {
	_, ok := tsshim.ParseMapCall(expr)
	return ok
}

func (c *lowerContext) tryLowerMap(anchorVar, expr string) (string, bool) {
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
	keySigMap := map[string]string{}
	keyOnRaw := tsshim.RewriteExprIdentifiers(keyExpr, map[string]string{itemName: "", idxName: ""}, nil, nil, "")
	keyOnRaw = strings.ReplaceAll(keyOnRaw, itemName+".v", "_raw")
	keyOnRaw = strings.ReplaceAll(keyOnRaw, idxName+".v", "_j")
	_ = keySigMap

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

	var b strings.Builder
	b.WriteString(fmt.Sprintf("let %s: any[] = [];\n", entriesVar))
	b.WriteString(fmt.Sprintf("const _mk%s = (_raw: any, _j: number): any => { const %s: { v: any; s: Set<() => void> } = { v: _raw, s: new Set() }; const %s: { v: number; s: Set<() => void> } = { v: _j, s: new Set() }; const _key = (%s); %s; let _rn: any = %s; while (_rn && _rn.$$nn) _rn = _rn.__nnRender(); return { k: _key, n: _rn, it: %s, ix: %s }; };\n",
		uVar, itemName, idxName, keyOnRaw, strings.Join(sub.bindings, " "), itemRoot, itemName, idxName))
	b.WriteString(fmt.Sprintf("const %s = (): void => {\n", uVar))
	b.WriteString(fmt.Sprintf("  const _list: any[] = (%s) || [];\n", arrRewritten))
	b.WriteString(fmt.Sprintf("  const _prev = new Map<any, any>();\n  for (let _k = 0; _k < %s.length; _k++) _prev.set(%s[_k].k, %s[_k]);\n", entriesVar, entriesVar, entriesVar))
	b.WriteString("  const _next: any[] = []; const _seen = new Set<any>();\n")
	b.WriteString("  for (let _j = 0; _j < _list.length; _j++) {\n")
	b.WriteString("    const _raw = _list[_j];\n")
	b.WriteString(fmt.Sprintf("    const _key = (%s); _seen.add(_key);\n", keyOnRaw))
	b.WriteString("    let _en = _prev.get(_key);\n")
	b.WriteString("    if (_en) { _en.it.v = _raw; for (const _f of _en.it.s) _f(); _en.ix.v = _j; for (const _f of _en.ix.s) _f(); }\n")
	b.WriteString(fmt.Sprintf("    else { _en = _mk%s(_raw, _j); }\n", uVar))
	b.WriteString("    _next.push(_en);\n  }\n")
	b.WriteString(fmt.Sprintf("  for (let _k = 0; _k < %s.length; _k++) if (!_seen.has(%s[_k].k)) { if (%s[_k].n.__nnDispose) %s[_k].n.__nnDispose(); %s[_k].n.remove(); }\n", entriesVar, entriesVar, entriesVar, entriesVar, entriesVar))
	b.WriteString(fmt.Sprintf("  let _ref: any = %s; const _p = %s.parentNode;\n", anchorVar, anchorVar))
	b.WriteString("  if (_p) for (let _k = _next.length - 1; _k >= 0; _k--) { if (_next[_k].n.nextSibling !== _ref) _p.insertBefore(_next[_k].n, _ref); _ref = _next[_k].n; }\n")
	b.WriteString(fmt.Sprintf("  %s = _next;\n};\n", entriesVar))
	hasTree, boxDeps := c.hasTreeDeps(deps)
	for _, d := range boxDeps {
		b.WriteString(fmt.Sprintf("%s.s.add(%s);\n", d, uVar))
	}
	if hasTree {
		c.markFrame()
		c.use("$w")
		b.WriteString(fmt.Sprintf("$w($, %s);", uVar))
	} else {
		b.WriteString(fmt.Sprintf("%s();", uVar))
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
	var b strings.Builder
	b.WriteString(fmt.Sprintf("let %s: boolean | undefined; let %s: Node[] = [];\n", kVar, nVar))
	b.WriteString(fmt.Sprintf("const %s = (): void => {\n", uVar))
	b.WriteString(fmt.Sprintf("  const _next = Boolean(%s);\n", rewrittenCond))
	b.WriteString(fmt.Sprintf("  if (_next === %s) return;\n", kVar))
	b.WriteString(fmt.Sprintf("  for (let _i = 0; _i < %s.length; _i++) { const _o: any = %s[_i]; if (_o && _o.__nnDispose) _o.__nnDispose(); if (_o && _o.parentNode) _o.remove(); }\n  %s = [];\n", nVar, nVar, nVar))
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
	if hasTree {
		c.markFrame()
		c.use("$w")
		b.WriteString(fmt.Sprintf("$w($, %s);\n", uVar))
	} else {
		b.WriteString(fmt.Sprintf("%s();", uVar))
	}
	return b.String()
}

func (c *lowerContext) childContext() *lowerContext {
	return &lowerContext{
		helpers:      c.helpers,
		signals:      cloneMap(c.signals),
		memos:        c.memos,
		staticArrays: c.staticArrays,
		propName:     c.propName,
		propsMap:     c.propsMap,
		propKeys:     c.propKeys,
		localVars:    c.localVars,
		nodeID:       c.nodeID,
		tmplID:       c.tmplID,
		isSub:        true,
		file:         c.file,
		diags:        c.diags,
		usesFrame:    c.usesFrame,
		propDecls:    c.propDecls,
	}
}

// --- Expression & Lexing Helpers ---

func skipWS(s string, i int) int {
	for i < len(s) && unicode.IsSpace(rune(s[i])) {
		i++
	}
	return i
}

func isTagChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-' || b == '.'
}

func isAttrChar(b byte) bool {
	return isTagChar(b) || b == ':'
}

func isComponentTag(tag string) bool {
	if tag == "" {
		return false
	}
	return (tag[0] >= 'A' && tag[0] <= 'Z') || strings.ContainsRune(tag, '.')
}

// isBorrowedPropExpr classifies whether rawExpr reads a non-children component prop
// (potential borrowed parent state slot in the Flat State Tree $T).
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
	return false
}

func isVoidTag(tag string) bool {
	switch strings.ToLower(tag) {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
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
