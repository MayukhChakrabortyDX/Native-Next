# React 19 `useImperativeHandle` — Official Spec & AOT Design

## 1. Official React 19 Specification

Signature: `useImperativeHandle(ref, createHandle, dependencies?)`

- **Ref input sources:**
  - **React 19 ref-as-prop (preferred):** `function FancyInput({ ref, ...rest }) { useImperativeHandle(ref, () => ({ focus: () => ... }), []); }`
  - **`forwardRef` (legacy compat):** `const FancyInput = forwardRef((props, ref) => { useImperativeHandle(ref, () => ({ ... }), []); });`
- **Target `ref` forms:**
  - **Ref object (`{ current }`):** attaches `ref.current = handle`; detaches with `ref.current = null`.
  - **Callback ref (`(h) => void`):** attaches `ref(handle)`; detaches with `ref(null)`.
  - **React 19 callback ref with cleanup (`(h) => () => cleanup()`):** attaches `clean = ref(handle)`; detaches by invoking `clean()` **without** calling `ref(null)`.
  - **`null` / `undefined`:** no-op on attach; detaches previous ref if one was attached.
- **Dependency modes:**
  - **`deps` omitted (`useImperativeHandle(ref, createHandle)`):** attaches on mount; re-runs `createHandle()` and re-attaches on every state or prop flush.
  - **Empty array (`[]`):** mount-only (re-attaches **only** if `ref` itself changes identity).
  - **Explicit `[deps]`:** re-runs `createHandle()` and re-attaches when any dep changes (`Object.is`) **or** when `ref` itself changes identity.
  - **Dynamic `deps` (variable / `...spread`):** re-runs when `$depsChanged(prev, next)` is true or `ref` changes.
- **Detach & lifecycle guarantees:**
  - On **unmount:** detaches the handle (`ref.current = null`, callback `clean()`, or `ref(null)`) **before** passive `useEffect` cleanups.
  - On **`ref` prop identity change** (`prevRef !== nextRef`): detaches from `prevRef`, then attaches the handle to `nextRef`.
  - Note: in React 19, `useImperativeHandle` runs during the commit/layout phase (before passive `useEffect` runs), so a parent's `useEffect` sees the handle already attached on `parentRef.current`.

---

## 2. Current State in This Repo

| File | Current Behavior |
|---|---|
| `scripts/tsshim.go.tmpl` | `useImperativeHandle` is **not** in `isSupportedHook` (line 1154), **not** in `builtInAOTHooks` (line 2297), and **not** matched in `FindTopLevelHooks` `KindExpressionStatement` (line 1281). `buildHookCall` hardcodes `Args[0]` as the callback and `Args[1]` as `deps`. |
| `internal/transform/compiler/compiler.go` | No `case "useImperativeHandle":` in `lowerHook`. `bit.refDisposes` is already emitted inside `rootVar.__nnDispose` **before** `bit.disposes` (lines 1568-1573). |
| `internal/transform/compiler/bitmask.go` | `bitState.refDisposes` (line 71) already enforces React 19 ordering (ref detach before effect cleanup). `emitFlushFn()` runs Phase 1 (state commit) → Phase 1.5 (memos) → Phase 2 (DOM updates) → Phase 3 (`$qp` passive effects). |
| `internal/construct/runtime/runtime.js` | `$ref(el, r)` (lines 164-184) already handles ref objects, callback refs, and React 19 callback ref cleanups via `el.__nnRef` / `el.__nnRefClean`. `$unmount(node)` (lines 208-213) detaches refs before `_disposeTree`. |
| `internal/construct/construct.go` | Declares `export function $ref(el: any, r: any): void;` (line 654) and `export const useImperativeHandle: any;` (line 770). |
| `internal/construct/runtime/react_compat.js` | `useImperativeHandle(ref, create)` (lines 1374-1378) runs unconditionally on every render, ignores `deps`, ignores React 19 callback ref cleanup return values, and never detaches on `ref` change or unmount. `forwardRef` (lines 966-970) works as a wrapper calling `render(props, props?.ref || null)`. |
| `internal/construct/runtime/rsc_server.js` | `export function useImperativeHandle() {}` (line 155) — correct SSR no-op. `forwardRef` (line 101) passes `(p || {}, p?.ref || null)`. |

---

