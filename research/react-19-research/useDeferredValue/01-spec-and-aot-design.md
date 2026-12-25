# React 19 `useDeferredValue` — Spec & Bitmask AOT Design

## 1. Current State (Verified)

| File | Current `useDeferredValue` status |
| --- | --- |
| `scripts/tsshim.go.tmpl` | **Missing** from `isSupportedHook` (L1154) and `IsPureAOTComponent` `builtInAOTHooks` (L2333–2350). Any component calling `useDeferredValue` is currently rejected from Pure AOT. |
| `internal/transform/compiler/compiler.go` | **No** `case "useDeferredValue":` in Pass 0 (`totalStateSlots`, ~L400), Pass 1 (slot allocation, ~L628), or Pass 2 (hook lowering, ~L1127). |
| `internal/transform/compiler/bitmask.go` | `bitState` already supports `slots`, `slotByName`, `memos` (Phase 1.5), `disposes` (`__nnDispose`), and `hasPropMemos()`. Zero structural changes required (optional `hasDeferred` not needed; existing `disposes` + `memos` cover it). |
| `internal/construct/runtime/runtime.js` | Has `$q(fn)` (L280), `$qp(fn)` (L284), `$fl()` (L314). **No `$defer` helper yet.** |
| `internal/construct/construct.go` | Ambient decls include `$q`, `$qp`, `$cx`, `$ses`, `$fl` (L650–661) and `export const useDeferredValue: any;` (L771). **No `$defer` decl yet.** |
| `internal/construct/runtime/react_compat.js` | `useDeferredValue(value)` (L1401–1403) is a bare pass-through `return value;` — ignores `initialValue` and never defers updates. |
| `internal/construct/runtime/rsc_server.js` | `useDeferredValue(v)` (L153) returns `v` — ignores React 19's 2nd `initialValue` argument on the initial server render. |

---

## 2. Official React 19 Spec & Bitmask AOT Semantics

Signature:
```ts
const deferred = useDeferredValue(value, initialValue?);
```

### 2.1 Initialization Rules
1. **1-arg form (`useDeferredValue(value)`):**
   - Initializes `deferred = value` synchronously on mount.
   - No deferred update is scheduled on mount.
2. **2-arg form (`useDeferredValue(value, initialValue)` — new in React 19):**
   - Initializes `deferred = initialValue` synchronously on mount.
   - If `!Object.is(initialValue, value)`, schedules a lower-priority deferred update (`$defer`) to commit `deferred = value` after the initial paint.
   - In SSR (`rsc_server.js`), the initial render returns `initialValue` when a second argument is provided (even if `initialValue === undefined`).

### 2.2 Urgent vs. Deferred Commit Separation
When `value` changes (from state, memo, or prop):
1. **Urgent Phase 2 commits immediately:** The component's urgent DOM nodes, state slots, and memos reading `value` flush synchronously in the microtask `_fl()` / `$u(_m)`. `deferred`'s own bit is **not** OR'd into `_c` or `_m` during the urgent flush.
2. **Deferred tick scheduled via `$defer(fn, prevTimer)`:**
   - Implemented with `setTimeout(fn, 0)` and **timer cancellation/coalescing**: each new urgent change cancels any pending timer from the previous tick and schedules a fresh macrotask with the latest `value`.
   - The latest value is stored in a mutable local `_dv$N_v`, so rapid bursts (e.g., typing `a` → `ab` → `abc`) coalesce into a single deferred commit for `abc`.
3. **Bitmask commit & `Object.is` bailout (including A → B → A revert):**
   - When the deferred timer fires:
     ```ts
     _dv$0_t = 0;
     if (_d < 0) return;
     if ((_d & <bit>) || !Object.is(<target>, _dv$0_v)) {
       <nextVar> = _dv$0_v;
       if (!_d) $q(_fl);
       _d |= <bit>;
     }
     ```
   - If `value` changed `A → B` and reverted `B → A` before the deferred tick fired, `_dv$0_v` is `A` again, so `!Object.is(A, A)` is `false` — **zero DOM work and zero downstream effect runs**.
   - Checking `(_d & <bit>)` ensures that if a pending slot write exists, `<nextVar>` is overwritten back to `_dv$0_v` so Phase 1's `Object.is` check also bails out cleanly.

### 2.3 Post-Unmount Safety
- Register cleanup on `lctx.bit.disposes` (runs in `__nnDispose` after `_d = -1`):
  ```ts
  if (_dv$0_t) { clearTimeout(_dv$0_t); _dv$0_t = 0; }
  ```
