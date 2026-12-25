# React 19 `useLayoutEffect` — Official Spec, Phase 2.5 AOT Design & Backwards Regressions

## 1. Official React 19 Specification
`useLayoutEffect(setup, deps?)` is a synchronous, pre-paint version of `useEffect`:
1. **Commit Pipeline Ordering:**
   - **Mount:** `useInsertionEffect` (Phase 1.8) → DOM creation & `$ref` attachment (Phase 2) → **`useLayoutEffect` & `useImperativeHandle` (Phase 2.5, synchronous before paint)** → passive `useEffect` (Phase 3, `$qp`).
   - **Update:** Phase 1 (state commit) → Phase 1.5 (`useMemo`/`useCallback`/ctx selectors) → Phase 1.8 (`useInsertionEffect` cleanups → setups) → Phase 2 (DOM updates + `$ref`) → **Phase 2.5 (`useLayoutEffect` cleanups → setups, synchronous before paint)** → Phase 3 (`$qp` passive `useEffect` cleanups → setups).
2. **Synchronous Pre-Paint `setState` Inside `useLayoutEffect`:**
   - Calling `setState` inside `useLayoutEffect` (on mount or update) flushes synchronously **before** browser paint and **before** any passive `useEffect` runs — eliminating visual flicker during DOM measurement / tooltip positioning.
3. **Exact Unmount Ordering:**
   - During subtree unmount:
     1. **`useLayoutEffect` cleanups** run FIRST — DOM nodes and `ref.current` are **still non-null**!
     2. **Ref detachment** runs SECOND — `ref.current = null`, React 19 callback ref cleanups, `useImperativeHandle` detach.
     3. **Passive `useEffect` cleanups** run THIRD — `ref.current` is now `null`.
4. **Dependencies & Cleanup Semantics:**
   - Supports `[]` (mount-only), `[deps]` (bitmask-gated), omitted deps (every flush), dynamic/spread deps (`$depsChanged`), `SnapshotEffectCleanup` (cleanups see OLD render's values), and zero-cleanup specialization when `!HasReturn`.

---

## 2. Phase 2.5 Bitmask AOT Design & Backwards Regressions

### 2.1 Compiler (`tsshim.go.tmpl`, `bitmask.go`, `compiler.go`)
- Add `"useLayoutEffect"` to `isSupportedHook`, `FindTopLevelHooks`, and `builtInAOTHooks` — pulling every DOM-measuring / Radix / shadcn layout component out of Compat into **Pure AOT**!
- Add `layoutEffects []bitEffect`, `mountLayoutEffects []bitMountEffect`, and `layoutDisposes []string` to `bitState`.
- In `emitFlushFn()`: emit `emitEffectPhase(&b, bs.layoutEffects, "_c", false)` right after `domUpdates` / `_ds` and before `$qp` passive effects.
- In `$u(_m)`: emit `emitEffectPhase(&layBuf, lctx.bit.layoutEffects, "_m", true)` right after `propUpdates` and before `_fle` passive effects.
- On initial mount: run `mountLayoutEffects` synchronously after DOM construction & `$ref` attachment, followed by `$flSync()` so any mount-time `setState` inside `useLayoutEffect` flushes synchronously pre-paint without draining `$qp` passive effects!
- When `len(lctx.bit.layoutDisposes) > 0`, attach `rootVar.__nnLayoutDispose = (): void => { ... };` (0 bytes when a component has no layout cleanup).

### 2.2 Runtime (`runtime.js`, `construct.go`)
- Add `$flSync()`: synchronously drains `_flQ` (with 50-pass loop guard) **without** draining `_peQ`, ensuring mount-time layout `setState` commits before paint and before passive `useEffect`.
- Update `$unmount(node)` to run three clean, non-mutating passes before single-root `node.remove()`:
  1. `_runLayoutDisposesTree(node)` (`__nnLayoutDispose` — `ref.current` still attached!)
  2. `_detachRefsTree(node)` (`$ref(node, null)`)
  3. `_disposeTree(node)` (`__nnDispose`: `refDisposes` + passive/insertion `disposes`)

### 2.3 Backwards Regressions
1. **`useImperativeHandle` → Phase 2.5:** Mount calls move from `mountInsertionEffects` to `mountLayoutEffects`, guaranteeing `useInsertionEffect` → DOM + `$ref` → `useLayoutEffect` + `useImperativeHandle` → `useEffect`.
2. **`useState` → Synchronous Layout Re-Flush:** `setState` inside `useLayoutEffect` (mount or update) commits synchronously pre-paint via `$flSync()` / `_flQ`-before-`_peQ`.
3. **`useRef` + `useEffect` → Exact Unmount Order:** `useLayoutEffect` cleanup sees live `domRef.current`, then `$ref` detaches it, then `useEffect` cleanup sees `domRef.current === null`.
4. **Headless `return null;` components & `Comp.$m`:** Full support for `useLayoutEffect`-only headless components and prop-bitmask push.