## 3. AOT Design: Reusing `$ref` and `refDisposes`

Instead of inventing a new runtime primitive, `useImperativeHandle` reuses **`$ref`** on a tiny per-hook target holder object (`_ih$N`):

```ts
// Allocated once per useImperativeHandle call in component setup:
const _ih$0: any = {};
const _ih_fn$0 = (): void => {
  $ref(_ih$0, null); // detach previous handle/ref first
  // (or only pass a new handle when ref/deps change — see fast path below)
};
```

Wait — look closely at `$ref(el, r)` in `runtime.js`:
```js
export function $ref(el, r) {
  if (!el) return;
  const prev = el.__nnRef;
  if (prev === r) return;
  if (typeof el.__nnRefClean === "function") { ... }
  else if (typeof prev === "function") { prev(null); }
  else if (prev && typeof prev === "object") { prev.current = null; }
  el.__nnRef = r || null;
  if (typeof r === "function") {
    const clean = r(el);
    if (typeof clean === "function") el.__nnRefClean = clean;
  } else if (r && typeof r === "object") {
    r.current = el;
  }
}
```
`$ref(node, r)` stores the **ref** on `node.__nnRef` and assigns **`node`** as the handle value (`r.current = node` or `r(node)`).
So to reuse `$ref` directly for imperative handles, `$ref` needs one optional 3rd parameter `val = el` (defaulting to `el`, 0 change to existing callers):

```js
export function $ref(el, r, val = el) {
  if (!el) return;
  const prev = el.__nnRef;
  if (prev === r && val === el.__nnRefVal) return;
  if (typeof el.__nnRefClean === "function") {
    const cl = el.__nnRefClean;
    el.__nnRefClean = null;
    try { cl(); } catch {}
  } else if (typeof prev === "function") {
    try { prev(null); } catch {}
  } else if (prev && typeof prev === "object") {
    prev.current = null;
  }
  el.__nnRef = r || null;
  el.__nnRefVal = r ? val : undefined;
  if (typeof r === "function") {
    const clean = r(val);
    if (typeof clean === "function") el.__nnRefClean = clean;
  } else if (r && typeof r === "object") {
    r.current = val;
  }
}
```
Now every single React 19 rule falls out automatically from 3 lines in `compiler.go`:
- **Holder object:** `const _ih$0: any = {};` (stores `__nnRef`, `__nnRefClean`, `__nnRefVal`).
- **Attach / update:** `$ref(_ih$0, <refExpr>, (<createHandleBody>));`
  - If `refExpr` changes (`prevRef !== nextRef`) → detaches `prevRef` (runs `clean()`, `prevRef(null)`, or `prevRef.current = null`), then attaches new handle to `nextRef`.
  - If `deps` change → new handle object has `val !== el.__nnRefVal` → detaches old handle (important for callback refs!) and attaches new handle.
  - Note: for identical `ref` and unchanged `val`, `$ref` short-circuits immediately.
- **Unmount:** push `$ref(_ih$0, null);` onto **`lctx.bit.refDisposes`** (NOT `lctx.bit.disposes`), guaranteeing ref detachment runs **before** passive `useEffect` cleanups in `rootVar.__nnDispose`.
- **Execution timing (commit phase, before passive `useEffect`):**
  - **Mount:** run `_ih_fn$0();` synchronously in component setup (or right after DOM `walks` so internal DOM `useRef`s exist when `createHandle` runs, though closures capturing `inputRef` already work either way; placing `_ih_fn$0()` before `$qp(() => ...)` ensures parent `useEffect` always sees the attached handle).
  - **State update:** register `_ih_fn$0` in `lctx.bit.domUpdates` (Phase 2 of `_fl()`, **before** Phase 3 `$qp` passive effects) with `mask = stateMask | refStateMask`.
  - **Prop update:** register `_ih_fn$0` in `lctx.propUpdates` (`rootVar.$u(_m)`, **before** `_fle` passive effects) with `mask = propMask | refPropMask`.
  - **Deps omitted (`!h.HasDeps`):** `stateMask = -1` (if any state slots), `propMask = -1` (if any props).
  - **Deps `[]`:** `stateMask = refStateMask`, `propMask = refPropMask` (mount-only unless `ref` prop/expr itself changes!).

