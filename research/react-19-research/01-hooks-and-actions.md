# 01 — React 19 Hooks & Actions: Spec vs. Native Next (`ncc`)

---

## 1. `useState(initialState)`
- **Official Spec:** Accepts a value or lazy initializer `() => init`. Setter accepts next value or updater `prev => next`. Uses `Object.is` bailout. Multiple updates in the same event batch into one render.
- **React Mechanism:** Fiber hook linked-list node (`memoizedState`, `queue`).
- **`ncc` Implementation:**
  - **AOT (`compiler.go:451`):** `$.v[i] = init; const set = (_n) => $s($, i, _n);` — `$s` uses `Object.is` bailout and runs subscribers synchronously (or batched via `batch()`).
  - **Compat (`react_compat.js:1058`):** `inst.hooks[idx]` with `Object.is` bailout + microtask `_scheduleRerender(inst)`.
- **Gaps:**
  - Minor: In AOT, calling two `setA(1); setB(2);` sequentially outside `batch()` notifies watchers twice (once per `$s`), whereas React 19 batches all state updates in an event/microtask automatically. Wrapping delegated event dispatch in `batch()` in `runtime.js` would give automatic React 19 event batching for free.

---

## 2. `useReducer(reducer, initialArg, init?)`
- **Official Spec:** Optional 3rd parameter `init(initialArg)` computes the initial state lazily on mount. `dispatch` has a stable identity across renders.
- **`ncc` Implementation:**
  - **AOT (`compiler.go:478`):** `$.v[i] = init; const dispatch = (_a) => $s($, i, reducer($g($, i), _a));`
  - **Compat (`react_compat.js:1081`):** Supports all 3 args (`typeof initArg === "function" ? initArg(init) : init`).
- **Gaps:**
  - **AOT ignores 3rd `init` argument** (`len(h.Args) >= 3` is ignored in `compiler.go:478`).
  - **Fix:** If `len(h.Args) >= 3`, emit `(%s)(%s)` as the initializer.

---

## 3. `useEffect(setup, dependencies?)`
- **Official Spec:** Runs asynchronously *after* paint/commit. Cleanup runs before the next effect re-run and on unmount. If `dependencies` is omitted, runs after every render; if `[]`, runs once on mount; if `[a, b]`, runs whenever `Object.is(prev, next)` is false for any dep.
- **`ncc` Implementation:**
  - **AOT (`compiler.go:571`):** Scheduled via `queueMicrotask(() => { if (!$._disposed) { $e($, [slots], ...); } })`.
  - **Compat (`react_compat.js:1158`):** Pushed to `_passiveEffectQueue` and flushed in microtask after `_layoutEffectQueue`.
- **Gaps:**
  - **AOT `useEffect(fn, [prop])` bug (`compiler.go:580`):** `subDeps` ONLY checks `if _, isSig := lctx.signals[name]; isSig`. If `dependencies` lists a **prop** or **derived memo** (e.g., `useEffect(() => { ... }, [userId])`), `subDeps` is empty and the effect **never re-runs when the prop changes**!
  - **Fix:** When a dep is a prop or memo, emit `$w($, () => { /* read prop/memo */ ... })` with cleanup tracking so prop-dependent effects re-run reactively.

---

## 4. `useLayoutEffect` & `useInsertionEffect`
- **Official Spec:**
  - `useInsertionEffect`: Fires *before* DOM mutations (for CSS-in-JS `<style>` injection). Cannot read refs or schedule state updates safely.
  - `useLayoutEffect`: Fires *synchronously* after DOM mutations, *before* browser paint.
- **`ncc` Implementation:**
  - **Compat (`react_compat.js:181-205`, `1162`, `1270`):** Two-phase queue (`_layoutEffectQueue` before `_passiveEffectQueue`), flushed in a `queueMicrotask`. `useInsertionEffect` is aliased to `useLayoutEffect`.
  - **AOT:** Components using `useLayoutEffect` bail out to Compat (`IsPureAOTComponent` returns `false`).
- **Gaps:**
  - `useInsertionEffect` is not a separate pre-layout queue before `useLayoutEffect`.
  - Adding a 3rd `_insertionEffectQueue` flushed before `_layoutEffectQueue` is a 10-line fix.

