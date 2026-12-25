# React 19 `useOptimistic` — Spec & Bitmask AOT Design

## 1. Current State (Verified)

| File | Current `useOptimistic` / transition status |
| --- | --- |
| `scripts/tsshim.go.tmpl` | Already includes `"useOptimistic"` in `isSupportedHook` (L1154) and `builtInAOTHooks` (L2347). **No edit needed.** |
| `internal/transform/compiler/compiler.go` | Pass 0 (L389) counts `useOptimistic` in `totalStateSlots`. Pass 1 (L425) allocates a `bitSlot` (or frame slot when `> 30` slots). Pass 2 `case "useOptimistic":` (L1273–1309) **already has a bitmode branch** (L1278–1299) plus a legacy `$f`/`$g`/`$s` fallback (L1300–1309), but **neither branch ever auto-reverts** on passthrough change or transition settlement, and the no-reducer bitmode branch (L1294–1299) wrongly treats a function argument as a `useState` updater. |
| `internal/transform/compiler/bitmask.go` | `bitState` already supports Phase 1.5 `bitMemo` (`depState`, `depProp`, `ownState`, `ownProp` with `Object.is` short-circuiting) in both `_fl` (state flush) and `$u` (prop push). **No structural change needed** (optional helper note below for prop-only `ownProp` propagation). |
| `internal/construct/runtime/runtime.js` | Has `$q`, `$qp`, `$flSync`, `$fl` (L280–349). **No transition tracker** (`$startTr` / `$onTrEnd`) exists yet. |
| `internal/construct/construct.go` | Has ambient decls for `$q`, `$qp`, `$cx`, `$ses`, `$fl`, `$flSync` (L650–661) and `startTransition` / `useTransition` / `useOptimistic` (L759, L776, L779). **Missing** `$onTrEnd` / `$startTr` ambient decls. |
| `internal/construct/runtime/react_compat.js` | `startTransition(fn)` (L1540) only calls `fn()`. `useTransition()` (L1544) tracks local `isPending` with `res.finally(...)` but exposes no settlement callback. `useOptimistic(passthrough, reducer)` (L1589) is a plain `useState(passthrough)` wrapper — **never reverts** when `passthrough` changes or when a transition settles. |
| `internal/construct/runtime/rsc_server.js` | `useOptimistic(v)` (L156) returns `[v, () => {}]`. **No edit needed.** |

---

## 2. Official React 19 Spec & Bitmask AOT Semantics

Signature:
```ts
const [optimisticState, addOptimistic] = useOptimistic(passthrough, updateFn?);
```

1. **Initial value:**
   - Initializes `optimisticState` to `passthrough` on mount.
2. **Immediate optimistic update (`addOptimistic(val)`):**
   - Computes:
     - With `updateFn`: `next = updateFn(cur, val)`
     - Without `updateFn`: `next = val` (**not** `typeof val === "function" ? val(cur) : val` — React 19 treats `val` strictly as a value when `updateFn` is omitted)
   - Reads `cur` as `(_d & bit ? _n$i : optState)` so multiple sequential `addOptimistic()` calls inside the same tick fold deterministically:
     ```ts
     if (_d < 0) return;
     _n$i = updateFn(_d & bit ? _n$i : optState, _a); // or _a when updateFn omitted
     $onTrEnd(_rv); // registers revert only if inside an active transition
     if (!_d) $q(_fl);
     _d |= bit;
     ```
3. **Auto-revert semantics (two triggers):**
   - **Trigger A — `passthrough` changes (state, memo, or prop bit commits):**
     - Compute `baseStateMask = lctx.depsBitmask(lctx.collectDeps(rawBase))` and `basePropMask = lctx.propMaskForExpr(rawBase)`.
     - Emit a Phase 1.5 `bitMemo` entry for `sig`:
       ```go
       lctx.bit.memos = append(lctx.bit.memos, bitMemo{
           name:     sig,
           initExpr: "(" + base + ")",
           depState: baseStateMask,
           depProp:  basePropMask,
           ownState: sl.bit,
           ownProp:  ownPropBit, // allocated via lctx.allocPropBit() when basePropMask != 0
       })
       ```
     - In `_fl()` (Phase 1.5, after Phase 1 commits any dirty slots): if `_c & baseStateMask`, recompute `base`; if `!Object.is(optState, nextBase)`, overwrite `optState = nextBase` and OR `sl.bit` into `_c`.
     - In `$u(_m)` (prop push): if `_m & basePropMask`, recompute `base`; if `!Object.is(optState, nextBase)`, overwrite `optState = nextBase` and OR `ownPropBit` into `_m` so downstream DOM updates/effects/child props reading `optState` re-run.
     - Note: if `addOptimistic` AND `setPassthrough` both run in the same tick, Phase 1 commits the optimistic value first and Phase 1.5 immediately snaps `optState` to the new `passthrough` value in the same flush — zero extra frame or flicker.
   - **Trigger B — Enclosing `startTransition(async () => ...)` settles:**
     - Define a lightweight revert callback `_rv`:
       ```ts
       const _rv = (): void => {
         if (_d < 0) return;
         _n$i = base;
         if (!_d) $q(_fl);
         _d |= bit;
       };
       ```
     - Inside `addOptimistic`, call `$onTrEnd(_rv)`.
     - When the enclosing async transition settles (resolves, rejects, or returns without changing `passthrough`), `$onTrEnd` invokes `_rv`, which queues `_n$i = base` on the bitmask slot.
     - If `passthrough` already updated and matched `base`, Phase 1's `Object.is(optState, _n$i)` check bails out with **zero** DOM writes and **zero** effect fires.
     - If the async action failed or returned without changing `passthrough`, `optState` automatically reverts back to `base`.
