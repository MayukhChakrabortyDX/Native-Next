# `useInsertionEffect` — React 19 Spec & Compile-Time AOT Design

> Part of the hook-by-hook React 19 AOT compilation & optimization feedback loop (`research/react-19-research/`).
> Builds directly on the 32-bit dirty bitmask (`_d` / `_c` / `_fl`), Phase 1.5 cached memos (`bitMemo`), `SnapshotEffectCleanup`, and static prop-bitmask push (`_el.$u`) introduced in `useState/` and `useEffect/`.

---

## 1. Official React 19 `useInsertionEffect(setup, dependencies?)` Contract

| # | Contract | Exact React 19 Behavior |
|---|---|---|
| **1** | **Pre-Mutation Synchronous Timing** | Runs **synchronously before** DOM mutations, `useLayoutEffect`, and passive `useEffect`. Intended for CSS-in-JS libraries to inject `<style>` rules before layout reads. Never runs on SSR. |
| **2** | **Dependency Modes** | • **Empty (`[]`)**: runs once synchronously on mount; cleanup runs once on unmount.<br>• **List (`[a, b, ...]`)**: runs on mount + synchronously whenever `!Object.is(prev[i], next[i])` for any entry `i` (bitmask-gated in AOT).<br>• **Omitted (`undefined`)**: runs on mount + every state/prop flush (`stateMask = -1`, `propMask = -1`).<br>• **Dynamic / Spread (`deps`, `[a, ...rest]`)**: falls back to `$depsChanged(prev, next)` runtime check. |
| **3** | **Batch Cleanup-Before-Setup** | When multiple `useInsertionEffect` hooks fire on the same flush, **all** dirty insertion cleanups run first, then **all** dirty insertion setups run second (matching React 19 and reusing `emitEffectPhase`). |
| **4** | **Cleanup Closure Snapshot** | A cleanup returned by `setup` closes over the **old** render's state/prop values — **not** the newly committed values — rewritten at compile time via `tsshim.SnapshotEffectCleanup` into `const _s_<name> = (<expr>);`. Runs before next setup and on unmount. |
| **5** | **Zero-Cleanup Specialization** | When `!h.HasReturn` (no direct `return` with an expression in the setup block), emit **zero** `_ef$N_c` variable, **zero** `typeof === 'function'` guard, **zero** `try/catch`, and **zero** `__nnDispose` entry. |
| **6** | **Unmount Cleanup** | Any returned cleanup function is appended to `lctx.bit.disposes` and runs inside `_el.__nnDispose()` on unmount. |
| **7** | **SSR Behavior** | No-op on the server (`rsc_server.js` already exports `export function useInsertionEffect() {}`). |

---

## 2. Current Codebase Audit

| File | Current Status | Needed? |
|---|---|---|
| `scripts/tsshim.go.tmpl` | `isSupportedHook` (L1154), `FindTopLevelHooks` (L1201, L1281), and `IsPureAOTComponent` (L2300) only handle `useEffect`. `useInsertionEffect` falls out of pure AOT mode. | **Yes** |
| `internal/transform/compiler/compiler.go` | Pass 1 (L404, L471) and `lowerHookCall` (L1316) only handle `useEffect`. | **Yes** |
| `internal/transform/compiler/bitmask.go` | `bitState` has `effects` / `mountEffects` (Phase 3 passive via `$qp`). No synchronous pre-DOM insertion phase. | **Yes** |
| `internal/construct/runtime/react_compat.js` | Line 1366 aliases `export const useInsertionEffect = useLayoutEffect;` (no separate pre-mutation queue). | **Yes** |
| `internal/construct/runtime/rsc_server.js` | Line 144 already defines `export function useInsertionEffect() {}` and re-exports it on line 319. | **No** |
| `internal/construct/runtime/runtime.js` | Already provides `$q`, `$qp`, `$fl`, `$depsChanged`, `$unmount`. | **No** |

---

## 3. Exact Phase Ordering

### A. State Flush (`_fl()`)

```
Phase 1    : Atomic Object.is commit of dirty state slots (_dm -> _c)
Phase 1.5  : Topological cached useMemo & expr deps (emitMemoPhase, _c)
Phase 1.8  : useInsertionEffect (synchronous — emitEffectPhase: all dirty cleanups, then all dirty setups)
Phase 2    : Static bitmask DOM updates (`if (_c & mask) _u(_c);`) + dynamic sub-branch list (_ds)
Phase 3    : $qp(...) passive useEffect (Phase 3a cleanups, Phase 3b setups)
```

