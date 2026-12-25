# React 19 `useCallback` — Official Spec, Bitmask AOT Design & Backwards Regressions

## 1. Official React 19 Specification
`useCallback(fn, deps)` is semantically equivalent to `useMemo(() => fn, deps)`:
1. **Reference Identity (`Object.is`):**
   - `useCallback(fn, [])`: returns the exact same function reference for the component's entire lifetime.
   - `useCallback(fn, [a, b])`: preserves the same function reference across renders while `Object.is(prev, next)` holds for every dep; returns a **new** function reference when any dep changes.
   - `useCallback(fn, [...dynDeps])`: returns a new function reference only when `$depsChanged(prev, next)` is true.
   - `useCallback(fn)` (omitted deps): returns a new function reference on every render.
2. **Closure-Snapshot Semantics:**
   - Variables captured by `fn` are snapshotted to the render in which `fn` was created (e.g. `useCallback(() => count, [])` always returns the mount-time `count`, even after `setCount` updates `count`).

---

## 2. Gaps Found in Current Native Next Implementation
1. **`compiler.go` emitted `const cb = <fn>;` unconditionally** — ignoring `deps` completely:
   - `cb` never changed identity when `[deps]` changed → `useEffect([cb])`, `useMemo([cb])`, `useInsertionEffect([cb])`, `useImperativeHandle(..., [cb])`, and `ref={cb}` never re-ran.
   - Captured state/props/memos read live mutable `let` variables instead of render-snapshotted values (violating stale-closure parity).
2. **`jsx.go` `emitComponentCall` excluded all `on*` props from reactive getters** (`!strings.HasPrefix(a.name, "on")`):
   - `<Child onSave={cb} />` passed `cb` by value at mount, so updating `cb` in Phase 1.5 left `Child` calling a stale `props.onSave`.
3. **`jsx.go` `emitDynamicAttr` bound DOM `on*` listeners once at mount**:
   - `<button onClick={cb} />` captured the initial `cb` value; reassigning `let cb` in Phase 1.5 left the DOM handler invoking the old closure.

---

## 3. Zero-Overhead Bitmask AOT Design

### 3.1 Compile-Time Classification
1. **Static `useCallback(fn, [])` (or deps containing only 0-bit constants like `useRef`, `useId`, `setState`, `useEffectEvent`):**
   - **0 bits** in `_d`/`_c`/`_m`, **0 Phase 1.5 work**.
   - If `fn` does **not** capture any mutable state/prop/memo: emit `const cb = <rewritten>;` (0 overhead).
   - If `fn` **does** capture mutable state/prop/memo (e.g. `useCallback(() => count, [])`): emit a 1-time mount IIFE parameter snapshot `const cb = ((count: any) => (<rawFn>))(count);` (0 bits, exact React 19 snapshot).
2. **Reactive `useCallback(fn, [deps])` / dynamic deps / omitted deps:**
   - Lower onto **Phase 1.5 cached `bitMemo`** (allocating `ownState` and/or `ownProp` bit in `lctx.bit.slotByName[name]` and `lctx.propMemoMasks[name]`).
   - Wrap `fn` in an IIFE parameter snapshot over any captured mutable state/prop/memo vars so every Phase 1.5 recomputation produces a **new function reference** with exact render-snapshotted values, while unrelated updates skip recomputation completely (preserving exact reference identity and old closure snapshot).
   - Record `lctx.callbacks[name] = true` (reactive callback bindings).

### 3.2 Backwards Regressions Across Pre-Implemented Hooks
1. **`emitComponentCall` (`jsx.go`):** Allow `get onX() { return ...; }` whenever an `on*` prop expression references a reactive `bitMemo` / `useCallback` / state / prop (while keeping plain inline handlers like `onClick={() => setCount(c => c + 1)}` as zero-overhead value properties). Enables `<Child onSave={cb} />` to push `cb`'s exact bit via `_el.$u(_pm)`.
2. **DOM `on*` Event Binding (`jsx.go`):** When `<button onClick={cb} />` binds a reactive `useCallback` variable, delegated events update `el.$$click = cb;` via `emitBitWatch` (zero wrapper call on click), and non-delegated `addEventListener` binds `(e: any) => cb(e)`.
3. **`useEffect` / `useInsertionEffect` / `useMemo` / `useImperativeHandle` / `useRef`:**
   - Static `useCallback(fn, [])` → 0 bits → zero-cost mount-only `useEffect([cb])` and plain-`const` `useMemo([cb])`.
   - Reactive `useCallback(fn, [deps])` → owns its own bit in `_c` / `_m` → wakes downstream `useEffect([cb])`, `useMemo([cb])`, `useImperativeHandle(..., [cb])`, and `ref={cb}` **only** when `cb`'s deps actually change!
   - `SnapshotEffectCleanup` automatically snapshots reactive `cb` inside returned effect cleanups (`return () => cb()`).
