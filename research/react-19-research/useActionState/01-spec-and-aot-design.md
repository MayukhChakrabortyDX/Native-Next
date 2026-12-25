# React 19 `useActionState` — Spec & Bitmask AOT Design

## 1. Current State (Verified)

| File | Current `useActionState` / `<form action={...}>` status |
| --- | --- |
| `scripts/tsshim.go.tmpl` | Already includes `"useActionState"` in `isSupportedHook` (L1154) and `builtInAOTHooks` (L2350). **No edit needed.** |
| `internal/transform/compiler/compiler.go` | Pass 0 (L397–403) counts `useActionState` (`1` slot for `state`, `+1` optional slot for `isPending`). Pass 1 (L476–498) allocates `bitSlot`s in bitmode or frame slots when `> 30` slots. Pass 2 `case "useActionState":` (L1468–1524) **already has a bitmode branch** (L1478–1506) and a legacy `$f`/`$g`/`$s` fallback (L1507–1524), **but both lack FIFO queuing, `$trEnter()`/`$trExit()`, expression rewriting, and safe state cursor reads.** |
| `internal/transform/compiler/jsx.go` | `emitDynamicAttr` (L902–1155) has **no** `<form action={fn}>` handling. Function `action` props fall through to `el.setAttribute("action", String(fn))`. |
| `internal/construct/runtime/runtime.js` | Already has `$trEnter()` (L274), `$trExit()` (L277), `$onTrEnd(fn)` (L286), `$cx(ctx, onChange)` (L257), and delegated `"submit"` event (L26). **Missing** `$formAct(el, fn)` and shared `FormStatusCtx` update plumbing. |
| `internal/construct/construct.go` | Already declares `$trEnter`, `$trExit`, `$onTrEnd` (L654–656) and `useFormStatus`, `useActionState`, `useOptimistic` (L781–783). **Missing** ambient declaration for `$formAct` (and `$FormStatusCtx` if shared). |
| `internal/construct/runtime/react_compat.js` | `_FormStatusContext` (L1590) is private and never updated. `useActionState` (L1597–1611) captures stale `state` in `useCallback([action, state])`, has no FIFO queue, changes `formAction` identity on every state change, and never calls `$trEnter()`/`$trExit()`. |
| `internal/construct/runtime/rsc_server.js` | `useActionState(_a, init)` (L157) returns `[init, async () => {}, false]`; `useFormStatus()` (L158) returns `{ pending: false, data: null, method: null, action: null }`. **No edit needed.** |

---

## 2. Official React 19 Spec & Bitmask AOT Semantics

Signature:
```ts
const [state, formAction, isPending] = useActionState(action, initialState, permalink?);
```

### 2.1 Core Semantics

1. **Initial state:** `state` initializes to `initialState` on mount; `isPending` (optional 3rd binding) initializes to `false`.
2. **Sequential FIFO Queue (no races):**
   - Calling `formAction(p1); formAction(p2);` enqueues `[p1, p2]` and drains strictly sequentially:
     1. Run `const s1 = await action(state, p1);`
     2. Commit `s1` (into `nextVar` and schedule `_fl` with `_d |= bit`).
     3. Run `const s2 = await action(s1, p2);` (**must** read `s1`, never stale `s0`!).
     4. Commit `s2`.
   - Never runs two invocations of `action` concurrently.
3. **`isPending` lifecycle (optional 3rd binding):**
   - Flips `true` once when the drain loop starts from idle (`!_busy`).
   - Stays `true` across all queued payloads.
   - Resets to `false` in `finally` only when the queue is completely empty.
4. **Transition integration (`useOptimistic` auto-revert):**
   - Wrap drain execution in `$trEnter()` / `$trExit()`.
   - When the queue finishes (resolves or throws), `$trExit()` decrements `_trDepth` and fires any registered `$onTrEnd` callbacks so `useOptimistic` auto-reverts if the action didn't update the passthrough or threw.
5. **Post-unmount safety:**
   - Guard both entry (`formAction`) and every async continuation/commit with `if (_d < 0) return;`.
   - If unmounted while draining, clear the queue, exit transition safely (`$trExit()`), and do not write state or schedule `_fl`.
6. **Stable `formAction` identity:**
   - Allocated once during component setup; closes over local queue `_aq`, `_busy`, state vars, and `$trEnter`/`$trExit`. Never changes identity across flushes or prop pushes.