### B. Prop Flush (`_el.$u(_m)`)

```
Phase 1.5  : Prop-dependent cached memos (emitMemoPhase, _m, isProp=true)
Phase 1.8  : Prop-dependent useInsertionEffect (synchronous — emitEffectPhase, _m, isProp=true)
Phase 2    : Prop-dependent DOM updates (`if (_m & mask) _u();`)
Phase 3    : Prop-dependent passive useEffect (`_ep |= _m; $qp(_fle);`)
```

> Because `useInsertionEffect` runs synchronously inside `$u(_m)` before Phase 2 DOM updates, no `_ep` accumulator or `$qp` scheduling is needed for insertion effects.

### C. Initial Mount

1. Hoist `mountInsertionEffects` declarations above `_fl` / `$u`.
2. Execute `mountInsertionEffects` calls **synchronously** (`if (_d >= 0) { ... }`) right before returning `rootVar` — **before** passive `$qp(...)` effects run (and before parent attaches the node/refs).
3. Passive `mountEffects` continue to be scheduled via `$qp(() => { if (_d >= 0) { ... } });`.

---

## 4. Exact Minimal Edits

### 4.1 `scripts/tsshim.go.tmpl`

1. **`isSupportedHook` (L1154)**: add `"useInsertionEffect"` to the `case` list.
2. **`FindTopLevelHooks` — `KindVariableStatement` (L1201)**:
   ```go
   if !isSupportedHook(hook) || hook == "useEffect" || hook == "useInsertionEffect" {
       continue
   }
   ```
3. **`FindTopLevelHooks` — `KindExpressionStatement` (L1281–1291)**:
   ```go
   hookName := extractHookName(ce.Expression)
   if hookName != "useEffect" && hookName != "useInsertionEffect" {
       continue
   }
   s, e := NodeSpan(sf, stmt)
   s -= off
   e -= off
   if s < 0 || e > len(body) || s >= e {
       continue
   }
   hc := buildHookCall(sf, s, e, hookName, nil, ce)
   out = append(out, hc)
   ```
4. **`IsPureAOTComponent` — `builtInAOTHooks` (L2300)**: add `"useInsertionEffect": true,`.

### 4.2 `internal/transform/compiler/bitmask.go`

1. Add fields to `bitState`:
   ```go
   insertionEffects      []bitEffect      // Phase 1.8: synchronous pre-DOM insertion effects
   mountInsertionEffects []bitMountEffect // initial mount synchronous insertion effect declarations & calls
   ```
2. Add helper on `*bitState`:
   ```go
   func (bs *bitState) hasPropInsertionEffects() bool {
       for _, ef := range bs.insertionEffects {
           if ef.propMask != 0 {
               return true
           }
       }
       return false
   }
   ```
3. In `emitFlushFn()` (between `emitMemoPhase(&b, bs.memos, "_c", false)` and `for _, u := range bs.domUpdates`):
   ```go
   emitEffectPhase(&b, bs.insertionEffects, "_c", false)
   ```

### 4.3 `internal/transform/compiler/compiler.go`

1. **Pass 1 (L404 & L471)**: change `case "useEffect":` to `case "useEffect", "useInsertionEffect":` so stateless components using only `useInsertionEffect` also enable bitmask mode (0 frames, 0 `$e`/`$d`).
2. **`lowerHookCall` (L1316)**: change `case "useEffect":` to `case "useEffect", "useInsertionEffect":` with `isInsertion := h.Hook == "useInsertionEffect"`:
   - Reuse the exact same `SnapshotEffectCleanup`, `!hasReturn` zero-cleanup specialization, dep mask resolution (`stateMask`, `propMask`, `dynDepsVar`/`dynDepsExpr`), `ensureExprMemo`, and `NN-W001` diagnostic (formatting `h.Hook` instead of hardcoded `"useEffect"`).
   - Gate `lctx.use("$qp")` on `!isInsertion && (propMask != 0 || stateMask != 0)`.
   - Append to `lctx.bit.insertionEffects` / `lctx.bit.mountInsertionEffects` when `isInsertion`, otherwise `lctx.bit.effects` / `lctx.bit.mountEffects`.
   - Keep `lctx.bit.disposes` append for both when `hasReturn` (runs on unmount).
   - In non-bitmask fallback, push to `lctx.insertionEffects` or emit synchronously before `queueMicrotask` passive effects.
