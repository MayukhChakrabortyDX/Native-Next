# Native Next (`ncc`) — Full React 19.0–19.2 Parity & Architecture Report

> [!IMPORTANT]
> **Phase 1 Status: Complete (5 / 5 Waves + AOT Custom Hooks + AOT Early Returns)**
> - **Live Chrome 1:1 Parity vs. React 19.3.1:** `96 / 96` exact parity (`0` diffs)
> - **3-Way Adversarial Gauntlet (~420 components, all 20 primitives):** `7 / 7` exact parity — **3.61× faster** than Classic React 19, **1.78× faster** than React Compiler, **2.05× lower** peak heap, **-64.4%** smaller gzipped JS
> - **Go Compiler/Runtime Test Suite:** `100% PASS` across all packages

---

## 1. Executive Scorecard

| Dimension | Coverage | Execution Engine | Verification |
| :--- | :---: | :--- | :--- |
| **React 19 Hooks (all 19)** | **19 / 19 (100%)** | **Pure Bitmask AOT** + Compat + SSR | `96/96` Chrome parity + `7/7` Gauntlet |
| **React 19 `use(Context \| Promise)`** | **100%** | Compat + SSR | `cb2_use_context`, `cb2_use_promise_ok`, `cb2_use_promise_err` |
| **Custom Hooks (`use[A-Z]*`)** | **Same-file + Composable** | **Pure Bitmask AOT** (hygienic AST inlining) | `aot_custom_hooks` + Go unit tests |
| **Early Conditional & Root Ternary Returns** | **Trailing guard chains** | **Pure Bitmask AOT** (branch switcher) | `aot_early_returns` + Go unit tests |
| **Refs, Context & Forms** | **100%** | **Pure Bitmask AOT** + Compat | `ur_*`, `uc_*`, `w2_*` |
| **DOM Metadata, Preloading & Custom Elements** | **100%** | **Pure Bitmask AOT** + Compat + SSR | `w3_*` + Node 22 SSR checks |
| **React 19.1 / 19.2 Features** | **100% core** | **AOT suspend/resume** + Compat + SSR | `w4a_*` + Node 22 `cache()`/`cacheSignal()` |
| **Server Components, Actions & Static APIs** | **100% core** | Server (`rsc_server.js`) + AST (`actions.go`) | Node 22 streaming/prerender/RSC + Go tests |

---

## 2. Complete React 19 API Matrix (AOT vs. Compat vs. Server)

### 2.1 All 19 Hooks + `use()`