> **Why `domUpdates` / `propUpdates` instead of `bit.effects`?**
> `bit.effects` runs asynchronously via `$qp` (passive effects). Running `_ih_fn$0()` in `setup` / `domUpdates` / `propUpdates` guarantees the imperative handle is attached synchronously during commit — matching React 19 so sibling/parent `useEffect` hooks never observe `null` or a stale handle.

> **Important `createHandle` ordering with `ref` change:**
> When `ref` prop changes with `[]` deps, React 19 re-attaches the **existing** handle value (does not have to re-run `createHandle`). A 1-line cached handle variable handles that cleanly:
> ```ts
> const _ih$0: any = {};
> let _ih_v$0: any;
> const _ih_s$0 = (): void => { _ih_v$0 = (<createBody>); $ref(_ih$0, <refExpr>, _ih_v$0); };
> const _ih_r$0 = (): void => { $ref(_ih$0, <refExpr>, _ih_v$0); };
> ```
> - Mount: `_ih_s$0();`
> - Deps / state / prop dirty: `_ih_s$0();` (recomputes handle + re-attaches)
> - **Only** `ref` changed (e.g. `deps = []` and `ref` prop switched): `_ih_r$0();` (detaches old `ref`, attaches existing `_ih_v$0` to new `ref` without needlessly re-calling `createHandle`!).

---

## 4. Exact Minimal Edits Needed

### 4.1 `scripts/tsshim.go.tmpl`
1. `isSupportedHook` (line 1154): add `"useImperativeHandle"`.
2. `IsPureAOTComponent` → `builtInAOTHooks` (line 2297): add `"useImperativeHandle": true`.
3. `FindTopLevelHooks`:
   - `KindVariableStatement` (line 1201): skip `hook == "useImperativeHandle"` (it is a void statement hook like `useEffect`).
   - `KindExpressionStatement` (line 1281): accept `hook == "useEffect" || hook == "useImperativeHandle"` and pass `hook` to `buildHookCall`.
4. `buildHookCall` (lines 1295-1361):
   ```go
   fnIdx := 0
   if hook == "useImperativeHandle" {
       fnIdx = 1
   }
   depIdx := fnIdx + 1
   ```
   Use `fnIdx` instead of `0` when extracting `FirstArgIsFunc`, `IsBlock`, `ArrowBody`, `HasReturn`, and `depIdx` instead of `1` when extracting `HasDeps`, `DepText`, `DepExprs`, `DepNames`, `HasDynamicDeps`. (`hc.Args[0]` remains the raw `ref` expression.)

### 4.2 `internal/transform/compiler/compiler.go`
1. In `lowerHook`, add `case "useImperativeHandle":` (only requires `len(h.Args) >= 2`):
   - Rewrite `refExpr := lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))`.
   - Build `createExpr` from `h.IsBlock` / `h.ArrowBody` / `h.Args[1]` (same pattern as `useMemo`, lines 1099-1108).
   - Compute `refStateMask := lctx.depsBitmask(lctx.collectDeps(h.Args[0]))` and `refPropMask := lctx.propMaskForExpr(h.Args[0])`.
   - Compute `depStateMask`, `depPropMask` (plus optional `dynDepsVar`/`dynDepsExpr` if `h.HasDynamicDeps`), matching `useEffect`:
     - `!h.HasDeps` → `-1` (when slots/propBits exist).
     - `[]` → `0` for dep masks (so only `refStateMask`/`refPropMask` fire).
     - `[deps]` → union of state/memo/prop bits (using `lctx.ensureExprMemo(de)` for expr deps).
   - Emit (bit mode):
     - `lctx.use("$ref")`
     - Holder + handle + attach closures (`_ih$N`, `_ih_v$N`, `_ih_s$N`, optional `_ih_r$N`).
     - Append `$ref(_ih$N, null);` to `lctx.bit.refDisposes`.
     - Schedule mount call `_ih_s$N();` right after `walks` (or in `setupParts` before `$qp`).
     - Wire `_ih_s$N` into `lctx.bit.domUpdates` / `lctx.propUpdates` when `depStateMask`/`depPropMask` non-zero (and `_ih_r$N` for `ref`-only mask when `depStateMask == 0 && refStateMask != 0` or `depPropMask == 0 && refPropMask != 0`).
   - Non-bit fallback: call `$ref(_ih$N, refExpr, createExpr);` and push `() => $ref(_ih$N, null)` onto `$.c`.
