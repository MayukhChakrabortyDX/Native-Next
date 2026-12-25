# 04 — React 19 Server Components, Actions, Caching & Static APIs: Spec vs. Native Next (`ncc`)

---

## 1. `'use client'` & `'use server'` Directives *(React 19)*
- **Official Spec:**
  - `'use client'` marks the Server → Client module boundary; server bundles replace client module imports with client references; props passed across the boundary must be serializable (primitives, plain objects, arrays, Dates, Maps, Sets, Promises, Server Actions, React elements).
  - `'use server'` marks Server Functions callable from Client Components via RPC:
    - **Module-level `'use server'`:** every exported async function becomes an RPC endpoint.
    - **Inline `'use server'` inside a Server Component:** can close over local variables from the Server Component scope; React serializes & encrypts bound closure arguments into the action reference so the client cannot forge them.
- **`ncc` Implementation:**
  - `'use client'`: **Full parity** (`internal/understand/graph.go`, `rscClientBoundaryPlugin`, named-export `_isl_*.js` stubs, streamed Promises via `window.__nn.resolve`).
  - `'use server'` (module-level): **Full parity** (`internal/transform/compiler/actions.go` → `/_nn_action/*` Vercel Node functions + client `fetch` stubs).
- **Gaps:**
  - **Inline `'use server'` with bound closure variables** inside Server Components (e.g., `const id = params.id; async function deleteItem() { "use server"; await db.delete(id); }`): currently not capturing/binding `id` into the RPC payload.
  - **Non-JSON serializable props across RSC boundary:** `Date`, `Map`, `Set`, `BigInt`, `RegExp`, `URL` currently serialize via `JSON.stringify` (`safeJSON` in `rsc_server.js`) rather than tagged revival.

---

## 2. `cache(fn)` — Per-Request Memoization *(React 19)*
- **Official Spec:**
  - `const getUser = cache(async (id) => db.user.findUnique({ where: { id } }));`
  - Memoizes `fn` results **for the lifetime of a single server request/render pass** (NEVER leaking across requests!).
  - Uses `Object.is` argument-by-argument trie lookup (works for both primitive and object arguments via `Map` + `WeakMap`).
  - Caches thrown errors as well as return values (if `fn(x)` throws, calling `fn(x)` again in the same request re-throws the same error).
- **`ncc` Implementation:**
  - `react_compat.js:1284` & `rsc_server.js`: `export function cache(fn) { return fn; }` — **stub!** Does NOT memoize at all, causing duplicate DB/API calls when `generateMetadata` and `Page` both call `getUser(id)`!
- **Fix Plan:**
  - In `rsc_server.js` (and `next_server.js`), attach a `cacheMap: new WeakMap()` to the per-request `AsyncLocalStorage` store (and per-`renderRSCRoute` / `renderStaticPage` `ctx` fallback).
  - Implement React's exact argument-trie (`Map` for primitives, `WeakMap` for objects/functions) storing `{ status: "v" | "e", value }` per wrapped `fn`. Zero cross-request leaks!

---

## 3. `cacheSignal()` *(React 19.2)*
- **Official Spec:**
  - Available in React Server Components (`import { cacheSignal } from "react"`).
  - Returns an `AbortSignal` tied to the current `cache()` / server render lifetime (or `null` outside a server render).
  - Aborts automatically when:
    1. Rendering finishes, OR
    2. Rendering is aborted / errors out.
  - Lets `fetch(url, { signal: cacheSignal() })` or DB queries cancel immediately when no longer needed.
- **`ncc` Implementation:** **Missing** (not exported).
- **Fix Plan:**
  - Create `const abortController = new AbortController()` per `renderRSCRoute` / `renderStaticPage` render scope, expose `abortController.signal` via `AsyncLocalStorage` / render context in `cacheSignal()`, and call `abortController.abort()` in the render `finally` block!

---

## 4. `react-dom/server` (`renderToReadableStream`) & `react-dom/static` (`prerender`) *(React 19)*
- **Official Spec:**
  - `renderToReadableStream(reactNode, options?)` (`react-dom/server`): Returns `Promise<ReadableStream>` with `allReady` promise, `onError`, `signal`, `bootstrapScripts`, `bootstrapModules`.
  - `prerender(reactNode, options?)` & `prerenderToNodeStream` (`react-dom/static`): Waits for all Suspense boundaries and async data to resolve, returning `{ prelude: ReadableStream, postponed }` for SSG.
  - `resume` / `resumeAndPrerender` *(React 19.2)*: Resumes a postponed static shell into a dynamic stream.
- **`ncc` Implementation:**
  - `ncc` uses its own `renderRSCRoute` (streaming) and `renderStaticPage` (SSG) in `rsc_server.js`, and only exports `renderToString` / `renderToStaticMarkup`.
  - `react-dom/static` is not aliased in `bundle.go`.
- **Fix Plan:**
  - Export `renderToReadableStream` and `prerender` wrappers over `rsc_server.js`'s `renderNode` engine, and alias `react-dom/static` → `rsc_server.js` in `bundle.go` so third-party libraries importing `react-dom/static` work seamlessly.

---

## 5. `react/compiler-runtime` (`c(size)`) *(React 19 + React Compiler)*
- **Official Spec:**
  - npm libraries compiled with `babel-plugin-react-compiler` import `import { c as _c } from "react/compiler-runtime"` and call `const $ = _c(N)` inside components to allocate a memoization array of size `N` initialized with `Symbol.for("react.memo_cache_sentinel")`.
- **`ncc` Implementation:** **Missing** (not aliased in `bundle.go`).
- **Fix Plan:**
  - Add a 15-line `react/compiler-runtime` shim backed by `useMemo(() => new Array(size).fill(SENTINEL), [])` in `react_compat.js` and alias `"react/compiler-runtime"` in `bundle.go` so any npm library pre-compiled with React Compiler works out of the box!