3. **`lowerReturnJSX` (L1525–1585)**:
   - Hoist `lctx.bit.mountInsertionEffects` declarations above `_fl` / `_fle`.
   - Include `hasPropInsEff := lctx.isBitMode() && lctx.bit.hasPropInsertionEffects()` in the `$u` guard condition.
   - Inside `$u(_m)`, right after `emitMemoPhase(&pmBuf, lctx.bit.memos, "_m", true)` and **before** `for _, pu := range lctx.propUpdates`:
     ```go
     if hasPropInsEff {
         var insBuf strings.Builder
         emitEffectPhase(&insBuf, lctx.bit.insertionEffects, "_m", true)
         propCases = append(propCases, strings.TrimSpace(insBuf.String()))
     }
     ```
   - Right before `return rootVar` (and before `$qp` passive mount effect registration):
     ```go
     if len(lctx.bit.mountInsertionEffects) > 0 {
         var insCalls []string
         for _, me := range lctx.bit.mountInsertionEffects {
             insCalls = append(insCalls, me.call)
         }
         setupParts = append(setupParts, fmt.Sprintf("if (_d >= 0) { %s }", strings.Join(insCalls, " ")))
     }
     ```

### 4.4 `internal/construct/runtime/react_compat.js`

For non-AOT compat components (replacing line 1366 `export const useInsertionEffect = useLayoutEffect;`):

1. Add `const _insertionEffectQueue = [];` next to `_layoutEffectQueue` (L150) and `pendingInsertionEffects: []` on `inst` (L702).
2. Generalize `_registerEffect(fn, deps, kind)` where `kind` is `"insertion" | "layout" | "passive"`, routing to `inst.pendingInsertionEffects`, `inst.pendingLayoutEffects`, or `inst.pendingEffects`.
3. Export:
   ```js
   export function useInsertionEffect(fn, deps) {
     _registerEffect(fn, deps, "insertion");
   }
   ```
4. On rerender (L480), drain `inst.pendingInsertionEffects` synchronously **before** `_reconcileNodes(...)` (DOM mutations).
5. In `_flushEffects` (L170) and `_queueEffects` (L179), drain `pendingInsertionEffects` before `pendingLayoutEffects` and `pendingEffects`.
6. On initial mount (L777), run `inst.pendingInsertionEffects` synchronously right before `_queueEffects(inst)`.

---

## 5. Parity Test Cases (`tests/hook-lab`)

1. **Pre-DOM Ordering (`insertion` → `DOM update` → `effect`)**:
   - Component logs `insert:<count>` in `useInsertionEffect([count])`, checks `document.getElementById("val").textContent` inside the insertion effect (must still equal **old** value on update!), and logs `passive:<count>` in `useEffect([count])` (must see **new** DOM text).
   - Assert exact order: `["insert:0(dom=none)", "passive:0(dom=0)"]` on mount, then `["insert:1(dom=0)", "passive:1(dom=1)"]` after click.
2. **CSS-in-JS `<style>` Injection & Cleanup Snapshot**:
   - `useInsertionEffect(() => { const el = document.createElement("style"); el.textContent = `.t-${theme}{color:${color}}`; document.head.appendChild(el); return () => { log.push("cleanup:" + theme); el.remove(); }; }, [theme, color]);`
   - Verify old `<style>` is removed and `cleanup:<oldTheme>` logs **old** `theme` before new `<style>` is inserted; verify `<style>` is removed on unmount.
3. **Omitted Deps & Prop-Driven Flush**:
   - Child component receives `{ label }` and has both `useInsertionEffect(() => { log.push("ins:" + label); })` (omitted deps) and `useInsertionEffect(() => { log.push("dep:" + label); }, [label])`.
   - Parent toggles unrelated state vs. updates `label`; verify `$u(_m)` fires insertion effect synchronously before child DOM text changes.
4. **Zero-Cleanup Specialization & Dynamic/Spread Deps**:
   - Stateless component with `useInsertionEffect(() => { log.push("mount"); }, [])` (verify zero `$f`/`$e`/`$qp` imports and synchronous mount log).
   - Component with `useInsertionEffect(() => { log.push("dyn:" + a + ":" + b); }, deps)` where `deps` is a variable/spread array; verify `$depsChanged` gating and batch cleanup-before-setup when two insertion effects trigger together.
