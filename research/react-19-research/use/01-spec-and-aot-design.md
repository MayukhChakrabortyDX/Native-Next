# React 19 `use(Context | Promise)` — Spec & Safe AOT Design

## 1. Official React 19 `use(resource)` Spec

`use(resource)` reads the value of a Context or Promise (thenable). Unlike standard React hooks, `use` **may be called inside conditionals, loops, and after early returns** (though still only inside a Component or Hook).

| Resource type | Expected React 19 behavior |
|---|---|
| **Context** (`createContext(...)`) | Identical to `useContext(Context)`: reads the nearest enclosing Provider value (or default value), subscribes the component to updates, and may be called conditionally. |
| **Promise / Thenable** (`typeof resource.then === "function"`) | If pending: marks & tracks the promise and **suspends** by throwing it to the nearest `<Suspense fallback={...}>`. While tracking, caches `status: "fulfilled" \| "rejected"` with `value` or `reason` on the promise object so re-renders read synchronously without re-suspending. On rejection: **throws `reason`** to the nearest ErrorBoundary (never swallowed by `<Suspense>`). |
| **Pre-settled Promise** | If `status === "fulfilled"`, returns `value` synchronously. If `status === "rejected"`, throws `reason` synchronously. |
| **RSC streaming** | Server-created promises passed across `"use client"` boundaries are hydrated with settled metadata and consumed via `use(promise)` on the client. |

---

## 2. Current Handling in Native Next

| File | Current Behavior |
|---|---|
| `scripts/tsshim.go.tmpl` | `isSupportedHook` (L1154) omits `"use"`. `FindTopLevelHooks` (L1255) only allows object destructuring for `useContext`, `useMemo`, `useSyncExternalStore`. `IsPureAOTComponent` (L2333–L2358) omits `"use"` from `builtInAOTHooks` and explicitly treats `name == "use"` as a hook (L2354), forcing **every** component calling `use(...)` into the **Compat** path (`react_compat.js`). |
| `internal/transform/compiler/compiler.go` | No `case "use":` in slot counting (L404), slot registration (L646), or codegen (L1155). Only `useContext` and `useSyncExternalStore` lower to `$cx(ctx, cb)`. Comment at L154 still says `use(promise)` is non-pure. |
| `internal/construct/runtime/runtime.js` | No `use` export. Has `$cx(ctx, onChange)` (L257–L264), `pushCtx`/`popCtx`/`snapCtx`/`runCtx` (L959–L1030), and a Suspense retry loop inside `hydrateIslands` (L1306–L1340) that catches thrown thenables, awaits them (ignoring rejection so the next attempt surfaces the error), and retries up to 32 times. |
| `internal/construct/runtime/react_compat.js` | Exports `use(resource)` (L1144–L1166) and `Suspense(props)` (L1475–L1527). Uses `_nnTracked` / `_nnStatus` / `_nnValue` / `_nnReason` on the promise object. Also has inline class ErrorBoundary support in `createElement` (L826–L841). |
| `internal/construct/runtime/rsc_server.js` | Exports `use(resource)` (L90–L93): checks `typeof resource.then === "function"` first (returns the promise as-is for `renderNode` to await), then `"_value" in resource`. `STREAM_BOOTSTRAP` (L499) pre-populates `_nnTracked`, `_nnStatus`, `_nnValue`, `_nnReason` on streamed promises. |

---

## 3. Audit of `react_compat.js` Bugs

Inspecting `use(resource)` (L1144–L1166) and `Suspense(props)` (L1475–L1527) reveals **4 concrete bugs / spec gaps**:

### Bug 1 — `Suspense` swallows rejected Promises instead of propagating to ErrorBoundary
In `Suspense` (L1519–L1521):
```js
(err) => {
  console.error("[native-next] Suspense promise rejected:", err);
},
```
When a promise passed to `use(promise)` rejects while `<Suspense>` is showing its fallback:
- `use()` records `_nnStatus = "rejected"; _nnReason = err`.
- `Suspense`'s `promise.then(onFulfilled, onRejected)` fires `onRejected`, logs to console, and **stops**.
- The fallback stays stuck on screen forever and the nearest ErrorBoundary never catches `reason`.
- Even `hydrateIslands` in `runtime.js` (L1331–L1336) handles this better: on rejection it re-runs `tryRender()` so `use()` throws `reason` synchronously.

