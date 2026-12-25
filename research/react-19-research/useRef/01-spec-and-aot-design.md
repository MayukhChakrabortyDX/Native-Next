# React 19 `useRef` & Ref Semantics — Official Spec, AOT Design & Backwards Regressions

## 1. Official React 19 Specification

### 1.1 `useRef(initialValue)`
- Returns a **mutable ref object** `{ current: initialValue }` with **guaranteed stable object identity** for the full lifetime of the component instance.
- `initialValue` is used **only on the initial mount** (if omitted, `initialValue` is `undefined`).
- Mutating `ref.current = next` does **NOT** schedule a re-render or notify subscribers.
- Reading `ref.current` inside event handlers, `useEffect`, or `useLayoutEffect` always observes the latest mutated value (never snapshotted).

### 1.2 DOM `ref` Attachment, Updates, and Unmount Detachment
When a `ref` prop is passed to a host DOM element (`<div ref={...} />`, `<input {...props} />`):

| Ref Form | On Mount | On `ref` Identity Change (`prev !== next`) | On Unmount |
|---|---|---|---|
| **Ref Object** (`{ current }`) | `ref.current = el` | `prev.current = null`; `next.current = el` | `ref.current = null` |
| **Callback Ref (no return / non-fn return)** | `cb(el)` | `prev(null)`; `next(el)` | `cb(null)` |
| **React 19 Callback Ref with Cleanup** (`(el) => () => cleanup()`) | `clean = cb(el)` | `prevClean()` *(does NOT call `prev(null)`!)*; `nextClean = next(el)` | `clean()` *(does NOT call `cb(null)`!)* |
| **`null` / `undefined`** | no-op | detach `prev` (per above) | no-op |

**Critical React 19 Spec Rule:**
> Starting in React 19, if a ref callback returns a **cleanup function**, React invokes that cleanup function when the element unmounts or when the ref callback changes — and does **NOT** invoke `cb(null)`. Only callback refs that do *not* return a function receive `cb(null)` on detach/unmount.

### 1.3 React 19 `ref` as a Regular Prop (No `forwardRef` Required)
- Function components receive `ref` directly inside `props`: `function Input({ ref, ...rest }) { return <input ref={ref} {...rest} />; }`.
- `forwardRef(render)` remains supported as a thin compatibility wrapper (`render(props, props.ref ?? null)`).
- Spreading `{...props}` onto a host element (`<input {...props} />`) must attach `props.ref` via the same ref lifecycle — **never** `el.setAttribute("ref", ...)`.

### 1.4 Execution Order
- **Mount:** DOM nodes created → DOM `ref`s attached (so `ref.current` is non-null) → `useLayoutEffect` → passive `useEffect` (`$qp`).
- **Update:** DOM updated → changed `ref`s detached (old) then attached (new) → `useLayoutEffect` → passive `useEffect`.
- **Unmount:** Subtree `$unmount(node)` runs component `__nnDispose` + detaches every element's attached ref (running React 19 cleanup or `cb(null)` or `ref.current = null`).

---

## 2. Gaps Found in Current Native Next Implementation

1. **`spread()` in `runtime.js` sets `ref` as an HTML attribute (`el.setAttribute("ref", "[object Object]")`)** — breaks React 19 `function Input(props) { return <input {...props} />; }`.
2. **DOM `ref`s are never detached on unmount** — `myRef.current` leaks the detached DOM node forever; callback refs never get `cb(null)`; React 19 ref cleanup functions are completely ignored.
3. **Dynamic / reactive `ref={cond ? refA : refB}` or prop `ref={props.ref}` never updates** — attached once at mount, never detached/re-attached when the ref changes.
4. **`insert()` in `runtime.js` calls `prev[i].__nnDispose()` directly instead of `$unmount(prev[i])`** — skips recursive child disposal and child DOM ref detachment when a branch/list removes nodes.
5. **`react_compat.js` (`_attachRefs`, `_morphNode`, `createElement`)** ignores React 19 ref cleanup return values and does not detach refs when morphed/removed.
6. **`dynTag()` in `runtime.js`** attaches `ref` once without storing cleanup or wiring unmount detachment.

---

## 3. Zero-Overhead AOT Compilation Design

