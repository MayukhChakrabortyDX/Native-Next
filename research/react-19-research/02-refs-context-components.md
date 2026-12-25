# 02 — React 19 Refs, Context & Components: Spec vs. Native Next (`ncc`)

---

## 1. `ref` as a Regular Prop *(React 19)*
- **Official Spec:** Function components receive `ref` directly in `props.ref` without needing `React.forwardRef`. `forwardRef` is deprecated in React 19.
- **`ncc` Implementation:**
  - **Compat (`react_compat.js`):** Passes `ref` inside `callProps` to function components; also supports `forwardRef` (`__nnForwardRef`).
  - **AOT (`compiler.go`):** Destructured `{ ref, ...props }` works via `$p.ref`.
- **Status:** **Parity.**

---

## 2. Ref Cleanup Functions *(React 19)*
- **Official Spec:**
  ```tsx
  <div ref={(node) => {
    const obs = new ResizeObserver(...);
    obs.observe(node);
    return () => obs.disconnect(); // <-- called on unmount or when ref changes!
  }} />
  ```
  - When a ref callback returns a function, React stores it and calls that cleanup function instead of calling `ref(null)` when the element unmounts or when the ref callback changes.
  - If a ref callback does NOT return a function, React calls `ref(null)` on unmount (legacy behavior).
- **`ncc` Implementation:**
  - **AOT (`jsx.go`):** Calls `ref(el)` on mount, never captures return value, never cleans up on `$d($)`!
  - **Compat (`react_compat.js:214` `_attachRefs` & `_disposeNodes`):** Calls `r(node)` on mount, never stores return value (`node.__nnRefCleanup`), never invokes cleanup or `r(null)` on unmount!
- **Gaps:** **Missing** in both AOT and Compat.
- **Fix Plan:**
  - Helper `_applyRef(node, ref)` in `runtime.js` & `react_compat.js`:
    - If `node.__nnRefCleanup` exists, call it first and clear it.
    - If `typeof ref === "function"`: `const cl = ref(node); if (typeof cl === "function") node.__nnRefCleanup = cl; else node.__nnRefCleanup = () => ref(null);`
    - If `ref && typeof ref === "object"`: `ref.current = node; node.__nnRefCleanup = () => { if (ref.current === node) ref.current = null; };`
  - Invoke `node.__nnRefCleanup()` recursively in `_disposeNodes` (Compat) and `$.c.push(...)` (AOT).

---

## 3. `<Context value={v}>` Without `.Provider` *(React 19)*
- **Official Spec:** `<ThemeContext value="dark">` is equivalent to `<ThemeContext.Provider value="dark">`.
- **`ncc` Implementation (`react_compat.js:952`):** `createContext` returns a callable function `ctx(props) { return ctx.Provider(props); }` with `ctx._isContextProvider = true`.
- **Status:** **Full parity** (verified).

---

## 4. `<Suspense fallback={...}>`
- **Official Spec:**
  - Catches any Promise thrown by descendants (`use(promise)` or `React.lazy`).
  - Displays `fallback` while suspended; swaps to resolved children when all promises settle.
  - Preserves sibling state and integrates with SSR streaming (`renderRSCRoute`) and Stylesheet `precedence`.
- **`ncc` Implementation:**
  - **Compat (`react_compat.js`):** Catches thrown thenables during `Suspense` render and swaps on `.then()`.
  - **SSR (`rsc_server.js`):** Streams `<script>window.__nn.resolve(id, val)</script>` for pending promises.
- **Gaps:**
  - If a descendant Pure AOT component wraps a Compat component that throws a Promise, ensure the Promise bubbles cleanly to the enclosing `<Suspense>` boundary.
  - Stylesheet-gated Suspense (holding reveal until `<link rel="stylesheet" precedence="...">` loads) is not implemented yet.

---

