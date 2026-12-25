# React 19 `useFormStatus` — Spec & Bitmask AOT Design

## 1. Current State (Verified)

| File | Current `useFormStatus` / `_FormStatusContext` / `<form action>` status |
| --- | --- |
| `scripts/tsshim.go.tmpl` | `isSupportedHook` (L1152–1157) is **missing** `"useFormStatus"`. `FindTopLevelHooks` (L1255) only allows `ObjectBindingPattern` for `"useContext"`, `"useMemo"`, and `"useSyncExternalStore"`. `IsPureAOTComponent` `builtInAOTHooks` (L2332–2351) is **missing** `"useFormStatus"`. |
| `internal/transform/compiler/compiler.go` | No `case "useFormStatus":` in Pass 0 (`totalStateSlots`, L404), Pass 1 (slot allocation, L646), or Pass 2 (lowering, L1155). `useContext` already provides the exact lowering template including bit-slot allocation, `$cx`, `lctx.bit.disposes`, and destructured `_ctx$N` Phase 1.5 `Object.is` per-field short-circuiting. |
| `internal/transform/compiler/jsx.go` | No special handling for `<form action={fn}>` in `buildTemplate` (L351–530) or `emitDynamicAttr` (L902–1140). A function-valued `action` prop currently falls through to generic `el.setAttribute("action", String(_v))` at L1135–1136, and `<form>` children are not wrapped in a `$formCtx` cell push/pop. |
| `internal/construct/runtime/runtime.js` | Already has `$cx(ctx, onChange)` (L257–264), `snapCtx()` (L975–995), and `runCtx(snap, fn)` (L997–1035), all of which handle `_cellStack` and `_ownerStack`. No `$formCtx` or `$formAct` export yet. |
| `internal/construct/construct.go` | Ambient `declare module "@native-next/runtime"` (L655–680) has `$cx` / `$trExit` / `snapCtx` / `runCtx`, and `declare module "react-dom"` (L781) already declares `useFormStatus: any`. No `$formCtx` or `$formAct` decl yet. |
| `internal/construct/runtime/react_compat.js` | Defines a **private** `_FormStatusContext = createContext({ pending: false, data: null, method: null, action: null })` (L1590) and `export function useFormStatus() { return useContext(_FormStatusContext); }` (L1592–1594). Because `_FormStatusContext` is module-private and never pushed by `<form action>`, `useFormStatus()` always reads the idle default and cannot share state with AOT trees. |
| `internal/construct/runtime/rsc_server.js` | `export function useFormStatus() { return { pending: false, data: null, method: null, action: null }; }` (L158). Already spec-compliant for SSR (no active submission on server). **No edit needed.** |

---

## 2. Official React 19 Spec (`react-dom`)

```ts
import { useFormStatus } from "react-dom";

const { pending, data, method, action } = useFormStatus();
```

1. **Zero arguments:** Reads the submission status of the nearest **parent** `<form>` element rendered with a function `action={fn}`. It does **not** track a `<form>` rendered inside the same component calling `useFormStatus()`.
2. **Idle / outside-a-form return value:**
   ```js
   { pending: false, data: null, method: null, action: null }
   ```
   A single shared frozen/idle object is reused when idle to keep identity stable and avoid unnecessary allocations.
