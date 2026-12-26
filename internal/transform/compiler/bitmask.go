package compiler

import (
	"fmt"
	"strings"

	tsshim "github.com/microsoft/TypeScript/tsc/shim"
)

// bitSlot describes a single compile-time reduced state variable mapped to bit (1 << idx)
// inside a component's 32-bit dirty bitmask `_d`.
type bitSlot struct {
	idx     int
	bit     int
	name    string
	nextVar string
}

// bitUpdate records a DOM updater gated by a static bitmask `mask`.
type bitUpdate struct {
	mask int
	fn   string
	body string // inlined statement body (avoids per-mount closure alloc & indirect call)
}

// bitMemo records a Phase 1.5 cached `useMemo` (or unified expression dependency)
// that owns its own bit in `_c` (state flush) and/or `_m` (prop flush) and short-circuits
// downstream DOM updates, child prop pushes, and passive effects via `Object.is`.
type bitMemo struct {
	name        string // local `let` variable name (e.g. `isAdult` or `_ed$1`)
	initExpr    string // JS expression or IIFE producing the memoized value
	depState    int    // trigger mask in `_c` (-1 = every state commit, >0 = bitmask, 0 = none)
	depProp     int    // trigger mask in `_m` (-1 = every prop push, >0 = bitmask, 0 = none)
	ownState    int    // bit OR'd into `_c` when !Object.is(prev, next) (0 if none)
	ownProp     int    // bit OR'd into `_m` when !Object.is(prev, next) (0 if none)
	isImplicit  bool   // true for compiler-synthesized expr dep memos (need `let name: any = init;` emitted)
	dynDepsVar  string // optional runtime deps array cache var for dynamic/spread deps
	dynDepsExpr string // optional runtime deps array expression
}

// bitEffect records a compile-time specialized passive useEffect hook.
type bitEffect struct {
	stateMask   int    // 0 = mount/prop only, -1 = omitted deps (every state commit), >0 = state bitmask
	propMask    int    // 0 = none, -1 = omitted deps (every prop push), >0 = prop bitmask
	fn          string // setup function name (_ef$N)
	clVar       string // cleanup variable name (_ef$N_c) or "" when setup has no return
	dynDepsVar  string // optional runtime deps array cache var for dynamic/spread deps
	dynDepsExpr string // optional runtime deps array expression
}

// bitMountEffect holds a passive/layout/insertion effect's hoisted declaration, mount call, and cleanup var.
type bitMountEffect struct {
	decl  string
	call  string
	clVar string
}

// bitState holds shared component-level bitmask reduction metadata across childContext clones.
type bitState struct {
	enabled        bool
	nextBitIdx     int
	slots          []bitSlot
	slotByName     map[string]int      // stateVar or cachedMemo -> bit (1 << idx) in `_c`
	memoMasks      map[string]int      // un-cached derived getter name -> union of state bits
	memos          []bitMemo           // Phase 1.5: cached memos & unified expr deps in topological order
	exprMemoByExpr map[string]*bitMemo // dedup map for implicit expr deps (e.g. `profile.id`)
	usedCtxSlots     map[string]bool // tracks lowered destructured `_ctx$N` slots in Pass 2
	usedReducerSlots map[string]bool // tracks lowered destructured `_red$N` slots in Pass 2
	usedSesSlots     map[string]bool // tracks lowered destructured `_ses$N` slots in Pass 2
	usedMemoVars     map[string]bool // tracks lowered destructured `_mem$N` containers in Pass 2
	destrMemoNames []string            // ordered list of Pass-1 allocated `_mem$N` container names
	domUpdates     []bitUpdate         // Phase 2: DOM updates (`if (_c & mask) _u(_c);`)
	effects               []bitEffect      // Phase 3: passive effects (Phase 3a cleanups, Phase 3b setups)
	mountEffects          []bitMountEffect // initial mount passive effect declarations & calls
	layoutEffects         []bitEffect      // Phase 2.5: synchronous useLayoutEffect updaters (after DOM, before paint)
	mountLayoutEffects    []bitMountEffect // initial mount synchronous useLayoutEffect & useImperativeHandle declarations & calls
	layoutDisposes        []string         // useLayoutEffect cleanups on `_el.__nnLayoutDispose` (runs BEFORE ref detach!)
	insertionEffects      []bitEffect      // Phase 1.8: synchronous useInsertionEffect updaters (before DOM mutation)
	mountInsertionEffects []bitMountEffect // initial mount synchronous useInsertionEffect declarations & calls
	refDisposes           []string         // fast-path ref.current = null (runs BEFORE effect cleanups, matching React 19)
	disposes       []string            // cleanup statements on `_el.__nnDispose`
	hasDynSubs     bool                // true if any dynamic sub-branch (.map / conditional) reads parent state
}