2. Note on `forwardRef`: `react_compat.js` already implements `forwardRef(render)` and passes `(props, props?.ref || null)`. Any component written as `const X = forwardRef((props, ref) => ...)` currently bypasses `TopLevelFunctions` and runs through `react_compat.js` (fixed in §4.6). Supporting AOT lowering of `forwardRef` calls is an optional follow-up, not required for parity.

### 4.3 `internal/transform/compiler/bitmask.go`
- **No structural changes needed.** `bitState.refDisposes`, `bitState.domUpdates`, `emitFlushFn()`, and `lowerContext.propUpdates` already exist and run in the exact right order (ref detach before effect cleanup; Phase 2 updates before Phase 3 `$qp` passive effects).
- Optional tiny cleanup: verify in `lowerHook` that `useImperativeHandle` with `dynDepsVar` uses `lctx.use("$depsChanged")`.

### 4.4 `internal/construct/runtime/runtime.js`
- Extend `$ref` signature (line 164): `export function $ref(el, r, val = el)` with:
  - Early return: `if (prev === r && val === el.__nnRefVal) return;`
  - Store: `el.__nnRefVal = r ? val : undefined;`
  - Attach: `r(val)` (saving cleanup fn in `el.__nnRefClean`) or `r.current = val`.
- All existing 2-arg callers (`$ref(el, r)` and `$ref(el, null)`) continue to work unchanged.

### 4.5 `internal/construct/construct.go`
- Update the generated `@native-next/runtime` type declaration (line 654):
  ```ts
  export function $ref(el: any, r: any, val?: any): void;
  ```

### 4.6 `internal/construct/runtime/react_compat.js`
Update `useImperativeHandle(ref, create, deps)` (lines 1374-1378) so `forwardRef` / non-AOT components get full React 19 parity too:
- Store per-hook slot `{ ref, val, clean, deps, init }` in `inst.hooks[idx]`.
- Re-run `create()` only when `!slot.init`, `deps` omitted, or `!depsEqual(slot.deps, deps)`.
- When `slot.ref !== ref` or `val` changed:
  - Detach old ref (`slot.clean()` if function, else `slot.ref(null)` if function, else `slot.ref.current = null`).
  - Attach new ref (`slot.clean = ref(val)` if function, else `ref.current = val`).
- Push unmount cleanup onto `inst.cleanups` (or run on unmount before effect cleanups) to detach `slot`.

*(No changes needed in `rsc_server.js` — `useImperativeHandle() {}` is already a clean SSR no-op.)*

---

## 5. Parity Test Cases for `tests/hook-lab`

1. **Ref-as-prop + ref object (`[]` deps):**
   Parent passes `const handleRef = useRef(null)` to `function Counter({ ref })` exposing `{ inc, getCount }`. Assert `handleRef.current` is populated on mount, calling `handleRef.current.inc()` updates child state, and `handleRef.current === null` after unmount (and before child's `useEffect` cleanup fires).
2. **`forwardRef` compatibility:**
   Same imperative handle exposed via `const LegacyCounter = forwardRef((props, ref) => ...)`. Assert parent can invoke exposed methods and receives `null` on unmount.
3. **Callback ref + React 19 cleanup:**
   Parent passes a callback ref `(h) => { log.push("attach:" + h.id); return () => log.push("cleanup:" + h.id); }`. Verify cleanup runs on unmount (and **never** calls `cb(null)`), and a non-cleanup callback ref receives `cb(null)` on unmount.
4. **Dependency modes (omitted vs `[]` vs `[dep]`):**
   Child tracks `createCount`. Render with two state vars `a` and `b`:
   - `deps` omitted: `createCount` increments on both `a` and `b` updates.
   - `deps = []`: `createCount` stays `1` across both `a` and `b` updates.
   - `deps = [a]`: `createCount` increments when `a` changes, stays unchanged when only `b` changes, and the handle returns the updated `a`.
5. **Dynamic `ref` prop switching:**
   Parent switches `<Child ref={useA ? refA : refB} />`. Assert on toggle: `refA.current === null` and `refB.current` holds the handle — without requiring `createHandle` to re-run when `deps` is `[]`.