---

## 5. `useEffectEvent(callback)` *(React 19.2)*
- **Official Spec:** Extracts non-reactive logic from Effects. Returns a function whose identity is NOT a reactive dependency of `useEffect`, yet always sees the latest props/state when called. Must only be called inside Effects (not during render).
- **React Mechanism:** Stores latest `callback` in a mutable slot updated during commit; returns a stable wrapper function that invokes `ref.current(...args)`.
- **`ncc` Implementation:**
  - **Compat (`react_compat.js:1266`):** `export function useEffectEvent(fn) { return fn; }` — **stub!** Returns a new closure every render.
  - **AOT:** Bails out to Compat.
- **Gaps:**
  - Calling `useEffectEvent(fn)` in Compat returns a fresh `fn` each render instead of a stable wrapper delegating to `h.fn`.
  - **Fix:** Store `const h = { fn, call: (...a) => h.fn(...a) }` in `inst.hooks[idx]`; on re-render update `h.fn = fn` and return `h.call`.

---

## 6. `useId()`
- **Official Spec:** Returns a unique string ID per mounted component instance that is stable across SSR and client hydration (e.g. `:r0:`, `:r1:` / `«r0»` in React 19.1+).
- **`ncc` Implementation:**
  - **AOT (`compiler.go:493`):** Emits a **compile-time constant** `const id = ":nn1:";`!
  - **Compat (`react_compat.js:1110`):** Uses a runtime counter `":nn" + (++_idCounter) + ":"` stored in `inst.hooks[idx]`.
- **Gaps:**
  - **BUG in AOT (`compiler.go:493`):** Two mounted instances of the same AOT component (`<Field /><Field />`) receive the **exact same DOM `id`** (`":nn1:"`), breaking `<label htmlFor={id}>` and ARIA `aria-describedby`!
  - **Fix:** Emit `const id = $uid();` (runtime monotonic counter in `runtime.js`, or frame ID `":nn" + $.id + "_" + idx + ":"`).

---

## 7. `useOptimistic(passthrough, updateFn?)` *(React 19)*
- **Official Spec:**
  - `const [optimisticState, addOptimistic] = useOptimistic(state, updateFn?)`
  - Returns `state` whenever no async Action/Transition is in flight.
  - While an async transition is pending, `addOptimistic(optimisticValue)` immediately computes `updateFn ? updateFn(current, optimisticValue) : optimisticValue`.
  - When the transition settles (resolves OR rejects) or `passthrough` updates, `optimisticState` **automatically reverts/syncs back to `passthrough`**.
- **`ncc` Implementation:**
  - **AOT (`compiler.go:501`):** Ignores `updateFn` (2nd arg) completely; never syncs back to `base` when `base` changes!
  - **Compat (`react_compat.js:1453`):** Implemented as `useState(passthrough)` — **never resets to `passthrough`** when `passthrough` changes or when the action finishes!
- **Gaps:**
  - Missing `updateFn` support in AOT.
  - Missing automatic rollback to `passthrough` on render/transition completion in both AOT and Compat.
  - **Fix:** In Compat, track `h.base = passthrough`; whenever `!Object.is(h.base, passthrough)` or the enclosing transition finishes, reset `h.val = passthrough`. In AOT, pass `updateFn` and watch `base` via `$w`.

---

## 8. `useActionState(action, initialState, permalink?)` *(React 19)*
- **Official Spec:**
  - `const [state, formAction, isPending] = useActionState(fn, initialState, permalink?)`
  - `fn(previousState, payload)` can be async.
  - Sequential invocations of `formAction` are **queued in FIFO order** (each receives the resolved state of the previous call).
  - Sets `isPending = true` while any queued action is running, `false` when the queue drains.
  - Integrates with `<form action={formAction}>` (populates `useFormStatus()` and triggers automatic uncontrolled form reset on success).
- **`ncc` Implementation:**
  - **AOT (`compiler.go:517`):** Runs `await actionFn($g($, idx), _arg)` with `isPending` slot.
  - **Compat (`react_compat.js:1430`):** Runs `await action(state, payload)` with `isPending`.