- Also guard the callback entry with `if (_d < 0) return;` so an already-queued callback never touches a disposed component.

### 2.4 Zero-Bit Constant Fast Path
When `value` has **0** reactive state/prop/memo deps (`depState == 0 && depProp == 0`) **and** there is no differing `initialValue` (1-arg form, or 2-arg form statically identical):
```ts
const deferred = <valueExpr>;
```
Zero bitmask slot allocated, zero timer, zero `__nnDispose` entry.

---

## 3. Exact Minimal Edits Required

### 3.1 `internal/construct/runtime/runtime.js`
Add `$defer` right after `$fl()` (~L349):
```js
export function $defer(fn, prev) {
  if (prev) clearTimeout(prev);
  return setTimeout(fn, 0);
}
```

### 3.2 `internal/construct/construct.go`
Add ambient declaration next to `$ses` (L653):
```ts
export function $defer(fn: () => void, prev?: any): any;
```
(`export const useDeferredValue: any;` already exists at L771.)

### 3.3 `scripts/tsshim.go.tmpl`
1. `isSupportedHook` (L1154): add `"useDeferredValue"` to the `case` list.
2. `IsPureAOTComponent` `builtInAOTHooks` (~L2346): add `"useDeferredValue": true,`.
3. `FindTopLevelHooks` (L1201, L1255, L1310): no change needed — `useDeferredValue` binds a single `KindIdentifier` (`const d = useDeferredValue(...)`), which is already allowed by default.

### 3.4 `internal/transform/compiler/bitmask.go`
No structural changes required. Existing `bitState.slots`, `bitState.memos`, and `bitState.disposes` already handle:
- Allocating `deferred`'s own bit in `_d` / `_c`.
- Triggering the deferred schedule from Phase 1.5 (`depState` / `depProp`, `ownState: 0`, `ownProp: 0`) so urgent DOM updates do not see `deferred`'s bit dirty.
- Running `clearTimeout(_dv$N_t)` on `__nnDispose`.

> **Minor check in `emitMemoPhase` (L414–430):** When `own == 0`, `emitMemoPhase` emits `if (cond) { m.name = m.initExpr; }`. If we set `m.name = _dv$N_v` and `m.initExpr = "_dv$N_sched()"` (where `_dv$N_sched` updates `_dv$N_v`, schedules `$defer`, and returns `_dv$N_v`), it works **with zero edits to `bitmask.go`**.

### 3.5 `internal/transform/compiler/compiler.go`
1. **Pass 0 (`totalStateSlots`, ~L400):** Add `case "useDeferredValue":` — count a state slot only when it cannot take the zero-bit constant fast path (i.e., `len(h.Args) >= 2` or reactive `h.Args[0]`):
   ```go
   case "useDeferredValue":
       if len(h.Args) >= 1 && len(h.Bindings) >= 1 && h.Bindings[0] != "" {
           if len(h.Args) >= 2 {
               totalStateSlots++
           } else {
               // Conservative: allocate slot if enabled; Pass 2 may still fold static 1-arg values.
               totalStateSlots++
           }
       }
   ```
   *(Refinement: if `totalStateSlots` would otherwise stay 0 for a static 1-arg `useDeferredValue("lit")`, skipping it avoids enabling bitmask mode unnecessarily.)*
2. **Pass 1 (slot allocation, ~L628):** Add `case "useDeferredValue":`:
   - If `lctx.isBitMode()` and `len(h.Bindings) >= 1 && h.Bindings[0] != ""`:
     - Allocate slot `sl := lctx.bit.addSlot(name)`, set `lctx.signals[name] = fmt.Sprintf("@%d", sl.idx)`, `skipDecls[name] = true`.
     - Note: if Pass 2 takes the zero-bit constant fast path (`depState == 0 && depProp == 0 && len(h.Args) < 2`), simply skip adding a `bitMemo`/timer and emit `const <name>: any = <valExpr>;` (or better, determine static-ness before `addSlot` so not even 1 bit of the 30-bit budget is consumed).