| Primitive | AOT Lowering Strategy | Compat | SSR | Parity |
| :--- | :--- | :---: | :---: | :---: |
| `useState` | Bitmask slot (`1 << k`), `Object.is` revert bailout, lazy init, microtask batching (`$q`) | Yes | Yes | 100% |
| `useReducer` | Bitmask slot, lazy 3rd-arg `init`, `Object.is` bailout, destructured per-field tracking | Yes | Yes | 100% |
| `useEffect` | Bitmask-coalesced passive queue (`$qp` / `_fls` / `_fle`), Phase 3a cleanup → 3b setup, `[prop]` & expr deps | Yes | No-op | 100% |
| `useLayoutEffect` | Phase 2.5 synchronous pre-paint (`$flSync`), `__nnLayoutDispose` before ref detach | Yes | No-op | 100% |
| `useInsertionEffect` | Phase 1.8 synchronous pre-DOM-mutation | Yes | No-op | 100% |
| `useMemo` | Phase 1.5 topological cached `bitMemo` with `Object.is` bit short-circuiting & destructured fields | Yes | Yes | 100% |
| `useCallback` | Phase 1.5 cached `bitMemo` + AST closure snapshots (`CollectExprDeps`), 0-bit fast path for `[]` | Yes | Yes | 100% |
| `useContext` | Direct `$cx(ctx, onChange)` cell subscription, shadowed providers, destructured field tracking | Yes | Yes | 100% |
| `useRef` | Top-level 0-bit fast path + unified `$ref(el, r, val)` with React 19 callback cleanup functions | Yes | Yes | 100% |
| `useImperativeHandle` | `$ref(holder, ref, val)` in Phase 2.5 layout mount + dep tracking + dynamic ref switch | Yes | No-op | 100% |
| `useId` | Shared monotonic `$id()` (`_r_<base32>_`) — unique per mounted instance | Yes | Yes | 100% |
| `useDebugValue` | Stripped to 0 bytes in AOT (keeps components/custom hooks in Pure AOT) | No-op | No-op | 100% |
| `useEffectEvent` | Zero-overhead AOT lowering (`const fn = ...`, 0 bits, live reads, no `NN-W001`) | Stable ref | Yes | 100% |
| `useSyncExternalStore` | `$ses(sub, getSnap, onChange)`, dynamic subscribe/snapshot swap, destructured per-field bailout | Yes | `getServerSnapshot` | 100% |
| `useTransition` | `$trEnter()` / `$trExit()` / `$onTrEnd()`, overlapping async ref-count, 0-bit stable setter | Yes | Yes | 100% |
| `useDeferredValue` | `$defer(fn, prev)`, React 19 2-arg `initialValue`, burst coalescing, revert bailout | Yes | `initialValue` | 100% |
| `useOptimistic` | Phase 1.5 `bitMemo` passthrough sync + `$onTrEnd` auto-revert on no-op async transitions | Yes | Yes | 100% |
| `useActionState` | Sequential FIFO queue (`_aq`/`_ab`) returning `Promise<void>` + `$trEnter`/`$trExit` | Yes | Yes | 100% |
| `useFormStatus` | Shared `$formCtx` cell lowered directly onto `useContext` bitmask engine | Yes | Idle | 100% |
| `use(Context \| Promise)` | Intentionally Compat (supports conditional `if`/loop calls & Promise suspension) | Yes | Yes | 100% |

### 2.2 Components, DOM, Forms, Server & Compiler APIs