- **Gaps:**
  - No FIFO serialization queue when `formAction` is dispatched multiple times concurrently.
  - `permalink` 3rd arg ignored.
  - Not integrated with `FormStatusContext` or automatic form reset.

---

## 9. `useFormStatus()` & `requestFormReset(form)` *(React 19 `react-dom`)*
- **Official Spec:**
  - `useFormStatus()` returns `{ pending, data, method, action }` for the **nearest ancestor `<form>`** (never a `<form>` rendered in the same component).
  - When `<form action={fn}>` or `<button formAction={fn}>` completes successfully, React automatically calls `form.reset()` on uncontrolled inputs.
  - `requestFormReset(form)` lets `onSubmit` + `startTransition` opt into the same automatic reset.
- **`ncc` Implementation:**
  - `useFormStatus` is exported from `react_compat.js`, but `<form action={fn}>` in AOT (`jsx.go`) and `react_compat.js` does not consistently push a reactive `FormStatusContext` with `{ pending, data, method, action }` or auto-reset the form on completion.
  - `requestFormReset` is **missing** from `react_compat.js`.
- **Gaps:**
  - Wire `<form action={fn}>` + `<button formAction={fn}>` in both AOT and Compat to intercept `submit`, construct `FormData`, push `{ pending: true, data, method, action }`, await `fn(formData)`, auto-reset uncontrolled fields on success, and reset status to `{ pending: false, data: null, method: null, action: null }`.
  - Export `requestFormReset(form)` from `react_compat.js`.

---

## 10. `use(resource)` *(React 19)*
- **Official Spec:**
  - Can be called conditionally (`if`, loops, after early returns).
  - `use(Context)`: reads nearest Context value with reactive subscription.
  - `use(Promise)`: suspends nearest `<Suspense>` boundary until settled; rejects to nearest ErrorBoundary if rejected; re-renders with resolved value when fulfilled.
- **`ncc` Implementation (`react_compat.js:1031`):**
  - Handles both Context and Promise (tracks `_nnStatus`, `_nnValue`, `_nnReason`, throws pending promise).
- **Gaps:**
  - When a `use(promise)` rejects, verify it propagates cleanly to the nearest `<ErrorBoundary>` rather than an uncaught rejection.
  - Ensure `Suspense` re-evaluates cleanly when `use(promise)` resolves after initial render.

---

## 11. `useDeferredValue(value, initialValue?)` & `useTransition()` / `startTransition()`
- **Official Spec:**
  - `useDeferredValue(value, initialValue?)`: On initial render, if `initialValue` is provided, renders `initialValue` immediately and schedules a background re-render with `value`. On subsequent updates, keeps showing the previous value while scheduling a low-priority update to `value`.
  - `useTransition()`: `[isPending, startTransition]`. Supports **async** callbacks in React 19 (`startTransition(async () => { await ... })`), keeping `isPending = true` until the returned Promise settles!
- **`ncc` Implementation:**
  - `useDeferredValue` (`react_compat.js:1272`): `return value;` (ignores `initialValue`, no deferral).
  - `useTransition` / `startTransition`: Needs async transition Promise tracking so `isPending` stays `true` across `await` inside `startTransition(async () => ...)`.

---

## 12. `useImperativeHandle(ref, createHandle, deps?)`
- **Official Spec:** Customizes the ref value exposed to parent components. Re-runs only when `deps` change (or every render if omitted). Resets `ref.current = null` (or calls callback ref with `null`) on unmount.
- **`ncc` Implementation (`react_compat.js:1278`):** Runs synchronously every render, ignores `deps`, no unmount cleanup.
- **Fix:** Store `deps` in `inst.hooks[idx]` and register unmount cleanup `() => { if (typeof ref === "function") ref(null); else if (ref) ref.current = null; }`.

---

## 13. `useContext`, `useRef`, `useMemo`, `useCallback`, `useSyncExternalStore`, `useDebugValue`
- **Status:** **Full parity** in `react_compat.js` (with O(1) copy-on-write `snapCtx()` and WeakMap per-owner subscriptions). Verified against Zustand, Radix UI, TanStack Table, and Recharts v3.