7. **`permalink` (optional 3rd arg):**
   - Used in SSR/no-JS progressive enhancement as the `<form action={permalink}>` URL when JavaScript has not hydrated yet. Client-side AOT execution can accept and ignore it (or optionally set it as fallback attribute before hydration).

### 2.2 Lowered Bitmask AOT Output

For `const [state, formAction, isPending] = useActionState(actionFn, init);`:

```ts
let state: any = <init>, _n$0: any = state;
let isPending: boolean = false, _n$1: boolean = false;
const _aq$2: any[] = [];
let _ab$2: boolean = false;
const formAction = (_arg: any): void => {
  if (_d < 0) return;
  _aq$2.push(_arg);
  if (_ab$2) return;
  _ab$2 = true;
  if (_d >= 0) { _n$1 = true; if (!_d) $q(_fl); _d |= 2; }
  $trEnter();
  (async (): Promise<void> => {
    try {
      while (_aq$2.length > 0 && _d >= 0) {
        const _p = _aq$2.shift();
        const _cur = _d & 1 ? _n$0 : state;
        const _res = await (<actionFn>)(_cur, _p);
        if (_d < 0) return;
        _n$0 = _res;
        if (!_d) $q(_fl);
        _d |= 1;
      }
    } finally {
      _aq$2.length = 0;
      _ab$2 = false;
      if (_d >= 0) { _n$1 = false; if (!_d) $q(_fl); _d |= 2; }
      $trExit();
    }
  })();
};
```

> **Note on `_cur`:** Reading `(_d & bit ? nextVar : sig)` guarantees that payload `p2` immediately sees `s1` computed by `p1` even if the microtask flush `_fl` hasn't drained yet.
>
> **Note on `pendingVar == ""`:** Omit the `isPending` / `_n$1` declaration and the two `pending` bitmask writes; keep `_aq`, `_ab`, `$trEnter()`, `$trExit()`, and the `while` loop identical.
>
> **Note on error propagation:** If `actionFn` throws, `finally` still resets `_ab = false`, clears `_aq` (or lets caller handle), flips `isPending = false`, and calls `$trExit()`.

### 2.3 `<form action={fn}>` & `useFormStatus()`

When `<form action={fn}>` is submitted:
1. If `typeof fn !== "function"`, behave as a standard HTML attribute (`el.setAttribute("action", fn)` or remove when null/false).
2. If `typeof fn === "function"`:
   - Intercept `submit` via `el.$$submit` (root-delegated event) or `addEventListener("submit", ...)`.
   - Call `e.preventDefault()`.
   - Build `const fd = typeof FormData !== "undefined" ? new FormData(el, e.submitter || undefined) : null;` (with fallback `new FormData(el)` if the 2-arg constructor throws).
   - Determine `method = (el.getAttribute("method") || "get").toLowerCase()`.
   - Update active `FormStatusCtx` subscribers inside the form subtree to `{ pending: true, data: fd, method, action: fn }`.
   - Call `$trEnter()`.
   - `try { await fn(fd); } finally { /* reset FormStatusCtx to { pending: false, data: null, method: null, action: null } */ $trExit(); }`.

---

## 3. Exact Bugs / Gaps in Current Code

1. **`compiler.go` (`case "useActionState":`, L1468–1524):**
   - **Existing state:** Already has a bitmode lowering path (L1478–1506) and a legacy `$f`/`$g`/`$s` fallback (L1507–1524) for components with `> 30` state slots.
   - **Bug 1 (no FIFO queue):** Both paths execute `actionFn` immediately in parallel on every call. `formAction(p1); formAction(p2);` races, passes stale `state` to `p2`, lets the earlier call overwrite the later one, and flips `isPending` back to `false` prematurely.
   - **Bug 2 (missing `$trEnter()` / `$trExit()`):** Neither path wraps execution in `$trEnter()` / `$trExit()`, so `useOptimistic` auto-revert listeners (`$onTrEnd`) never trigger when `formAction` settles.
   - **Bug 3 (unrewritten args, L1477):** `actionFn` and `init` use raw `strings.TrimSpace(h.Args[0/1])` instead of `lctx.rewriteExpr(...)`, breaking closures over signals/props inside inline actions or initializers.
   - **Bug 4 (stale `state` cursor):** Even after adding a queue, reading `sig` directly instead of `(_d & bit ? nextVar : sig)` reads stale state between sequential loop iterations if `_fl` hasn't run yet.
   - **Bug 5 (legacy fallback missing unmount guard, L1515–1522):** Unconditionally calls `$s($, idx, ...)` and `$s($, pIdx, ...)` after `await`.

