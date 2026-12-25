# 03 — React 19 DOM, Forms, Document Metadata & Resource Preloading: Spec vs. Native Next (`ncc`)

---

## 1. `<form action={fn}>` & `<button formAction={fn}>` + Automatic Reset *(React 19)*
- **Official Spec:**
  - Passing a function to `<form action={fn}>` intercepts `submit`, prevents default navigation, builds `new FormData(form, event.submitter)`, runs `fn(formData)` inside a Transition, updates `useFormStatus()` for all descendants (`{ pending: true, data, method: "post", action: fn }`), and **automatically calls `form.reset()`** on uncontrolled inputs if `fn` resolves without throwing.
  - Passing a function to `<button formAction={fn}>` or `<input type="submit" formAction={fn}>` overrides the parent `<form>`'s `action` for that submitter.
  - `requestFormReset(form)` (from `react-dom`) lets manual `onSubmit` handlers trigger the exact same post-transition reset.
- **`ncc` Implementation:**
  - `jsx.go` / `react_compat.js`: Basic `action` handler exists, but:
    1. Does **not** intercept `event.submitter.__nnFormAction` (`<button formAction={fn}>`).
    2. Does **not** automatically call `form.reset()` on successful completion.
    3. Does **not** export `requestFormReset(form)`.
    4. `useFormStatus()` is not consistently backed by a form-scoped reactive context across both AOT `<form>` and Compat `<form>`.
- **Fix Plan:**
  - Add a unified `bindFormAction(formEl, actionFn)` helper in `runtime.js` (used by both AOT `jsx.go` and Compat `react_compat.js`):
    - Stores `buttonEl.__nnFormAction = fn` for `formAction` props on `<button>`/`<input>`.
    - On `submit`: resolves `const act = (e.submitter && e.submitter.__nnFormAction) || formEl.__nnFormAction;` → builds `new FormData(formEl, e.submitter)` → updates `FormStatusContext` → awaits `act(fd)` → calls `formEl.reset()` on success → clears status in `finally`.
  - Export `requestFormReset(form)` from `react_compat.js` (`if (form && typeof form.reset === "function") queueMicrotask(() => form.reset())`).

---

## 2. Native Document Metadata Hoisting (`<title>`, `<meta>`, `<link>`) *(React 19)*
- **Official Spec:**
  - Rendering `<title>My Page</title>`, `<meta name="description" content="..." />`, or `<link rel="canonical" href="..." />` **anywhere** in a component tree automatically hoists the element into `document.head` (CSR) or `<head>` (SSR/SSG) instead of leaving it inside `<body>`.
  - On unmount, hoisted metadata nodes are removed (and previous `<title>` restored if applicable).
  - Deduplication: `<title>` replaces existing `<title>`; `<meta name="X">` / `<meta property="X">` updates or replaces matching tags.
- **`ncc` Implementation:**
  - **Missing** at the React component level (`ncc` only emits `<head>` tags from Next.js `metadata`/`generateMetadata`).
  - Rendering `<title>` or `<meta>` inside a component currently appends it into `<body>`!
- **Fix Plan:**
  - In `react_compat.js` (`createElement` for `"title"`, `"meta"`, `"link"` without `itemProp`): mount into `document.head` (deduplicating `<title>` and `<meta name/property>`), register `onCleanup` to remove on unmount, and return `null` to the parent container in `<body>`.
  - In `rsc_server.js` (`renderNode`): collect hoisted `<title>`, `<meta>`, `<link>` tags into `ctx.headTags` and emit them inside `<head>` instead of `<body>`.

---

## 3. Stylesheet Management & `precedence` *(React 19)*
- **Official Spec:**
  - `<link rel="stylesheet" href="foo.css" precedence="default" />` (and `<style href="key" precedence="high">...</style>`) rendered inside any component:
    1. Automatically hoisted into `<head>`.
    2. Grouped by `precedence` tier in first-seen order (`precedence="reset"` before `"default"` before `"high"`, etc.).
    3. **Deduplicated by `href`** globally — multiple components rendering the same `href` emit only one `<link>`/`<style>` tag.
    4. **Suspense integration:** A `<Suspense>` boundary waits for its child stylesheets to finish loading (`link.onload`) before revealing content.