3. **Pass 2 (hook lowering, ~L1134, next to `useId` / `useDebugValue`):** Add `case "useDeferredValue":`:
   - `rawVal := strings.TrimSpace(h.Args[0])`
   - `hasInit := len(h.Args) >= 2`
   - `valExpr := lctx.rewriteExpr(rawVal)`
   - `initExpr := valExpr` if `!hasInit`, else `lctx.rewriteExpr(strings.TrimSpace(h.Args[1]))`
   - `depState := lctx.depsBitmask(lctx.collectDeps(rawVal))`
   - `depProp := lctx.propMaskForExpr(rawVal)`
   - **Zero-bit constant fast path:** if `depState == 0 && depProp == 0 && !hasInit`:
     ```ts
     const <target>: any = <valExpr>;
     ```
   - **Bitmask deferred path:**
     - `lctx.use("$defer")`, `lctx.use("$q")`
     - Register dispose: `if (<tVar>) { clearTimeout(<tVar>); <tVar> = 0; }`
     - Emit setup:
       ```ts
       let <target>: any = <initExpr>, <nextVar>: any = <target>, <vVar>: any = <valExpr>, <tVar>: any = 0;
       const <schedVar> = (): any => {
         const _lv = <valExpr>;
         <vVar> = _lv;
         <tVar> = $defer((): void => {
           <tVar> = 0;
           if (_d < 0) return;
           if ((_d & <bit>) || !Object.is(<target>, <vVar>)) {
             <nextVar> = <vVar>;
             if (!_d) $q(_fl);
             _d |= <bit>;
           }
         }, <tVar>);
         return _lv;
       };
       ```
     - If `hasInit`, append mount deferral trigger:
       ```ts
       if (!Object.is(<target>, <vVar>)) <schedVar>();
       ```
     - If `depState != 0 || depProp != 0`, append to `lctx.bit.memos`:
       ```go
       bitMemo{
           name:     vVar,
           initExpr: schedVar + "()",
           depState: depState,
           depProp:  depProp,
           ownState: 0,
           ownProp:  0,
       }
       ```
   - **Non-bitmask fallback:** emit `const <target>: any = <valExpr>;` (matches current compat behavior when a component exceeds 30 slots).

### 3.6 `internal/construct/runtime/react_compat.js` (L1401–1403)
Replace the bare pass-through with React 19 1-arg & 2-arg semantics using `useState` + `useEffect` + `Object.is` bailout and timer cleanup:
```js
export function useDeferredValue(value, initialValue) {
  const hasInit = arguments.length > 1;
  const [deferred, setDeferred] = useState(hasInit ? initialValue : value);
  useEffect(() => {
    if (Object.is(deferred, value)) return;
    const id = setTimeout(() => setDeferred(value), 0);
    return () => clearTimeout(id);
  }, [value]);
  return deferred;
}
```
*(Wait: note that `useEffect` cleanup automatically cancels pending timers on unmount and coalesces rapid updates.)*

### 3.7 `internal/construct/runtime/rsc_server.js` (L153)
Support React 19's `initialValue` on the initial server render:
```js
export function useDeferredValue(v, initialValue) {
  return arguments.length > 1 ? initialValue : v;
}
```

---

## 4. Concrete Parity Test Cases for `tests/hook-lab`

Add to a new `tests/hook-lab/src/suites/useDeferredValueSuite.tsx` (and register in `HookLabApp.tsx`):

1. **1-arg urgent vs. deferred separation:**
   - State `query` updated from `""` → `"react"`.
   - Assert synchronously (after microtask flush, before macrotask tick) that urgent DOM node shows `"react"` while deferred DOM node still shows `""`.
   - After `setTimeout(..., 0)` + flush, assert deferred DOM node updates to `"react"` and `isStale = query !== deferred` flips `true → false`.

2. **2-arg `initialValue` mount deferral (React 19):**
   - `const deferred = useDeferredValue("live-data", "skeleton");`
   - Assert initial mount DOM immediately renders `"skeleton"`.
   - After macrotask tick, assert DOM transitions to `"live-data"` with zero user interaction.

3. **Burst coalescing & A → B → A `Object.is` revert bailout:**
   - Track a `deferredRenderCount` via `useEffect(() => { count++; }, [deferred])`.
   - **Coalescing:** Fire `"a"`, `"ab"`, `"abc"` synchronously within one tick; after macrotask tick assert effect ran **once** with `"abc"` (not 3 times).
   - **Revert bailout:** From committed `"abc"`, update `"abc" → "temp" → "abc"` within the same tick; after macrotask tick assert deferred DOM stays `"abc"` and `deferredRenderCount` did **not** increment.

4. **Prop-driven deferral & post-unmount timer cancellation:**
   - Parent passes state `text` as a prop to `<Child value={text} />` using `useDeferredValue(value)`.
   - Trigger `text` change, then immediately unmount `<Child />` before the deferred tick fires.
   - Advance past `setTimeout(0)` and assert zero console errors, zero state updates, and zero effect calls after unmount.