2. **`jsx.go` (`emitDynamicAttr`, L902–1155):**
   - **Gap:** No branch for `strings.EqualFold(tag, "form") && a.name == "action"`. Function actions fall through to `el.setAttribute("action", String(fn))`.

3. **`runtime.js`:**
   - **Gap 1:** Missing `$formAct(el, fn)` helper to prevent default submit, build `FormData`, wrap in `$trEnter()`/`$trExit()`, and drive `FormStatusCtx`.
   - **Gap 2:** Missing exported `FormStatusCtx` (or internal setter) so `useFormStatus()` descendants inside `<form action={fn}>` react to `{ pending, data, method, action }`.

4. **`construct.go`:**
   - **Gap:** Missing ambient declaration `export function $formAct(el: any, fn: any): void;` (and `FormStatusCtx` if imported from `@native-next/runtime`).

5. **`react_compat.js`:**
   - **Bug 1 (`useActionState`, L1597–1611):** Uses `useCallback(async (payload) => ..., [action, state])` — no FIFO queue, stale `state` on rapid calls, unstable `formAction` identity, and no `$trEnter()`/`$trExit()`.
   - **Bug 2 (`_FormStatusContext`, L1590):** Private to `react_compat.js` and never populated during `<form action={fn}>` submission.

---

## 4. Exact Minimal Edits Needed

### 4.1 `scripts/tsshim.go.tmpl`
- **No edit needed.**

### 4.2 `internal/transform/compiler/compiler.go` (`case "useActionState":`, L1468–1524)
1. Rewrite `actionFn` and `init` with `lctx.rewriteExpr(...)`.
2. In bitmode (L1478–1506):
   - Add `lctx.use("$trEnter")` and `lctx.use("$trExit")` (plus existing `lctx.use("$q")`).
   - Emit queue array (`qVar := lctx.nextVar("aq")`) and busy flag (`bVar := lctx.nextVar("ab")`).
   - Guard entry and post-`await` writes with `if (_d < 0) return;`.
   - Read current state as `(_d & sl.bit ? sl.nextVar : sig)`.
   - Flip `isPending` `true` when entering drain and `false` in `finally` after clearing `_aq` and resetting `_ab = false`, wrapped with `$trEnter()` / `$trExit()`.
3. In legacy fallback (L1507–1524):
   - Mirror the same FIFO queue + `_busy` flag + `$trEnter()`/`$trExit()` + disposed-frame guard (`$T[$.id]`).

### 4.3 `internal/transform/compiler/jsx.go` (`emitDynamicAttr`, before L1102)
Add a `<form action={...}>` branch before `isDOMProp`:
```go
if strings.EqualFold(tag, "form") && a.name == "action" {
    rewritten := c.rewriteExpr(a.expr)
    deps := c.collectDeps(a.expr)
    c.use("$formAct")
    applyAct := fmt.Sprintf("$formAct(%s, %s);", elVar, rewritten)
    if len(deps) > 0 {
        // reuse emitBitWatch / $w pattern like other dynamic attrs
        hasTree, boxDeps := c.hasTreeDeps(deps)
        if c.isBitMode() && hasTree {
            c.emitBitWatch(deps, applyAct, walks)
        } else if hasTree && len(boxDeps) == 0 {
            c.markFrame()
            c.use("$w")
            *walks = append(*walks, fmt.Sprintf("$w($, () => { %s });", applyAct))
        } else {
            uVar := c.nextVar("u")
            *walks = append(*walks, fmt.Sprintf("const %s = () => { %s };", uVar, applyAct))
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
    } else if pm := c.propMaskForExpr(a.expr); !c.isSub && pm > 0 {
        uVar := c.nextVar("u")
        *walks = append(*walks, fmt.Sprintf("const %s = (): void => { %s }; %s();", uVar, applyAct, uVar))
        c.propUpdates = append(c.propUpdates, bitUpdate{mask: pm, fn: uVar})
    } else {
        *walks = append(*walks, applyAct)
    }
    return
}
```