### Bug 2 — `Suspense` swallows synchronous errors thrown on resume
In `Suspense` (L1510–L1515):
```js
} catch (nextThrown) {
  if (nextThrown && typeof nextThrown.then === "function") {
    resume(nextThrown);
  } else {
    console.error("[native-next] Suspense resume error:", nextThrown);
  }
}
```
If `tryRender()` throws a non-thenable error during resume (e.g. a chained rejected `use(p2)` or render exception), it is logged and swallowed instead of bubbling to an enclosing ErrorBoundary.

**Fix direction for Bugs 1 & 2:** When `promise` rejects (or `tryRender()` throws a non-thenable), `Suspense` must remove `fallbackNodes` and forward the error to the nearest active ErrorBoundary handler (or re-throw / surface via a lightweight boundary stack registered during `renderWithBoundary` in `react_compat.js` L826–L841, since async `.then()` callbacks run outside the synchronous `try/catch` stack).

### Bug 3 — Context check runs before thenable check (`"_value" in resource`)
In `react_compat.js` L1145–L1149:
```js
if (resource && (typeof resource === "object" || typeof resource === "function") && "_value" in resource) {
  _subscribeContext(resource);
  return resource._value;
}
if (resource && typeof resource.then === "function") {
```
Unlike `rsc_server.js` (which checks `typeof resource.then === "function"` first), `react_compat.js` checks `"_value" in resource` first. Any custom thenable or Promise polyfill that exposes a `_value` property will be **misclassified as a Context** and return `resource._value` instead of suspending/unwrapping.

**Fix:** Check `typeof resource.then === "function"` first (or check `resource._isContextProvider` / `"_value" in resource && typeof resource.then !== "function"`).

### Bug 4 — Only checks `_nnStatus`/`_nnValue`/`_nnReason`, ignoring React-standard `status`/`value`/`reason`
`react_compat.js` only reads/writes `_nnStatus`, `_nnValue`, `_nnReason`. If user code, a library, or a parity test provides a pre-settled React 19 Usable (`promise.status = "fulfilled"; promise.value = x;`), `use(promise)` ignores it and suspends for an unnecessary microtask.

**Fix:** Check React-standard `status`/`value`/`reason` alongside `_nnStatus`/`_nnValue`/`_nnReason`, and keep writing `_nn*` so `rsc_server.js`'s `STREAM_BOOTSTRAP` stays 100% compatible (or have `use()` read `resource._nnStatus || resource.status`, and write both `_nn*` and standard fields when tracking).

*(Minor note: `use(resource)` also silently returns non-context, non-thenable values instead of throwing like React 19; acceptable to keep or guard later.)*

---

## 4. Safe AOT Design Analysis

### Question: Route `use(resource)` in Pure AOT via a runtime check, OR keep `use(Promise)` in Compat and allow top-level `use(Ctx)` in Pure AOT?

| Option | Safety against Promise/Context misclassification | Complexity & Risk | Verdict |
|---|---|---|---|
| **A. Heuristic AOT (`use(Ctx)` lowered to `$cx` based on name or AST guess)** | **Unsafe.** Without full TS type info, `use(ThemeContext)` and `use(userPromise)` are syntactically identical. A wrong guess calls `$cx(promise, cb)`, returns `undefined`, and silently breaks Suspense. | Medium | **Reject** |
| **B. Pure AOT with runtime check (`$use(res, cb)`)** | Safe on classification, **but** if `res` is a Promise, throwing during a setup-once `$T` bitmask component leaves partial subscriptions/DOM nodes uncleaned and cannot replay conditional `use()` branches. | High (needs retry boundary + cleanup rollback in `runtime.js`) | **Reject** |
| **C. Keep ALL `use(resource)` in Compat (current compiler boundary)** | **100% safe.** `use()` already routes to `react_compat.js`, where both Context subscriptions (`_subscribeContext`) and Promise suspension (`throw resource`) work cleanly, including conditional calls (`if (flag) use(Ctx)`). | Minimal (0 compiler/tsshim changes; targeted fixes in `react_compat.js` only) | **Recommended** |