func (bs *bitState) allocBit() int {
	if bs.nextBitIdx >= 30 {
		return 0
	}
	bit := 1 << bs.nextBitIdx
	bs.nextBitIdx++
	return bit
}

func (bs *bitState) addSlot(name string) bitSlot {
	idx := bs.nextBitIdx
	bit := bs.allocBit()
	sl := bitSlot{
		idx:     idx,
		bit:     bit,
		name:    name,
		nextVar: fmt.Sprintf("_n$%d", len(bs.slots)),
	}
	bs.slots = append(bs.slots, sl)
	if name != "" && bit != 0 {
		bs.slotByName[name] = bit
	}
	return sl
}

func (bs *bitState) hasPropMemos() bool {
	for _, m := range bs.memos {
		if m.depProp != 0 {
			return true
		}
	}
	return false
}

func (bs *bitState) hasStateEffects() bool {
	for _, ef := range bs.effects {
		if ef.stateMask != 0 {
			return true
		}
	}
	return false
}

func (bs *bitState) stateEffectsUnionMask() (int, bool) {
	u := 0
	for _, ef := range bs.effects {
		if ef.stateMask < 0 {
			return -1, true
		}
		u |= ef.stateMask
	}
	return u, false
}

func (bs *bitState) hasPropEffects() bool {
	for _, ef := range bs.effects {
		if ef.propMask != 0 {
			return true
		}
	}
	return false
}

func (bs *bitState) hasPropInsertionEffects() bool {
	for _, ef := range bs.insertionEffects {
		if ef.propMask != 0 {
			return true
		}
	}
	return false
}

func (bs *bitState) hasPropLayoutEffects() bool {
	for _, ef := range bs.layoutEffects {
		if ef.propMask != 0 {
			return true
		}
	}
	return false
}

func (bs *bitState) propEffectsUnionMask() (mask int, allProps bool) {
	for _, ef := range bs.effects {
		if ef.propMask == -1 {
			return -1, true
		}
		mask |= ef.propMask
	}
	return mask, false
}

func (c *lowerContext) isBitMode() bool {
	return c.bit != nil && c.bit.enabled
}

func (c *lowerContext) allocPropBit() int {
	if c.nextPropBit >= 30 {
		return 0
	}
	bit := 1 << c.nextPropBit
	c.nextPropBit++
	return bit
}

// ensureExprMemo creates (or reuses) a Phase 1.5 cached `bitMemo` for an expression dependency
// such as `profile.id` or `count > 0`, unifying `useEffect` and `useMemo` expression deps
// onto the exact same bitmask short-circuiting mechanism.
func (c *lowerContext) ensureExprMemo(rawExpr string) (stateBit, propBit int) {
	de := strings.TrimSpace(rawExpr)
	if de == "" || !c.isBitMode() {
		return 0, 0
	}
	rewritten := c.rewriteExpr(de)
	if c.bit.exprMemoByExpr == nil {
		c.bit.exprMemoByExpr = map[string]*bitMemo{}
	}
	if existing, ok := c.bit.exprMemoByExpr[rewritten]; ok {
		return existing.ownState, existing.ownProp
	}
	sMask := c.depsBitmask(c.collectDeps(de))
	pMask := c.propMaskForExpr(de)
	if sMask == 0 && pMask == 0 {
		readsRefCurrent := false
		for refName := range c.refs {
			if strings.Contains(de, refName+".current") {
				readsRefCurrent = true
				break
			}
		}
		if !readsRefCurrent {
			return 0, 0
		}
		// Mutable ref.current dep: re-evaluate with Object.is whenever any state or prop flushes.
		sMask = -1
		pMask = -1
	}
	ownS := 0
	if sMask != 0 {
		ownS = c.bit.allocBit()
	}
	ownP := 0
	if pMask != 0 {
		ownP = c.allocPropBit()
	}
	if ownS == 0 && ownP == 0 {
		return sMask, pMask
	}
	bm := bitMemo{
		name:       c.nextVar("ed"),
		initExpr:   "(" + rewritten + ")",
		depState:   sMask,
		depProp:    pMask,
		ownState:   ownS,
		ownProp:    ownP,
		isImplicit: true,
	}
	c.bit.memos = append(c.bit.memos, bm)
	c.bit.exprMemoByExpr[rewritten] = &c.bit.memos[len(c.bit.memos)-1]
	return ownS, ownP
}