4. **0-bit stable `addOptimistic` identity:**
   - `addOptimistic` is allocated once during component setup and closes only over `_d`, `_n$i`, `optState`, `bit`, `$q`, `_fl`, `$onTrEnd`, `_rv`, and `updateFn`. Its reference never changes across flushes or prop pushes.
5. **Post-unmount safety:**
   - Both `addOptimistic` and `_rv` guard with `if (_d < 0) return;`.

---

## 3. Exact Bugs / Gaps in Current Code

1. **`compiler.go` (`case "useOptimistic":`, L1273–1309):**
   - **Docs note:** The current codebase already has a bitmode lowering path (L1278–1299) and uses legacy `$f`/`$g`/`$s` (L1300–1309) only when bitmode is disabled (`totalStateSlots > 30`).
   - **Gap 1 (missing passthrough auto-revert):** Neither bitmode nor legacy fallback tracks `baseStateMask` / `basePropMask` or emits a Phase 1.5 `bitMemo` to snap `optState` back when `passthrough` changes.
   - **Gap 2 (missing transition auto-revert):** `addOptimistic` never registers a `$onTrEnd(_rv)` callback, so failed or no-op async transitions leave `optState` stuck forever.
   - **Gap 3 (no-reducer function-argument bug in bitmode, L1294–1299):** Emits `typeof _x === 'function' ? _x(_d & bit ? _n$i : optState) : _x`, which wrongly invokes function payloads as state updaters.
   - **Gap 4 (same missing revert in legacy fallback, L1300–1309):** `$.v[idx] = base` only runs once at mount and never reverts.
2. **`runtime.js`:** No `$startTr` / `$onTrEnd` transition-settlement hook exists.
3. **`construct.go`:** Missing ambient TS declarations for `$startTr` / `$onTrEnd`.
4. **`react_compat.js`:** `startTransition` is a bare `fn()` call; `useTransition` doesn't fire settlement listeners; `useOptimistic` is a plain `useState` wrapper with no revert on passthrough change or transition end.

---

## 4. Exact Minimal Edits Needed

### 4.1 `scripts/tsshim.go.tmpl`
- **No edit needed.** `"useOptimistic"` is already in `isSupportedHook` (L1154) and `builtInAOTHooks` (L2347).

### 4.2 `internal/construct/runtime/runtime.js`
Add minimal transition depth + settlement callback tracking (near `$q`/`$qp`/`$fl` around L280):
```js
let _trDepth = 0;
let _trCbs = null;
function _flushTrCbs() {
  if (_trDepth === 0 && _trCbs && _trCbs.size > 0) {
    const list = Array.from(_trCbs);
    _trCbs.clear();
    for (let i = 0; i < list.length; i++) list[i]();
  }
}
export function $onTrEnd(cb) {
  if (_trDepth <= 0) return;
  if (!_trCbs) _trCbs = new Set();
  _trCbs.add(cb);
}
export function $startTr(fn) {
  if (typeof fn !== "function") return;
  _trDepth++;
  let isAsync = false;
  try {
    const res = fn();
    if (res && typeof res.then === "function") {
      isAsync = true;
      res.finally(() => { _trDepth--; _flushTrCbs(); });
    }
    return res;
  } finally {
    if (!isAsync) { _trDepth--; _flushTrCbs(); }
  }
}
```
> **Note:** For nested transitions, `_trDepth` guarantees `_flushTrCbs()` only runs once the outermost transition settles.

### 4.3 `internal/construct/construct.go`
Next to `$ses` (L653):
```ts
export function $onTrEnd(cb: () => void): void;
export function $startTr(fn: () => any): any;
```

