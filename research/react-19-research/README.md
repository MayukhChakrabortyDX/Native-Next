# React 19.0–19.2 Official Spec vs. Native Next (`ncc`) Research

This directory contains a complete, spec-level audit of **React 19.0, 19.1, and 19.2** against Native Next's compiler (`internal/transform/compiler`) and zero-VDOM runtimes (`internal/construct/runtime/{runtime,react_compat,rsc_server}.js`).

Each document specifies:
1. **Official React 19 Spec & Behavior** (from `react.dev`).
2. **How React 19 Implements It Internally** (Fiber / Scheduler / Flight / DOM).
3. **Current `ncc` Implementation** (with exact file & line references).
4. **Exact Behavioral Gaps** and **How to Implement It in Native Next** (AOT `$T` vs. `react_compat.js` vs. `rsc_server.js`).

---

## Documents in This Research Suite

| File | Scope |
|---|---|
| [01-hooks-and-actions.md](./01-hooks-and-actions.md) | All 19 React Hooks + Actions, `use()`, `useActionState`, `useOptimistic`, `useFormStatus`, `useEffectEvent`, `useDeferredValue`, `requestFormReset` |
| [02-refs-context-components.md](./02-refs-context-components.md) | `ref` as prop, Ref Cleanup Functions, `<Context>`, `<Suspense>`, `<Activity>`, `<ViewTransition>`, Class Components, Error Boundaries, `captureOwnerStack` |
| [03-dom-forms-metadata-assets.md](./03-dom-forms-metadata-assets.md) | `<form action>` & `formAction`, Document Metadata hoisting, Stylesheet `precedence`, Async `<script>` dedup, Resource Preloading APIs, Custom Elements, Portals, `flushSync` |
| [04-rsc-server-and-caching.md](./04-rsc-server-and-caching.md) | `'use client'` / `'use server'` (incl. bound closures), `cache()` per-request memoization, `cacheSignal()`, `renderToReadableStream`, `react-dom/static` (`prerender`) |

---

## Prioritized Feature-by-Feature Attack Plan

We will attack React 19 parity in **5 concrete waves**, ordered by real-world impact, spec correctness, and zero-bloat fit with Native Next's Flat State Tree (`$T`):

### Wave 1 — High-Impact Core Correctness (Quick, High-ROI Wins)
1. **Ref Cleanup Functions (`ref={(el) => () => cleanup()}`)** — Both AOT (`jsx.go`) and `react_compat.js` (`_attachRefs`, `_morphNode`, `_disposeNodes`).
2. **`useId()` Per-Instance Uniqueness** — Fix `compiler.go:493` emitting a static compile-time `":nn1:"` shared across sibling instances.
3. **`useEffectEvent` Stable Identity** — Return a stable closure backed by a mutable ref in `react_compat.js` (and AOT lowering) so Effects don't re-synchronize when non-reactive reads change.
4. **`useReducer` 3rd `init` Arg + `useImperativeHandle` Deps & Cleanup** — Fix missing 3rd arg in `compiler.go:478` and dep-tracking + unmount cleanup in `react_compat.js:1278`.
5. **`useEffect` Prop-Dependency Tracking in AOT** — Fix `compiler.go:580` so `useEffect(fn, [prop])` re-runs when a borrowed parent prop changes.

### Wave 2 — React 19 Actions, Forms & Optimistic UI
6. **`useOptimistic` Full Spec** — Support `updateFn(state, optimisticValue)` in both AOT and `react_compat.js` + automatic rollback/sync when base `passthrough` updates or transition finishes.
7. **`useActionState` FIFO Queue + `formAction` + `useFormStatus`** — Queue sequential dispatches, expose `{ pending, data, method, action }` via form context to `useFormStatus()` descendants, support `<button formAction={fn}>` overrides, and auto-reset uncontrolled fields on success + export `requestFormReset(form)`.
8. **React 19 `useDeferredValue(value, initialValue)` + `flushSync()`** — Honor `initialValue` on initial mount, defer urgent updates via microtask/macrotask scheduling, and make `flushSync` synchronously drain queued compat microtasks.

### Wave 3 — React 19 DOM, Metadata & Resource Preloading
9. **Resource Preloading APIs (`react-dom`)** — Implement `preload`, `preinit`, `preconnect`, `prefetchDNS`, `preloadModule`, `preinitModule` (both client `<head>` injection with deduplication and SSR `<head>` emission).
10. **Native Document Metadata Hoisting (`<title>`, `<meta>`, `<link>`)** — Hoist `<title>`, `<meta>`, `<link>` rendered inside any component into `document.head` (CSR) and `<head>` (SSR) with key-based deduplication.
11. **Stylesheet `precedence` + Async `<script>` Deduplication** — Group `<link rel="stylesheet" precedence="...">` by precedence tier in `<head>` and deduplicate `<script async src="...">` globally.
12. **Custom Elements Spec (`tag.includes("-")`)** — Check `prop in el` for custom elements, assign DOM properties directly, and preserve case-sensitive custom event names (`onMyEvent` → `myEvent`).

### Wave 4 — React 19.1 / 19.2 Features (`<Activity>`, `cache()`, `cacheSignal()`, `ErrorBoundary`)
13. **Real Per-Request `cache()` + `cacheSignal()` (React 19.2)** — Back `cache()` with `AsyncLocalStorage` per-request trie/WeakMap in `rsc_server.js` / `next_server.js`, and wire `AbortController` into `cacheSignal()` so in-flight work aborts when render ends.
14. **`<Activity mode="visible" | "hidden">` (React 19.2)** — Hide DOM via `display: none !important`, unmount child effects while preserving `$T` / compat hook state, and defer hidden updates until visible/idle.
15. **Class Component Completeness + Ancestor Error Boundaries** — Add `shouldComponentUpdate`, `getSnapshotBeforeUpdate`, `PureComponent` shallow equality bailout, and propagate errors thrown inside child renders/effects to the nearest ancestor ErrorBoundary.
16. **`captureOwnerStack()` (React 19.1)** — Dev-mode owner stack capture for error diagnostics.

### Wave 5 — React 19 Server & Static APIs
17. **Inline `'use server'` Bound Closures** — Serialize/encrypt closed-over variables from component scope into Server Action RPC payloads.
18. **`react-dom/server` `renderToReadableStream` + `react-dom/static` `prerender`** — Standard Web Stream SSR/SSG entrypoints over `rsc_server.js`.
19. **`<ViewTransition>` + `addTransitionType`** — Wire to `document.startViewTransition()` when supported by the browser.
20. **`react/compiler-runtime` (`c()`)** — Minimal memo-cache shim so npm packages pre-compiled with React Compiler run seamlessly.