## 5. `<Activity mode="visible" | "hidden">` *(React 19.2)*
- **Official Spec:**
  - `<Activity mode={isShowing ? "visible" : "hidden"}>{children}</Activity>`
  - When `mode === "hidden"`:
    - Hides all child DOM elements with `display: none !important` (restoring their original `style.display` when shown again).
    - **Unmounts all child Effects** (`useEffect` / `useLayoutEffect` cleanups run, subscriptions disconnect).
    - **Preserves all component state** (both `$T` state frames and `react_compat` `inst.hooks`, plus DOM input values & scroll positions).
    - Defers state updates inside hidden trees until idle / when made visible.
  - When `mode === "visible"`:
    - Restores `style.display`, re-mounts effects, and flushes any deferred updates.
- **`ncc` Implementation:** **Missing** (not exported).
- **Fix Plan (Clean Fit for Zero-VDOM):**
  - Export `Activity` from `react_compat.js` & `rsc_server.js`.
  - Keep child `inst` tree mounted in the DOM (preserving all hooks & DOM inputs!), toggle `el.style.setProperty("display", "none", "important")` (saving prior inline display on `el.__nnPrevDisplay`) when `mode === "hidden"`, run effect cleanups recursively on `inst._children`, and re-run effects when transitioning `hidden -> visible`!

---

## 6. `<ViewTransition>` & `addTransitionType` *(React 19.2 / Canary)*
- **Official Spec:** Wraps DOM updates triggered inside a Transition with the browser's `document.startViewTransition()` API, applying `view-transition-name` and transition types (`addTransitionType("slide-left")`).
- **`ncc` Implementation (`react_compat.js:1308`):** Pass-through stub (`return props ? props.children : null`).
- **Fix Plan:** When `typeof document !== "undefined" && typeof document.startViewTransition === "function"` and an update runs inside `startTransition`, wrap the DOM commit in `document.startViewTransition()`.

---

## 7. Class Components (`Component`, `PureComponent`, `ErrorBoundary`)
- **Official Spec:**
  - `constructor(props, context)`, `static contextType`, `static defaultProps`, `static getDerivedStateFromProps(props, state)`
  - `shouldComponentUpdate(nextProps, nextState)` (`PureComponent` does shallow comparison of props & state)
  - `getSnapshotBeforeUpdate(prevProps, prevState)` → passed as 3rd arg to `componentDidUpdate(prevProps, prevState, snapshot)`
  - `componentDidMount`, `componentDidUpdate`, `componentWillUnmount`
  - Error Boundaries: `static getDerivedStateFromError(error)` and `componentDidCatch(error, errorInfo)` catching errors in **any descendant** (render, lifecycle, or constructor).
- **`ncc` Implementation (`react_compat.js:595`, `747`, `1174`):**
  - Supports `static contextType`, `setState(partial, cb)`, `forceUpdate(cb)`, `componentDidMount`, `componentDidUpdate`, `componentWillUnmount`, and inline `getDerivedStateFromError` / `componentDidCatch`.
- **Gaps:**
  - Missing `getDerivedStateFromProps(nextProps, prevState)` before render.
  - Missing `shouldComponentUpdate` & `PureComponent` shallow-equal bailout.
  - Missing `getSnapshotBeforeUpdate` before DOM morph.
  - Error boundary only catches synchronous errors during its own `renderWithBoundary()` — errors thrown inside async/microtask child re-renders (`_scheduleRerender`) don't bubble up to an ancestor ErrorBoundary.

---

## 8. `captureOwnerStack()` *(React 19.1)*
- **Official Spec:** Returns a formatted string of the JSX owner component stack during dev renders (or `null` outside render / in production).
- **`ncc` Implementation:** **Missing** (not exported).
- **Fix Plan:** Export `captureOwnerStack()` from `react_compat.js`: walk `_renderOwner` parent chain (`inst._parentOwner`) to format `    at ComponentName` lines.

---

## 9. `memo`, `forwardRef`, `lazy`, `cloneElement`, `Children`, `isValidElement`, `StrictMode`, `Profiler`
- **`memo`, `forwardRef`, `lazy`, `cloneElement`, `Children`, `isValidElement`:** Implemented in `react_compat.js` with solid parity (Radix UI `Slot` + `cloneElement` deferred refs verified).
- **`Profiler`:** Currently a pass-through; can optionally call `onRender(id, phase, actualDuration, baseDuration, startTime, commitTime)` using `performance.now()`.