### 3.1 Compile-Time Ref Classification (`lctx.refs`)
Track every `useRef` binding name in `lctx.refs map[string]bool`:
- **Zero-bit invariant:** `const r: { current: any } = { current: init };` allocates **0 bits** in `_d`/`_c` and **0 slots** in `$.v`.
- **Fast Path — Direct Static Local `useRef` on DOM element (`<div ref={myRef} />`):**
  When `a.name == "ref"` and `strings.TrimSpace(a.expr)` is a known local `useRef` binding (`c.refs[expr]`) and NOT a reactive prop/state:
  - **Mount (`walks`):** `myRef.current = _e0;` (1 property write, 0 runtime calls, 0 closures!)
  - **Unmount (`disposes`):** `myRef.current = null;` (inside component's `__nnDispose` — or `onCleanup` inside a sub-branch like `.map()` / conditional!)
  - **0 bytes of `$ref` overhead** on the most common ref pattern in React!
- **General / Dynamic / Callback / Prop Ref (`ref={props.ref}`, `ref={cb}`, `ref={cond ? rA : rB}`):**
  Use the tiny unified runtime helper `$ref(el, r)`:
  - **Static (0 reactive deps):** `$ref(_e0, expr);` once in `walks`. Unmount is automatic because `$ref` stores `el.__nnRef` / `el.__nnRefClean` and `$unmount(node)` detaches it recursively!
  - **Reactive (≥1 reactive deps, e.g. `ref={cond ? rA : rB}`, `ref={props.ref}`, or inline callback capturing reactive state):**
    - On mount: `$ref(_e0, expr);`
    - On bitmask update (`emitBitWatch`): `$ref(_e0, expr);` — `$ref` short-circuits with `if (el.__nnRef === r) return;` when identity didn't change, and otherwise cleanly detaches the previous ref (running React 19 cleanup or `prev(null)` or `prev.current = null`) before attaching `r`!
- **`spread(el, getProps)` and `dynTag(tag, props)`:**
  - Route `k === "ref"` directly to `$ref(el, v)` (and `$ref(el, null)` if `ref` was present in `prevProps` and removed in `props`).

### 3.2 Unified Runtime Helper `$ref(el, r)` & `$unmount(node)`
```js
export function $ref(el, r) {
  if (!el) return;
  const prev = el.__nnRef;
  if (prev === r) return;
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
  if (typeof r === "function") {
    const clean = r(el);
    if (typeof clean === "function") el.__nnRefClean = clean;
  } else if (r && typeof r === "object") {
    r.current = el;
  }
}
```
And inside `$unmount(node)`:
```js
export function $unmount(node) {
  if (!node) return;
  if (node.__nnRef || node.__nnRefClean) $ref(node, null);
  if (typeof node.__nnDispose === "function") {
    const fn = node.__nnDispose;
    node.__nnDispose = null;
    try { fn(); } catch {}
  }
  const ch = node.childNodes;
  if (ch) {
    for (let i = 0; i < ch.length; i++) $unmount(ch[i]);
  }
  if (node.parentNode) node.remove();
}
```
*(Note the order in `$unmount`: detach `node`'s own ref first, then `__nnDispose`, then recurse children — matches React 19's mutation-phase ref detach before passive `useEffect` cleanup!)*

---

## 4. Backwards Regressions into `useState`, `useEffect`, `useMemo`, `useContext`

1. **`useEffect` / `useMemo` Static Ref Dep Elimination:**
   - Because `useRef` bindings are tracked in `lctx.refs`, `useEffect(fn, [myRef])` and `useMemo(fn, [myRef])` recognize `myRef` as **statically constant (0 bits)** — never emitting an `ensureExprMemo` slot or `$depsChanged` check for `[myRef]`, and compiling `useMemo(fn, [myRef])` to a plain `const` and `useEffect(fn, [myRef])` to a mount-only effect!
   - Meanwhile, `useEffect(fn, [myRef.current])` IS recognized as a member expression (not bare `myRef`), so if the component re-renders due to another state/prop update, `ensureExprMemo` checks `Object.is(prev, myRef.current)`!
2. **Child Prop-Bitmask Push (`_el.$u(_pm)`) Zero-Bit Optimization:**
   - Passing `<Child ref={myRef} />` or `<Child boxRef={myRef} />` has `collectDeps("myRef") == []`, so `ref` is passed as a plain value property (not a getter), allocates **0 bits** in parent's push mask, and never wakes the child on parent re-renders.
   - Passing `<Child ref={cond ? rA : rB} />` DOES have reactive deps → passed as `get ref()`, triggers child's `ref` prop bit in `$u(_pm)`, which calls `$ref(_e0, ref)` cleanly!
3. **`insert()` Recursive Unmount Unification (`runtime.js`):**
   - Replacing raw `prev[i].__nnDispose()` + `prev[i].remove()` in `insert()` with `$unmount(prev[i])` fixes nested `useEffect` cleanup + `useContext` unsubscribe + DOM `ref` detachment across **all** dynamic conditionals and expressions (not just `useRef`).
4. **Compat Interop (`react_compat.js`):**
   - `_attachRefs`, `_morphNode`, and `createElement` delegate to `$ref(el, r)` so React 19 ref cleanups and unmount detachment work identically in Compat components and across Pure AOT ↔ Compat boundaries (e.g., Radix UI / shadcn components).