**Recommendation:** Keep `IsPureAOTComponent` returning `false` for `use(...)` (do **not** add `"use"` to `tsshim.go.tmpl` or `compiler.go`). Only fix the runtime bugs in `react_compat.js` so `use(Context)`, `use(Promise)`, `<Suspense>`, and `<ErrorBoundary>` reach full React 19 parity with zero misclassification risk.

*(Optional future enhancement: if benchmarks ever show hot components using top-level `use(Ctx)`, lower it to `$cx` **only** when the Go compiler statically proves the argument identifier is a `createContext(...)` declaration in the same module — never by naming heuristic.)*

---

## 5. Exact Minimal Edits Needed

Only **`internal/construct/runtime/react_compat.js`** needs edits (no changes to `tsshim.go.tmpl`, `compiler.go`, `runtime.js`, or `rsc_server.js`):

1. **`use(resource)` (`react_compat.js` L1144–L1166)**
   - Check `typeof resource.then === "function"` **before** `"_value" in resource` (or check `resource._isContextProvider && "_value" in resource`).
   - Read settled state from either `_nnStatus` or React-standard `status` (`value`/`reason` fallback).
   - On `.then(onFulfill, onReject)`, set both `_nnStatus`/`_nnValue`/`_nnReason` and standard `status`/`value`/`reason` (if writable).
   - Note: keep `_nn*` compatibility with `STREAM_BOOTSTRAP` in `rsc_server.js` (L499).

2. **`ErrorBoundary` active stack (`react_compat.js` L826–L841)**
   - Maintain a module-level `_errorBoundaryStack` (or attach nearest boundary handler to `snapCtx()` / `inst` context snapshot) for class components implementing `getDerivedStateFromError` / `componentDidCatch`.
   - Expose a small internal helper `_reportBoundaryError(err, boundary)` so async `Suspense` rejections and resume errors invoke the nearest boundary's `getDerivedStateFromError` + `componentDidCatch` and re-render its fallback cleanly instead of only logging to `console.error`.

3. **`Suspense(props)` (`react_compat.js` L1475–L1527)**
   - Capture the nearest ErrorBoundary handler (from the active boundary stack) when `Suspense` catches a thrown promise.
   - In `promise.then(onFulfilled, onRejected)`:
     - On `onRejected(err)`: remove `fallbackNodes`, remove `anchor` (or replace with boundary output), and pass `err` to the captured ErrorBoundary handler (re-throw / log only if no ErrorBoundary exists).
     - On `onFulfilled` resume `catch (nextThrown)`: if `nextThrown` is not a thenable, remove `fallbackNodes` and forward `nextThrown` to the captured ErrorBoundary handler instead of swallowing it.

---

## 6. Three Parity Test Cases for `tests/hook-lab`

1. **Conditional `use(Context)` + reactive Provider updates**
   - A component conditionally calls `const theme = enabled ? use(ThemeContext) : "none";` and toggles both `enabled` (false -> true -> false) and `ThemeContext.Provider` value (`"light"` -> `"dark"`).
   - Assert: renders `"none"` when disabled, `"light"` when enabled, updates live to `"dark"` when Provider changes, and matches React 19 output with zero hook-order errors.

2. **`use(Promise)` pending -> `<Suspense>` fallback -> fulfilled (cached synchronous re-read)**
   - Pass a deferred Promise into a child wrapped in `<Suspense fallback={<span data-testid="fb">Loading...</span>}>`.
   - Assert: immediately shows `Loading...`, then after resolving the promise replaces fallback with the resolved value, and toggling an unrelated parent state re-renders the child **synchronously without flashing the fallback again** (proving fulfilled value caching).

3. **`use(Promise)` rejection -> `<ErrorBoundary>` catches `reason`**
   - Wrap `<Suspense fallback={<span>Loading...</span>}>` inside a class `ErrorBoundary` (`getDerivedStateFromError` + `componentDidCatch`) and pass a Promise that rejects with `new Error("boom")`.
   - Assert: initially shows `Loading...`, then once rejected **removes** the Suspense fallback and renders the ErrorBoundary fallback displaying `"boom"` (proving rejection propagation works and is not swallowed by `Suspense`).