// buildPerPropMaskExpr builds an exact `_cm`-gated prop bitmask expression for a child
// component `<Child a={a} b={b} />` so only the specific child prop bits whose parent
// state/memo bits actually committed are pushed into `_el.$u(_pm)`.
func (c *lowerContext) buildPerPropMaskExpr(tagExpr string, attrs []jsxAttr) (int, string) {
	totalMask := 0
	var parts []string
	for _, a := range attrs {
		if !a.isExpr || isStaticInlineHandler(a) {
			continue
		}
		aMask := c.depsBitmask(c.collectDeps(a.expr))
		if aMask == 0 {
			continue
		}
		totalMask |= aMask
		parts = append(parts, fmt.Sprintf("((_cm & %d) ? ((%s as any)?.$m?.[%q] || 0) : 0)", aMask, tagExpr, a.name))
	}
	if len(parts) == 0 {
		return 0, "0"
	}
	return totalMask, strings.Join(parts, " | ")
}

// propMaskForExpr computes the static bitmask of destructured component props (directly
// or transitively via prop-derived memos) referenced by `rawExpr`.
func (c *lowerContext) propMaskForExpr(rawExpr string) int {
	if len(c.propBits) == 0 && len(c.propMemoMasks) == 0 {
		return 0
	}
	depKeys := make(map[string]string, len(c.propBits)+len(c.propMemoMasks))
	for k := range c.propBits {
		depKeys[k] = "prop"
	}
	for k := range c.propMemoMasks {
		depKeys[k] = "memo"
	}
	deps := tsshim.CollectExprDeps(rawExpr, depKeys, nil)
	if len(deps) == 0 {
		return 0
	}
	mask := 0
	for _, d := range deps {
		if pb, ok := c.propBits[d]; ok {
			mask |= pb
		}
		if pm, ok := c.propMemoMasks[d]; ok {
			mask |= pm
		}
	}
	return mask
}

// depsBitmask computes the static bitwise OR mask of all bitmask state slots & cached memos
// (directly or transitively via derived getters) referenced by `deps`.
func (c *lowerContext) depsBitmask(deps []string) int {
	if !c.isBitMode() {
		return 0
	}
	mask := 0
	for _, d := range deps {
		if b, ok := c.bit.slotByName[d]; ok {
			mask |= b
		}
		if mb, ok := c.bit.memoMasks[d]; ok {
			mask |= mb
		}
	}
	return mask
}

// rewriteSignalsForAST returns the signal map to pass to `tsshim.RewriteExprIdentifiers` /
// `RewriteBodyIdentifiers`. In bitmask mode, component-level bitmask slots & cached memos (`"@..."`)
// are omitted so they stay direct local `let` variable reads (`count` / `sorted`),
// while nested `.map()` box signals (`""`) are preserved so they rewrite to `item.v`.
func (c *lowerContext) rewriteSignalsForAST() map[string]string {
	if !c.isBitMode() {
		return c.signals
	}
	out := make(map[string]string)
	for k, v := range c.signals {
		if !strings.HasPrefix(v, "@") {
			out[k] = v
		}
	}
	return out
}

// isNonFunctionLiteral reports whether a JS initializer expression is statically guaranteed
// NOT to be a function (numbers, strings, booleans, null, undefined, array/object literals),
// avoiding a runtime `typeof _iv === "function"` check for React 19 lazy initializers.
func isNonFunctionLiteral(expr string) bool {
	s := strings.TrimSpace(expr)
	if s == "" || s == "null" || s == "undefined" || s == "true" || s == "false" || s == "NaN" {
		return true
	}
	switch s[0] {
	case '"', '\'', '`', '[', '{', '-', '+', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return true
	}
	return false
}

// propMaskForDeps computes the static bitmask of destructured props & prop-dependent
// cached memos referenced by `deps`.
func (c *lowerContext) propMaskForDeps(deps []string) int {
	mask := 0
	for _, d := range deps {
		if pb, ok := c.propBits[d]; ok {
			mask |= pb
		}
		if pm, ok := c.propMemoMasks[d]; ok {
			mask |= pm
		}
	}
	return mask
}