3. **Active submission return value:** When the parent `<form action={fn}>` is submitted:
   - Prevent default browser navigation (`e.preventDefault()`).
   - Construct `data = new FormData(el, e.submitter)` (falling back to `new FormData(el)` if `submitter` is unavailable).
   - Resolve `method`: `(el.getAttribute("method") || "get").toLowerCase()` (or `"post"` if React form-action convention requires; React 19 reflects the form's effective submission method, defaulting to `"get"` unless `method="post"` / `submitter.formMethod` is set).
   - Transition the form's status cell to:
     ```js
     { pending: true, data, method, action: fn }
     ```
   - Invoke `fn(data)` and await the result if it is a thenable (`res && typeof res.then === "function"`).
   - On settlement (`finally` — both fulfill and reject), **only if this submission is still the latest** (`seq === currentSeq`), revert the cell to the idle object:
     ```js
     { pending: false, data: null, method: null, action: null }
     ```
4. **String `action` URL:** If `action` evaluates to a string (not a function), `<form>` falls back to standard HTML `el.setAttribute("action", action)` and native submission proceeds untouched.
5. **Reactivity & scoping:** Because status is carried via a per-`<form>` cell pushed onto `$formCtx._cellStack` during child evaluation, nested `<form>` elements naturally isolate their own status (an inner button only observes the inner `<form>`).

---

## 3. Zero-New-Machinery AOT Lowering

This design adds **zero new reactivity primitives** — it reuses the exact `$cx` / `_cellStack` / `bitMemo` protocol already used by `createContext` + `useContext`.

### 3.1 Shared `$formCtx` and `$formAct` in `runtime.js`

```js
export const _FORM_IDLE = { pending: false, data: null, method: null, action: null };

export const $formCtx = {
  _value: _FORM_IDLE,
  _cellStack: [],
  _ownerStack: [],
};

function _notifyFormCell(cell, nextVal) {
  cell.v = nextVal;
  if (cell.s.size > 0) {
    const cbs = Array.from(cell.s);
    for (let i = 0; i < cbs.length; i++) cbs[i](nextVal);
  }
}

export function $formAct(el, fn, cell) {
  if (typeof fn !== "function") {
    el.$$nnFormAct = null;
    if (fn == null || fn === false) el.removeAttribute("action");
    else el.setAttribute("action", String(fn));
    return;
  }
  el.removeAttribute("action");
  el.$$nnFormAct = fn;
  if (el.$$nnFormBound) return;
  el.$$nnFormBound = true;
  el.$$nnFormSeq = 0;
  el.addEventListener("submit", (e) => {
    const act = el.$$nnFormAct;
    if (typeof act !== "function") return;
    e.preventDefault();
    const seq = ++el.$$nnFormSeq;
    const submitter = e.submitter || null;
    const rawMethod = (submitter && submitter.getAttribute("formmethod")) || el.getAttribute("method") || "get";
    const method = String(rawMethod).toLowerCase();
    const data = submitter ? new FormData(el, submitter) : new FormData(el);
    _notifyFormCell(cell, { pending: true, data, method, action: act });
    const done = () => {
      if (el.$$nnFormSeq === seq) _notifyFormCell(cell, _FORM_IDLE);
    };
    let res;
    try {
      res = act(data);
    } catch (err) {
      done();
      throw err;
    }
    if (res && typeof res.then === "function") {
      res.then(done, done);
    } else {
      done();
    }
  });
}
```

Key properties:
- **Re-entrant / reactive `action`:** Re-calling `$formAct(el, nextFn, cell)` when state or props change only updates `el.$$nnFormAct` — the `submit` listener is attached once (`el.$$nnFormBound`).
- **Overlapping submissions:** `el.$$nnFormSeq` ensures an earlier slow promise settling after a newer submission does **not** prematurely flip `pending` back to `false`.
- **Same cell stack as `createContext`:** `$cx($formCtx, onChange)` automatically reads the innermost `<form>`'s cell from `$formCtx._cellStack` and unsubscribes on component unmount via `cell.s.delete(onChange)`.
- **Compat interoperability:** `react_compat.js` attaches `createContext`'s Provider/Consumer fields onto the imported `$formCtx` (instead of allocating a separate private `_FormStatusContext`), so both Pure AOT `<SubmitButton>` and compat `<SubmitButton>` read the same active `<form>` cell.

### 3.2 `<form action={expr}>` Lowering in `jsx.go`

When `n.tag == "form"` and `n.attrs` contains a dynamic `action` expression (`a.name == "action" && a.isExpr`):

1. **Allocate a per-form cell** before emitting `<form>`'s children:
   ```ts
   const _fc0: any = { v: $formCtx._value, s: new Set() };
   ```
   (Calls `c.use("$formCtx")` and `c.use("$formAct")`.)
2. **Wrap children evaluation** (both the single-child container fast path at L409–431 and the general multi-child slots path at L440+) in a `$formCtx` cell push/pop:
   ```ts
   $formCtx._cellStack.push(_fc0);
   try {
     /* emit child walks for <form>'s children */
   } finally {
     $formCtx._cellStack.pop();
   }
   ```
   Inside `try`, every child component calling `useFormStatus()` executes `$cx($formCtx, ...)` while `_fc0` is at the top of `$formCtx._cellStack`. Components rendered *outside* `<form>` (including the component declaring `<form>` itself) still see `_FORM_IDLE` because `_fc0` is popped in `finally`.
3. **Wire `action` in `emitDynamicAttr`:** When `tag == "form" && a.name == "action"` and a form cell var is active:
   - Emit `$formAct(elVar, rewritten, cellVar);`
   - If `deps` or `propMask` is non-zero, wrap it with the same `emitBitWatch` / `propUpdates` machinery used by other dynamic attributes so `el.$$nnFormAct` stays fresh.

### 3.3 `useFormStatus()` Lowering in `compiler.go`

Lower identically to `useContext($formCtx)` with zero arguments:
- `rawCtxArg := "$formCtx"`
- `ctxExpr := "$formCtx"`
- `isDynamicCtx := false`
- `lctx.use("$formCtx")`
- **Both binding shapes supported:**
  - Object binding: `const status = useFormStatus()` → single bit slot, updated via `$cx($formCtx, ...)`.
  - Destructured binding: `const { pending, data, method, action } = useFormStatus()` → hidden `_ctx$N` bit slot + Phase 1.5 `bitMemo` per field with `Object.is` short-circuiting. If a button only reads `pending`, unrelated status fields never cause extra DOM updates.

---

## 4. Exact Minimal Edits Needed

### 4.1 `scripts/tsshim.go.tmpl`
1. `isSupportedHook` (L1154): add `"useFormStatus"` to the `case` list.
2. `FindTopLevelHooks` (L1255): change guard to:
   ```go
   if hook != "useContext" && hook != "useMemo" && hook != "useSyncExternalStore" && hook != "useFormStatus" {
   ```
3. `IsPureAOTComponent` `builtInAOTHooks` (L2332–2351): add `"useFormStatus": true,`.

### 4.2 `internal/construct/runtime/runtime.js`
1. Export `_FORM_IDLE`, `$formCtx`, and `$formAct(el, fn, cell)` (next to `$cx` / `$ses`, around L264–270).

### 4.3 `internal/construct/construct.go`
1. In `declare module "@native-next/runtime"` (around L655–665), add:
   ```ts
   export const $formCtx: any;
   export function $formAct(el: Element, fn: any, cell: any): void;
   ```

### 4.4 `internal/construct/runtime/react_compat.js`
1. Line 7: import `$formCtx` from `"@native-next/runtime"`.
2. Lines 1590–1594: replace the private `_FormStatusContext = createContext(...)` with reusing the shared `$formCtx` (initializing `_subsByOwner`, `_lastValByOwner`, `_cellByOwner`, `Provider`, `Consumer` on `$formCtx` so `useFormStatus()` stays a single `useContext($formCtx)` call and shares the exact same `_cellStack` with AOT `<form action>`).

### 4.5 `internal/transform/compiler/compiler.go`
1. **Pass 0 (`totalStateSlots`, L404):** add `case "useFormStatus":` incrementing `totalStateSlots` whenever `(len(h.Bindings) >= 1 && h.Bindings[0] != "") || len(h.ObjBindings) > 0 || h.ObjRest != ""` (**no** `len(h.Args) >= 1` check).
2. **Pass 1 (slot allocation, L646):** add `case "useFormStatus":` sharing the exact bit-slot / `_ctx$N` allocation branch with `"useContext"` (again without the `len(h.Args) >= 1` check).
3. **Pass 2 (lowering, L1155):** handle `case "useFormStatus":` by falling into the `useContext` bit-mode emitter with `rawCtxArg = "$formCtx"`, `ctxExpr = "$formCtx"`, `isDynamicCtx = false`, and `lctx.use("$formCtx")` (also keeping the non-bit fallback identical to `useContext`).

### 4.6 `internal/transform/compiler/jsx.go`
1. Add a helper `findFormActionAttr(attrs []jsxAttr) (jsxAttr, bool)` that matches `a.name == "action" && a.isExpr`.
2. In `buildTemplate` (L351–530), when `n.tag == "form"` has a dynamic `action` attr:
   - Allocate `cellVar := c.nextVar("fc")`, emit `const <cellVar>: any = { v: $formCtx._value, s: new Set() };` (and register `c.use("$formCtx")`, `c.use("$formAct")`).
   - Push/pop `$formCtx._cellStack` around the emission of `<form>`'s children walks (covering both the sole-dynamic-child fast path at L409–431 and the multi-child path).
   - Thread `cellVar` into `emitDynamicAttr` so `tag == "form" && a.name == "action"` emits `$formAct(elVar, rewritten, cellVar)` (with `emitBitWatch` / `propUpdates` when reactive).

---

## 5. Parity Test Cases (`tests/hook-lab`)

1. **Idle / outside-form baseline:**
   - Render a `<StatusBadge>` calling `const { pending, data, method, action } = useFormStatus()` *outside* any `<form>` and inside a `<form action={asyncFn}>` before submission.
   - Assert both render `pending: false`, `data: null`, `method: null`, `action: null`.
   - Also call `useFormStatus()` in the same component that renders `<form action={asyncFn}>` and assert it stays idle during submission (parent-only rule).

2. **Async `<form action={fn}>` lifecycle + FormData + method + action identity:**
   - Render `<form method="post" action={submitAction}>` with `<input name="item" defaultValue="alpha" />` and child `<SubmitButton>` reading `const { pending, data, method, action } = useFormStatus()`.
   - Trigger form submission with a deferred promise in `submitAction`.
   - Assert immediately while unresolved: `pending === true`, `data instanceof FormData`, `data.get("item") === "alpha"`, `method === "post"`, `action === submitAction`, button `disabled === true`.
   - Resolve (and in a sub-case reject) the deferred promise and flush microtasks.
   - Assert reversion: `pending === false`, `data === null`, `method === null`, `action === null`, button `disabled === false`.

3. **Destructured Phase 1.5 isolation & nested forms:**
   - Render two sibling buttons inside an outer `<form action={outerFn}>`: one reads `{ pending } = useFormStatus()` and tracks DOM update count; a nested inner `<form action={innerFn}>` contains its own `<InnerButton>`.
   - Submit the inner form only: assert `<InnerButton>` reports `pending: true` while the outer button remains `pending: false` with zero extra updates.
   - Trigger two overlapping submissions on the outer form (submission #1 resolves *after* submission #2 starts): assert `pending` stays `true` until submission #2 settles (verifying `el.$$nnFormSeq` protection).