### 4.4 `internal/construct/runtime/runtime.js`
Add `$formAct(el, fn)` near `$trEnter` / `$trExit` (L274–288):
```js
const _formStatusIdle = { pending: false, data: null, method: null, action: null };
export function $formAct(el, fn) {
  if (!el) return;
  if (typeof fn !== "function") {
    if (fn == null || fn === false) el.removeAttribute("action");
    else el.setAttribute("action", String(fn));
    el.$$submit = null;
    return;
  }
  el.$$submit = (e) => {
    e.preventDefault();
    const fd = typeof FormData !== "undefined" ? new FormData(el, e.submitter || undefined) : null;
    const method = (el.getAttribute("method") || "get").toLowerCase();
    // Notify FormStatusCtx cell attached to this form (if any)
    const setStatus = el.__nnSetFormStatus;
    if (setStatus) setStatus({ pending: true, data: fd, method, action: fn });
    $trEnter();
    let res;
    try {
      res = fn(fd);
    } catch (err) {
      if (setStatus) setStatus(_formStatusIdle);
      $trExit();
      throw err;
    }
    if (res && typeof res.then === "function") {
      res.finally(() => {
        if (setStatus) setStatus(_formStatusIdle);
        $trExit();
      });
    } else {
      if (setStatus) setStatus(_formStatusIdle);
      $trExit();
    }
  };
}
```
> **Note:** Wire `useFormStatus()` in `react_compat.js` / compiled `$cx` to subscribe to the nearest ancestor `<form>`'s status cell (or reuse a shared `$FormStatusCtx` pushed onto the form element).

### 4.5 `internal/construct/construct.go`
In `declare module "@native-next/runtime"` (near L654–656):
```ts
export function $formAct(el: any, fn: any): void;
```

### 4.6 `internal/construct/runtime/react_compat.js`
Update `useActionState` (L1597–1611) to maintain refs for `state`, `queue`, and `running`, return a stable `formAction`, process FIFO sequentially, and wrap drains in `$trEnter()` / `$trExit()`:
```js
export function useActionState(action, initialState) {
  const [state, setState] = useState(initialState);
  const [isPending, setPending] = useState(false);
  const stateRef = useRef(initialState);
  const actionRef = useRef(action);
  actionRef.current = action;
  const queueRef = useRef([]);
  const busyRef = useRef(false);
  const formAction = useCallback((payload) => {
    queueRef.current.push(payload);
    if (busyRef.current) return;
    busyRef.current = true;
    setPending(true);
    $trEnter();
    (async () => {
      try {
        while (queueRef.current.length > 0) {
          const p = queueRef.current.shift();
          const next = await actionRef.current(stateRef.current, p);
          stateRef.current = next;
          setState(next);
        }
      } finally {
        queueRef.current.length = 0;
        busyRef.current = false;
        setPending(false);
        $trExit();
      }
    })();
  }, []);
  return [state, formAction, isPending];
}
```

### 4.7 `internal/construct/runtime/rsc_server.js`
- **No edit needed.**

---

## 5. Parity Test Cases for `tests/hook-lab`

1. **Sequential FIFO Ordering (No Races):**
   - Trigger `formAction(1); formAction(2);` synchronously where payload `1` resolves slower (e.g. `40ms`) than payload `2` (`5ms`), and `action(prev, p) = [...prev, p]`.
   - **Assert:** Final `state` is `[1, 2]` (never `[2]`, never `[2, 1]`), and `isPending` stays `true` until payload `2` completes, then flips `false` once.
2. **Async Action + `isPending` + `useOptimistic` Auto-Revert:**
   - Combine `useActionState(asyncAction, initial)` with `useOptimistic(state, reducer)`.
   - Trigger an action that calls `addOptimistic(temp)` and then rejects/returns unchanged state.
   - **Assert:** Optimistic value renders immediately, `isPending === true` during flight, and when `formAction` settles `$trExit()` triggers revert back to `state` and `isPending === false`.
3. **`<form action={formAction}>` + `FormData` + `useFormStatus()`:**
   - Render `<form action={formAction}><input name="q" defaultValue="hello" /><SubmitBtn /></form>` where `SubmitBtn` calls `useFormStatus()`.
   - Submit the form.
   - **Assert:** No full-page navigation occurs (`preventDefault`), `action(prev, formData)` receives `formData.get("q") === "hello"`, `SubmitBtn` observes `{ pending: true, method: "get", data: FormData }` during flight, and resets to `{ pending: false, data: null, method: null, action: null }` on settle.
4. **Post-Unmount Safety & Stable `formAction` Identity:**
   - Capture `formAction` reference across two state updates and assert `Object.is(prevRef, nextRef) === true`.
   - Unmount component while an async `action` is in flight; resolve the promise afterward.
   - **Assert:** No state writes, no `_fl` queued, no unhandled errors.