// emitBitWatch emits a compile-time bitmask-gated DOM updater (Phase 2 of `_fl()`),
// replacing `$w($, ...)` with zero Map/Set/Frame overhead.
func (c *lowerContext) emitBitWatch(deps []string, fnBody string, walks *[]string) {
	mask := c.depsBitmask(deps)
	pm := c.propMaskForDeps(deps)
	_, boxDeps := c.hasTreeDeps(deps)
	canInline := !c.isSub && len(boxDeps) == 0 && !(mask > 0 && pm > 0) && !strings.Contains(fnBody, "return") && !strings.Contains(fnBody, "_cm")
	if canInline {
		*walks = append(*walks, fmt.Sprintf("{ %s }", fnBody))
		if pm > 0 {
			c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, body: fnBody})
		} else if mask > 0 {
			c.bit.domUpdates = append(c.bit.domUpdates, bitUpdate{mask: mask, body: fnBody})
		}
		return
	}
	uVar := c.nextVar("u")
	*walks = append(*walks, fmt.Sprintf("const %s = (_cm: number = 0): void => { %s }; %s(0);", uVar, fnBody, uVar))
	for _, d := range boxDeps {
		*walks = append(*walks, fmt.Sprintf("%s.s.add(%s);", d, uVar))
	}
	if !c.isSub && pm > 0 {
		c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, fn: uVar})
	}
	if mask == 0 {
		return
	}
	if c.isSub {
		c.bit.hasDynSubs = true
		c.use("onCleanup")
		*walks = append(*walks, fmt.Sprintf(
			"const %s_e: [number, (_c?: number) => void] = [%d, %s]; _ds.push(%s_e); onCleanup(() => { const _di = _ds.indexOf(%s_e); if (_di >= 0) { const _dl = _ds.pop()!; if (_di < _ds.length) _ds[_di] = _dl; } });",
			uVar, mask, uVar, uVar, uVar,
		))
	} else {
		c.bit.domUpdates = append(c.bit.domUpdates, bitUpdate{mask: mask, fn: uVar})
	}
}

// emitMemoPhase emits Phase 1.5 topological cached memo recomputation with `Object.is`
// bit-short-circuiting into `maskVar` (`_c` for state flush, `_m` for prop push `$u`).
func emitMemoPhase(b *strings.Builder, memos []bitMemo, maskVar string, isProp bool) {
	for i, m := range memos {
		dep := m.depState
		own := m.ownState
		if isProp {
			dep = m.depProp
			own = m.ownProp
		}
		if dep == 0 {
			continue
		}
		cond := maskVar
		if dep > 0 {
			cond = fmt.Sprintf("%s & %d", maskVar, dep)
		}
		if m.dynDepsVar != "" {
			if own != 0 {
				fmt.Fprintf(b, "    if (%s) { const _dn$%d = (%s); if ($depsChanged(%s, _dn$%d)) { %s = _dn$%d; const _mv$%d = %s; if (!Object.is(%s, _mv$%d)) { %s = _mv$%d; %s |= %d; } } }\n",
					cond, i, m.dynDepsExpr, m.dynDepsVar, i, m.dynDepsVar, i, i, m.initExpr, m.name, i, m.name, i, maskVar, own)
			} else {
				fmt.Fprintf(b, "    if (%s) { const _dn$%d = (%s); if ($depsChanged(%s, _dn$%d)) { %s = _dn$%d; %s = %s; } }\n",
					cond, i, m.dynDepsExpr, m.dynDepsVar, i, m.dynDepsVar, i, m.name, m.initExpr)
			}
			continue
		}
		if own != 0 {
			fmt.Fprintf(b, "    if (%s) { const _mv$%d = %s; if (!Object.is(%s, _mv$%d)) { %s = _mv$%d; %s |= %d; } }\n",
				cond, i, m.initExpr, m.name, i, m.name, i, maskVar, own)
		} else {
			fmt.Fprintf(b, "    if (%s) { %s = %s; }\n", cond, m.name, m.initExpr)
		}
	}
}