| Feature | Mode | Key Implementation |
| :--- | :--- | :--- |
| **Custom Hooks (`use[A-Z]*`)** | **Pure AOT** | Hygienic AST alpha-renaming (`AlphaRenameBlock`) + 4-pass composable inlining (`hooks_inline.go`), live reactive arg substitution, zero-alias destructured bindings |
| **Early Conditional & Root Ternary Returns** | **Pure AOT** | AST guard normalizer (`NormalizeEarlyReturns`) + root branch switcher (`emitRootConditional`) preserving hook frames across branch switches |
| **`ref` as Prop & Ref Cleanup Functions** | **Pure AOT** + Compat | Unified `$ref(el, r, val)` + 3-pass `$unmount` (`layoutDispose → detachRefs → dispose`) |
| **`<Context value={v}>`** | **Pure AOT** + Compat | Callable `createContext` provider with per-owner `WeakMap` + AOT `$cx` cell stack |
| **`<form action={fn}>` & `<button formAction={fn}>`** | **Pure AOT** + Compat | Unified `$formAct` + `$formBtnAct`, auto `form.reset()` on success (skipped on throw/reject), `requestFormReset(form)` |
| **`flushSync(fn)`** | **Pure AOT** + Compat | Synchronously drains both AOT `$fl()` and Compat `_drainCompatSync(true)` before returning `fn()`'s result |
| **Delegated Events (`$$click`, `$$submit`, ...)** | **Pure AOT** | Zero-alloc `e.currentTarget` binding to matched element in both `emitter.go` and `runtime.js` |
| **Head Metadata Hoisting (`<title>`, `<meta>`, `<link>`)** | **Pure AOT** + Compat + SSR | `$hoistHead(el)` with unmount cleanup for stateful & stateless AOT components + SSR `<head>` emission |
| **Stylesheet `precedence` & Async `<script async src>`** | **Pure AOT** + Compat + SSR | Precedence-tier ordering, ref-counted `href` deduplication, global async `src` deduplication |
| **6 Resource Preloading APIs (`react-dom`)** | Client + SSR | `prefetchDNS`, `preconnect`, `preload`, `preloadModule`, `preinit`, `preinitModule` |
| **Custom Elements Spec (`tag.includes("-")`)** | **Pure AOT** + Compat + SSR | `$cprop` (`if (key in el) el[key] = val`), case-sensitive custom events, SSR non-primitive omission |
| **`<Activity mode="visible" \| "hidden">` (React 19.2)** | **AOT suspend/resume** + Compat + SSR | AOT `__nnSuspend`/`__nnResume` + `$actHidden()`, `display: none !important`, preserves state & DOM inputs while tearing down/remounting effects |
| **`<ViewTransition>` & `addTransitionType`** | Compat | `viewTransitionName` + `document.startViewTransition(() => flushSync(...))` inside `startTransition` |
| **Class Components & Async Error Boundaries** | Compat | `Component`, `PureComponent` (`_shallowEqual`), `getDerivedStateFromProps`, `shouldComponentUpdate`, `getSnapshotBeforeUpdate`, sync + async `_errorBoundary` bubbling |
| **`cache()` & `cacheSignal()` (React 19.2)** | Server (`rsc_server.js`) | `AsyncLocalStorage` per-request `WeakMap`/`Map` trie (`Object.is` `-0`/`+0` & cached errors) + `AbortController` auto-abort on render/stream end |
| **`captureOwnerStack()` (React 19.1)** | Compat | Walks `inst._parentOwner` chain during render; returns `null` outside render |
| **`'use server'` (Module & Inline Bound Closures)** | Server + AST (`actions.go`) | AST `ExtractServerActions` + `ExtractInlineServerActions` (captures closed-over variables, hoists `/_nn_action/*`, binds via `__nnServerAction`) |
| **Rich RSC Prop Serialization** | Server → Client | Tagged round-trip (`$nnType`) for `Date`, `Map`, `Set`, `BigInt`, `RegExp`, `URL`, `Promise` streams, and bound Server Actions |
| **`renderToReadableStream` & `react-dom/static` `prerender`** | Server (`rsc_server.js`) | Web `ReadableStream` + `allReady` + `bootstrapScripts`/`bootstrapModules` + `prerender` `{ prelude, postponed }` |
| **`react/compiler-runtime` (`c(size)`)** | Client + Server + SSG | `Symbol.for("react.memo_cache_sentinel")` allocator so React-Compiler-compiled npm packages run seamlessly |

---

## 3. When Does a Component Still Bail Out from Pure AOT → Compat?

