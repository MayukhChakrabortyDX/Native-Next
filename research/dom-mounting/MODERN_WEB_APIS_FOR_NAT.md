# Modern Web Platform APIs (2025–2026) — Opportunities for Native Next (`nat`)

> **Date:** 2026-12-27  
> **Focus:** Shipped / Baseline (2025–2026) browser primitives that an AOT Next.js 16 + React 19 compiler (`nat`) can uniquely exploit for speed, state preservation, and zero-JS-overhead features.

---

## Tier 1 — Immediate High-ROI Wins (Baseline 2026 or Clean Progressive Enhancement)

### 1. `window.navigation` (Navigation API) — **Baseline Newly Available (Jan 2026)**
- **Support:** Chrome 102+, Safari 26.2+, Firefox 147+ (**all 3 major engines!**).
- **Why it's huge for `nat`:**
  - Replaces legacy `history.pushState` / `popstate` + manual `<Link>` click interception with a single native `navigation.addEventListener("navigate", e => e.intercept({ handler }))` pipeline.
  - Gives `nat` **native scroll restoration**, **native back/forward/traverse state**, **native abort signals (`e.signal`)** for cancelling stale RSC fetches mid-navigation, and **native pending state** (`navigation.transition`) that powers Next.js 16's **`useLinkStatus()`** for practically zero bytes!

### 2. `Element.prototype.moveBefore()` — **Chrome 133+ & Firefox 144+** (1-line fallback to `insertBefore`)
- **Why it's huge for `nat`:**
  - In keyed list reconciliation (`each()` in `runtime.js`), `insertBefore` actually removes + re-inserts nodes — destroying `<video>` playback, `<iframe>` state, active `<input>` focus, running CSS animations, and open `<dialog>`/`popover` top-layer state.
  - Using `parent.moveBefore ? parent.moveBefore(node, ref) : parent.insertBefore(node, ref)` in `each()` gives **`nat` state-preserving keyed list reordering that even Classic React 19 Fiber doesn't have out of the box** (with zero cost when unsupported)!

### 3. Speculation Rules API (`<script type="speculationrules">`) — **Chrome/Edge (Safe Progressive Enhancement)**
- **Why it's huge for `nat`:**
  - Because `nat` already has the **entire Next.js App Router route graph at compile time**, `nat compile` can automatically emit `<script type="speculationrules">` (`eagerness: "moderate"` / `"conservative"`, excluding API/mutation routes) into SSG/SSR HTML.
  - Result: **0ms instant hover-prerendered MPA/SPA route transitions** in Chromium with zero runtime JS, silently ignored in Safari/Firefox.

### 4. `scheduler.yield()` — **Chrome/Edge 129+ (Feature-Detected Fallback)**
- **Why it's huge for `nat`:**
  - Gives `nat`'s `useTransition`, `useDeferredValue`, and large list mounts real **INP-friendly main-thread yielding** (`if (scheduler?.yield) await scheduler.yield()`) while preserving task continuation priority — achieving concurrent-feel responsiveness without paying Fiber's VDOM work-loop tax!

---

## Tier 2 — Strong Niche & Architecture Fits

### 5. `content-visibility: hidden` + `hidden="until-found"` — **Baseline (2025–2026)**
- **Fit for `nat`'s React 19.2 `<Activity mode="hidden">`:**
  - Today `<Activity mode="hidden">` uses `display: none !important`, which forces full layout/style recalculation on reveal.
  - Using `content-visibility: hidden` (when appropriate) skips paint/layout while keeping cached layout geometry for instant reveal; `hidden="until-found"` additionally keeps collapsed accordions/sections natively searchable via `Ctrl+F`.

### 6. Scoped View Transitions (`element.startViewTransition()`) — **Chrome 140+**
- **Fit for `nat`'s React 19.2 `<ViewTransition>`:**
  - Document-level `document.startViewTransition()` freezes the whole page and blocks concurrent transitions.
  - Feature-detecting `el.startViewTransition` lets `<ViewTransition>` animate isolated subtrees concurrently without blocking clicks elsewhere on the page.

### 7. Compression Dictionary Transport (RFC 9842) — **Chrome/Edge 130+**
- **Fit for `nat`'s Chunk Linker (`internal/link`) & `nat start`:**
  - Serve `Use-As-Dictionary` headers for shared runtime chunks (`runtime.js` / `react_compat.js`) and previous route bundles so repeat visits and incremental deploys delta-compress over Brotli/Zstd (often **70–90% smaller** JS updates on repeat visits).

### 8. `Invoker Commands` (`commandfor` / `command`) & `CSS Anchor Positioning` — **Baseline (Jan 2026)**
- **Fit for `nat` / Bliss UI & zero-JS islands:**
  - Native `<button commandfor="modal-id" command="show-modal">` and pure-CSS `anchor-name` / `position-area` eliminate entire classes of JS event listeners and Floating UI / Popper.js runtime positioning code.

---

## Tier 3 — Watch List (Not Ready Yet)

| API | Status (2026) | Relevance to `nat` |
| :--- | :--- | :--- |
| **DOM Parts / Template Instantiation** | Still WICG incubating (vendor split on scope & SSR) | Would eventually replace `firstChild`/`nextSibling` walks with native `NodePart`/`ChildNodePart` handles — not shipped yet. |
| **TC39 Signals** | Stage 1 (no native engine support) | Interesting long-term interop target, though `nat`'s compile-time integer bitmasks already avoid JS signal object allocations entirely. |
| **WICG `Observable` (`EventTarget.when`)** | Shipped in Chrome 135+ only | Clean stream primitive, but `nat`'s delegated `$$event` handlers are already zero-allocation. |
| **`Document.parseHTMLUnsafe()` / `setHTML()`** | Baseline 2025–2026 | Useful if `nat` ever emits Declarative Shadow DOM or needs XSS-safe `dangerouslySetInnerHTML` sanitization (`setHTML`). |