### 4.4 `internal/transform/compiler/compiler.go`
In `case "useOptimistic":` (L1273–1309):
1. Extract `rawBase := strings.TrimSpace(h.Args[0])` and `base := lctx.rewriteExpr(rawBase)`.
2. In bitmode (`lctx.isBitMode()`):
   - Call `lctx.use("$q")` and `lctx.use("$onTrEnd")`.
   - Compute `baseStateMask := lctx.depsBitmask(lctx.collectDeps(rawBase))` and `basePropMask := lctx.propMaskForExpr(rawBase)`.
   - If `baseStateMask != 0 || basePropMask != 0`:
     - Allocate `ownProp := 0` if `basePropMask != 0` via `lctx.allocPropBit()`.
     - Append `bitMemo{ name: sig, initExpr: "(" + base + ")", depState: baseStateMask, depProp: basePropMask, ownState: sl.bit, ownProp: ownProp }` to `lctx.bit.memos`.
   - Emit `_rv` revert callback:
     ```ts
     const _rv$N = (): void => { if (_d < 0) return; _n$i = (base); if (!_d) $q(_fl); _d |= bit; };
     ```
   - With `updateFn`:
     ```ts
     let opt: any = (base), _n$i: any = opt;
     const _rv$N = (): void => { if (_d < 0) return; _n$i = (base); if (!_d) $q(_fl); _d |= bit; };
     const addOpt = (_a: any): void => { if (_d < 0) return; _n$i = (updFn)(_d & bit ? _n$i : opt, _a); $onTrEnd(_rv$N); if (!_d) $q(_fl); _d |= bit; };
     ```
   - Without `updateFn` (fixes the function-updater bug):
     ```ts
     let opt: any = (base), _n$i: any = opt;
     const _rv$N = (): void => { if (_d < 0) return; _n$i = (base); if (!_d) $q(_fl); _d |= bit; };
     const addOpt = (_a: any): void => { if (_d < 0) return; _n$i = _a; $onTrEnd(_rv$N); if (!_d) $q(_fl); _d |= bit; };
     ```
3. In legacy fallback (L1300–1309):
   - Register `$onTrEnd(() => $s($, idx, base))` inside `setter` and assign `val` directly when `updateFn` is omitted.

### 4.5 `internal/transform/compiler/bitmask.go`
- **No edit required** for Phase 1.5 `bitMemo` passthrough revert — `emitMemoPhase` already handles both `depState`/`ownState` (`_fl`) and `depProp`/`ownProp` (`$u`).
- **One subtlety to double-check during implementation:** In `bitmask.go` L506 (`emitFlushFn()`), `singleSlot && len(bs.memos) == 0 && !bs.hasDynSubs` takes the fast path; because passthrough-dependent `useOptimistic` adds a `bitMemo`, it automatically takes the full Phase 1 + Phase 1.5 path.

### 4.6 `internal/construct/runtime/react_compat.js`
- Import `$startTr` and `$onTrEnd` from `./runtime.js`.
- Update `startTransition(fn)` (L1540) to call `$startTr(fn)`.
- Update `useTransition()` (L1544) to wrap `fn()` via `$startTr(fn)` so pending transitions fire `$onTrEnd` listeners on settlement.
- Update `useOptimistic(passthrough, reducer)` (L1589) to:
  1. Reset optimistic state whenever `!Object.is(h.pass, passthrough)` during render.
  2. Call `reducer(prev, action)` if provided, else set directly to `action` (no `typeof action === "function"` branch).
  3. Call `$onTrEnd(() => setOpt(passthrough))` inside `addOptimistic`.

### 4.7 `internal/construct/runtime/rsc_server.js`
- **No edit needed.** `useOptimistic(v)` (L156) already returns `[v, () => {}]`.

---

## 5. Parity Test Cases for `tests/hook-lab`

1. **Sequential `addOptimistic` calls in one tick (with `updateFn`):**
   - `const [items, addItem] = useOptimistic(serverItems, (cur, next) => [...cur, next])`.
   - Call `addItem("a"); addItem("b");` synchronously before microtask flush.
   - Assert rendered output contains both `"a"` and `"b"` (proves `_d & bit ? _n$i : optState` accumulation).
2. **Passthrough change auto-revert (state/prop commit):**
   - Trigger `addOptimistic("pending")` while `serverVal === "v1"`, verify DOM shows `"pending"`.
   - Update `serverVal` to `"v2"` (via parent prop or local `useState`), verify DOM automatically snaps back to `"v2"` (proves Phase 1.5 `bitMemo` revert).
3. **Transition settlement auto-revert on failed / no-op async action:**
   - Inside `startTransition(async () => { addOptimistic("saving..."); await rejectOrNoop(); })`:
   - While awaiting, verify DOM shows `"saving..."`.
   - After the promise settles (both rejected and resolved-without-changing-`passthrough` sub-cases), verify DOM automatically reverts to the original `passthrough` value (proves `$onTrEnd` revert).
4. **No-`updateFn` function value & 0-bit stable `addOptimistic` identity + post-unmount safety:**
   - Capture `ref1 = addOptimistic` on mount, trigger optimistic updates and passthrough updates, assert `addOptimistic === ref1`.
   - Without `updateFn`, call `addOptimistic(fnVal)` and confirm `optState === fnVal` (not invoked as an updater).
   - Unmount component and call saved `ref1("late")`; confirm no throw and no DOM/flush mutation (`if (_d < 0) return;`).