- **`ncc` Implementation:** **Missing.**
- **Fix Plan:**
  - Maintain a module-level `_stylePrecedenceOrder = []` and `_hoistedStyles = new Map()` (`href -> { el, count, precedence }`) in `runtime.js` / `react_compat.js` (and `ctx.hoistedStyles` in `rsc_server.js`).
  - Insert `<link rel="stylesheet" precedence="...">` at the end of its precedence group in `document.head`, ref-count mounts/unmounts, and deduplicate by `href`.

---

## 4. Async `<script async src="...">` Deduplication *(React 19)*
- **Official Spec:**
  - Rendering `<script async={true} src="https://example.com/sdk.js" />` inside any component hoists/appends the script once and **globally deduplicates by `src`**, even if mounted by multiple components or re-rendered.
- **`ncc` Implementation:** **Missing.**
- **Fix Plan:**
  - Track `_loadedAsyncScripts = new Set()` in `runtime.js` / `react_compat.js` (and `ctx.asyncScripts` in `rsc_server.js`); when `<script async src={s}>` renders, skip if `_loadedAsyncScripts.has(s)`, otherwise add to `document.head` and record `s`.

---

## 5. Resource Preloading APIs (`react-dom`) *(React 19)*
- **Official Spec (`import { preload, preinit, preconnect, prefetchDNS, preloadModule, preinitModule } from "react-dom"`):**
  - `prefetchDNS(href)` → `<link rel="dns-prefetch" href="...">`
  - `preconnect(href, { crossOrigin })` → `<link rel="preconnect" href="...">`
  - `preload(href, { as, crossOrigin, integrity, nonce, fetchPriority, type, imageSrcSet, imageSizes })` → `<link rel="preload" ...>`
  - `preloadModule(href, { as, crossOrigin, integrity, nonce })` → `<link rel="modulepreload" ...>`
  - `preinit(href, { as: "script" | "style", precedence, crossOrigin, integrity, nonce, fetchPriority })` → injects `<script async>` or `<link rel="stylesheet">` immediately.
  - `preinitModule(href, { as: "script", crossOrigin, integrity, nonce })` → injects `<script type="module" async>`.
  - All 6 APIs deduplicate by `(rel, href)` and work on both client (`document.head`) and server (`rsc_server.js` `<head>`).
- **`ncc` Implementation:** **Missing** (not exported from `react_compat.js` or `rsc_server.js`).
- **Fix Plan:** Export all 6 functions from `react_compat.js` (DOM `<head>` dedup) and `rsc_server.js` (`ctx.preloadLinks` emitted in `<head>`).

---

## 6. Custom Elements Spec *(React 19)*
- **Official Spec (100% Custom Elements Everywhere):**
  - For any tag containing a hyphen (`tag.includes("-")`):
    - **Client:** If `prop in el`, assign `el[prop] = val` as a JS property (supporting objects, arrays, booleans, functions) instead of `setAttribute`. Otherwise set as attribute (omitting `false`/`null`/`undefined`).
    - **Events:** `onMyCustomEvent` on a custom element preserves case-sensitivity after `on` (`myCustomEvent` or exact event name) if not a standard lowercase DOM event.
    - **SSR:** Primitive props (`string`, `number`, `true`) serialize as HTML attributes; objects/functions/symbols are omitted from HTML.
- **`ncc` Implementation:**
  - `react_compat.js:560` (`applyProp`): Always calls `el.setAttribute(key, String(val))` except for `value`/`checked`/`selected` — breaks passing objects/arrays/booleans to Web Components!
  - `react_compat.js:540`: Always lowercases event names (`rawName.toLowerCase()`), breaking camelCase custom events like `onSlChange` → `sl-change` / `myEvent`.
- **Fix Plan:** Add `const isCustom = el.tagName.includes("-");` branch in `applyProp` (`react_compat.js`), `spread` (`runtime.js`), and `dynTag` (`runtime.js`) checking `if (isCustom && key in el) { el[key] = val; return; }`.

---

## 7. `createPortal` & `flushSync`
- **`createPortal`:** **Full parity** (reusable portals, `__nnPortalTarget` morph preservation, Radix + Recharts verified).
- **`flushSync(fn)` (`react_compat.js:1166`):** Currently just runs `fn()` without synchronously flushing `_scheduleRerender` microtasks or `_layoutEffectQueue`!
  - **Fix:** Track pending scheduled instances in a `_pendingRerenders` set; `flushSync(fn)` runs `fn()` then synchronously drains `_pendingRerenders` and `_layoutEffectQueue` before returning!