// emitEffectPhase emits Phase 3a (all dirty cleanups) followed by Phase 3b (all dirty setups)
// for effects matching `maskVar` (`_c` for state flush, `_pm` for prop flush).
func emitEffectPhase(b *strings.Builder, effects []bitEffect, maskVar string, isProp bool) {
	type activeEff struct {
		ef   bitEffect
		cond string
	}
	var active []activeEff
	for idx, ef := range effects {
		m := ef.stateMask
		if isProp {
			m = ef.propMask
		}
		if m == 0 {
			continue
		}
		cond := "true"
		if m > 0 {
			cond = fmt.Sprintf("%s & %d", maskVar, m)
		}
		if ef.dynDepsVar != "" {
			flag := fmt.Sprintf("_dr$%d", idx)
			fmt.Fprintf(b, "    let %s = false; if (%s) { const _dn$%d = (%s); if ($depsChanged(%s, _dn$%d)) { %s = _dn$%d; %s = true; } }\n",
				flag, cond, idx, ef.dynDepsExpr, ef.dynDepsVar, idx, ef.dynDepsVar, idx, flag)
			cond = flag
		}
		active = append(active, activeEff{ef: ef, cond: cond})
	}
	if len(active) == 0 {
		return
	}
	// Phase 3a: ALL dirty cleanups first (React 19 batch cleanup-before-setup order)
	for _, ae := range active {
		if ae.ef.clVar == "" {
			continue
		}
		if ae.cond == "true" {
			fmt.Fprintf(b, "    if (typeof %s === 'function') { try { %s(); } catch {} %s = null; }\n", ae.ef.clVar, ae.ef.clVar, ae.ef.clVar)
		} else {
			fmt.Fprintf(b, "    if ((%s) && typeof %s === 'function') { try { %s(); } catch {} %s = null; }\n", ae.cond, ae.ef.clVar, ae.ef.clVar, ae.ef.clVar)
		}
	}
	// Phase 3b: ALL dirty setups second
	for _, ae := range active {
		callExpr := fmt.Sprintf("%s()", ae.ef.fn)
		if ae.ef.clVar != "" {
			callExpr = fmt.Sprintf("%s = %s()", ae.ef.clVar, ae.ef.fn)
		}
		if ae.cond == "true" {
			fmt.Fprintf(b, "    %s;\n", callExpr)
		} else {
			fmt.Fprintf(b, "    if (%s) %s;\n", ae.cond, callExpr)
		}
	}
}

// emitFlushFn generates the component-local `_fl = (): void => { ... };` microtask commit
// function with:
//   - Phase 1: atomic `Object.is` commit of all dirty state slots
//   - Phase 1.5: topological cached `useMemo` & unified expr dep recomputation (`Object.is` bit-short-circuit)
//   - Phase 1.8: synchronous `useInsertionEffect`
//   - Phase 2: static bitmask DOM updates (inlined or `_u(_c)`) + dynamic sub-branch list
//   - Phase 2.5: synchronous `useLayoutEffect`
//   - Phase 3: `$qp` coalesced passive effects (`_fls`)
func (bs *bitState) emitFlushFn() string {
	var b strings.Builder
	b.WriteString("_fl = (): void => {\n")
	b.WriteString("    if (_d <= 0) return;\n")
	singleSlot := len(bs.slots) == 1 && bs.slots[0].name != "" && bs.slots[0].bit != 0
	if singleSlot && len(bs.memos) == 0 && !bs.hasDynSubs {
		sl := bs.slots[0]
		fmt.Fprintf(&b, "    _d = 0;\n    if (Object.is(%s, %s)) return;\n    %s = %s;\n", sl.name, sl.nextVar, sl.name, sl.nextVar)
		if len(bs.insertionEffects) > 0 {
			b.WriteString("    const _c = 1;\n")
			emitEffectPhase(&b, bs.insertionEffects, "_c", false)
		}
		for _, u := range bs.domUpdates {
			if u.body != "" {
				fmt.Fprintf(&b, "    { %s }\n", u.body)
			} else {
				fmt.Fprintf(&b, "    %s(1);\n", u.fn)
			}
		}
		if bs.hasStateLayoutEffects() {
			b.WriteString("    if (!_el) $ql(_fll); _el |= 1;\n")
		}
		if bs.hasStateEffects() {
			b.WriteString("    if (!_es) $qp(_fls); _es |= 1;\n")
		}
		b.WriteString("  };")
		return b.String()
	}
	if singleSlot {
		sl := bs.slots[0]
		fmt.Fprintf(&b, "    _d = 0;\n    if (Object.is(%s, %s)) return;\n    %s = %s;\n    let _c = 1;\n", sl.name, sl.nextVar, sl.name, sl.nextVar)
	} else {
		b.WriteString("    const _dm = _d; _d = 0;\n")
		b.WriteString("    let _c = 0;\n")
		for _, sl := range bs.slots {
			if sl.name == "" {
				continue
			}
			fmt.Fprintf(&b, "    if ((_dm & %d) && !Object.is(%s, %s)) { %s = %s; _c |= %d; }\n",
				sl.bit, sl.name, sl.nextVar, sl.name, sl.nextVar, sl.bit)
		}
		b.WriteString("    if (!_c) return;\n")
	}
	emitMemoPhase(&b, bs.memos, "_c", false)
	emitEffectPhase(&b, bs.insertionEffects, "_c", false)
	for _, u := range bs.domUpdates {
		if u.body != "" {
			fmt.Fprintf(&b, "    if (_c & %d) { %s }\n", u.mask, u.body)
		} else {
			fmt.Fprintf(&b, "    if (_c & %d) %s(_c);\n", u.mask, u.fn)
		}
	}
	if bs.hasDynSubs {
		b.WriteString("    for (let _i = 0; _i < _ds.length; _i++) { if (_c & _ds[_i][0]) _ds[_i][1](_c); }\n")
	}
	if bs.hasStateLayoutEffects() {
		uMask, allState := bs.stateLayoutEffectsUnionMask()
		if allState {
			b.WriteString("    if (!_el) $ql(_fll); _el |= _c;\n")
		} else if uMask > 0 {
			fmt.Fprintf(&b, "    if (_c & %d) { if (!_el) $ql(_fll); _el |= _c; }\n", uMask)
		}
	}
	if bs.hasStateEffects() {
		uMask, allState := bs.stateEffectsUnionMask()
		if allState {
			b.WriteString("    if (!_es) $qp(_fls); _es |= _c;\n")
		} else if uMask > 0 {
			fmt.Fprintf(&b, "    if (_c & %d) { if (!_es) $qp(_fls); _es |= _c; }\n", uMask)
		}
	}
	b.WriteString("  };")
	return b.String()
}