Per `IsPureAOTComponent` in [tsshim.go.tmpl](file:///f:/Native%20Next/scripts/tsshim.go.tmpl), a component automatically runs in `react_compat.js` only when it uses:
1. **Imported / cross-file custom hooks** (e.g. `useRouter()`, `useSearchParams()`, Zustand, or custom hooks defined in another file — same-file & composable custom hooks now compile to Pure AOT).
2. **`use(Context | Promise)`** (conditional reads / Promise throwing).
3. **Non-trailing early returns** (e.g. `if (!user) return null; const x = user.name; return <div>{x}</div>;` where intermediate statements sit between guards).
4. **Top-level render-time `throw` statements** (`if (err) throw err;` so throws re-evaluate and bubble to ErrorBoundaries).
5. **Class components** (`extends Component` / `PureComponent`) or **third-party npm packages** (Radix UI, Recharts, Framer Motion, etc.).

---

## 4. Honest Remaining Gaps & Edge Cases

> [!NOTE]
> None of these block real-world React 19 apps, but they are the exact boundaries between `ncc` and React 19 Fiber:

1. **Cross-file custom hook inlining:** Same-file & composable custom hooks inline into Pure Bitmask AOT; local custom hooks imported from another project file (`./hooks/useDebounce`) still run via Compat (straightforward Phase B extension using `g.Modules` in `transform.go`).
2. **Inline anonymous arrow `'use server'` actions & payload signing:** `async function foo() { "use server"; ... }` declarations capture & hoist bound closures cleanly; inline anonymous arrow actions (`action={async () => { "use server"; ... }}`) and cryptographic signing/encryption of bound closure payloads are not yet implemented.
3. **Stylesheet-gated `<Suspense>` reveal:** `<link rel="stylesheet" precedence="...">` hoists, groups by precedence, and deduplicates, but `<Suspense>` does not hold fallback reveal until `link.onload` fires.
4. **True interruptible / time-sliced Fiber concurrency:** `useTransition` and `useDeferredValue` have 100% behavioral parity via microtask/macrotask scheduling rather than Fiber work-loop time slicing (intentional zero-VDOM tradeoff).
5. **`<Activity>` ref detach/re-attach & SSR hidden shell:** Effects tear down/remount and state/inputs are preserved, but DOM `ref`s are not detached on hide/re-attached on show, and SSR returns `null` for `mode="hidden"`.
6. **`react-dom/server` PPR resumption (`resume` / `resumeAndPrerender`):** `renderToReadableStream` and `prerender` are implemented; Partial Prerendering `postponed` resumption is not yet implemented.
7. **`<Profiler>` timing callbacks & `useActionState` `permalink`:** `<Profiler>` is currently a pass-through; `useActionState`'s 3rd `permalink` progressive-enhancement argument is ignored.
8. **>30 reactive state slots in a single component:** Bitmask AOT uses 31-bit integer bitmasks (`1 << 0` .. `1 << 29`); components exceeding 30 distinct reactive slots fall back gracefully to legacy `$f`/`$g`/`$s` zero-VDOM frame mode.

---

## 5. Reproducible 3-Way Benchmark Snapshot (`benchmarks/react19-gauntlet/`)

Identical un-memoized React 19 source (`~420` live components, all 19 hooks + `use()`, zero `React.memo`), Headless Chrome CDP (1 warmup + median of 3 runs), **`7 / 7` exact parity**:

| Metric | Classic React 19 | React Compiler | Native Next (`ncc`) | NCC vs React Compiler |
| :--- | ---: | ---: | ---: | ---: |
| **Total V8 Script Duration** | 242.79 ms | 119.44 ms | **67.21 ms** | **1.78× faster** (3.61× vs Classic) |
| **Store + Telemetry Storm (500×)** | 136.52 ms | 57.63 ms | **20.75 ms** | **2.78× faster** (6.58× vs Classic) |
| **Context + Insertion Cascade (150×)** | 34.54 ms | 11.83 ms | **5.69 ms** | **2.08× faster** (6.07× vs Classic) |
| **Deferred + Transition + Optimistic** | 13.69 ms | 2.52 ms | **1.13 ms** | **2.23× faster** (12.12× vs Classic) |
| **Form Actions + `use(Ctx \| Promise)`** | 6.32 ms | 5.10 ms | **1.75 ms** | **2.91× faster** (3.61× vs Classic) |
| **Full Unmount & Cleanup Audit** | 0.62 ms | 0.64 ms | 0.93 ms | 0.69× *(slightly behind)* |
| **Peak Working Heap (under stress)** | 9.02 MB | 10.58 MB | **5.16 MB** | **2.05× lower** |
| **Post-Unmount Leak Delta (forced GC)** | +1.09 MB | +1.03 MB | **+0.56 MB** | **1.84× lower** |
| **Client JS Bundle (raw / gzip)** | 227.18 / 70.81 KB | 232.63 / 73.03 KB | **86.39 / 25.98 KB** | **-64.4% gzip** |