// hasStateLayoutEffects reports whether any state-driven layout effects exist.
func (bs *bitState) hasStateLayoutEffects() bool {
	for _, ef := range bs.layoutEffects {
		if ef.stateMask != 0 {
			return true
		}
	}
	return false
}

// stateLayoutEffectsUnionMask returns the OR of all stateMasks in bs.layoutEffects.
func (bs *bitState) stateLayoutEffectsUnionMask() (int, bool) {
	u := 0
	for _, ef := range bs.layoutEffects {
		if ef.stateMask < 0 {
			return -1, true
		}
		if ef.stateMask > 0 {
			u |= ef.stateMask
		}
	}
	return u, false
}

// emitStateLayoutEffectsFlushFn generates `_fll = (): void => { ... };` to run state-triggered
// layout effects in global Phase 2.5 after all components finish DOM writes.
func (bs *bitState) emitStateLayoutEffectsFlushFn() string {
	var b strings.Builder
	b.WriteString("const _fll = (): void => {\n")
	b.WriteString("    if (_d < 0 || !_el) return;\n")
	b.WriteString("    const _cm = _el; _el = 0;\n")
	emitEffectPhase(&b, bs.layoutEffects, "_cm", false)
	b.WriteString("  };")
	return b.String()
}

// emitStateEffectsFlushFn generates `_fls = (): void => { ... };` to coalesce and run
// state-triggered passive effects once per flush with zero per-flush closure allocation.
func (bs *bitState) emitStateEffectsFlushFn() string {
	var b strings.Builder
	b.WriteString("const _fls = (): void => {\n")
	b.WriteString("    if (_d < 0 || !_es) return;\n")
	b.WriteString("    const _cm = _es; _es = 0;\n")
	emitEffectPhase(&b, bs.effects, "_cm", false)
	b.WriteString("  };")
	return b.String()
}

// emitPropEffectsFlushFn generates `_fle = (): void => { ... };` to run prop-triggered
// passive effects asynchronously after parent/child DOM commit.
func (bs *bitState) emitPropEffectsFlushFn() string {
	var b strings.Builder
	b.WriteString("const _fle = (): void => {\n")
	b.WriteString("    if (_d < 0 || !_ep) return;\n")
	b.WriteString("    const _pm = _ep; _ep = 0;\n")
	emitEffectPhase(&b, bs.effects, "_pm", true)
	b.WriteString("  };")
	return b.String()
}
