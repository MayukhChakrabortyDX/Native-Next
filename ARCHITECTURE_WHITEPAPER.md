# Native Next (2027 Edition) — Architectural Whitepaper

| Metadata | Value |
|---|---|
| **Document ID** | `NN-WP-2027-01` |
| **Version** | `3.0.0` (Living Document) |
| **Date** | December 20, 2026 |
| **Status** | Active Architecture Specification — React 19 + Next.js 16 Parity |
| **Target System** | Native Next Ahead-of-Time (AOT) Compiler, Flat State Tree (`$T`), & Primitive Runtime |
| **Lineage** | *Framework-Less Web Development* (DEV.to), `purejs`, `testss/Library-main`, `clarityjs`, `@indivice/omega` (`2.0.2-alpha`), `omega-compiler`, `retailx/version_1.0`, `omegajs-compiled` |

---

## Abstract

Modern React and Next.js applications ship a substantial runtime tax: a Virtual DOM reconciler, fiber scheduler, synthetic event system, and hydration machinery that execute on every user device to solve problems largely knowable at build time. **Native Next** is an ahead-of-time (AOT) Go compiler targeting **React 19 + Next.js 16 App Router** that lowers React components into their primitive, browser-native equivalents: hoisted HTML `<template>` elements, deterministic DOM traversal handles, bare `Text` node bindings, delegated event listeners, and a **Flat State Tree (`$T`)** that hoists component state out of function closures into numeric-indexed state frames—emitting directly to **Vercel Build Output API v3** (`.vercel/output/`) with true Server/Client RSC graph splitting.

Crucially, the Flat State Tree is **not** a Virtual DOM: it is never a representation of the DOM and is never used to compute or diff DOM trees. Its purpose is to externalize framework-managed state from component closures so that state reads/writes, cross-component reactive props, event dispatch, SSR hydration, and synchronous unmount disposal operate over one flat, inspectable, serializable structure with minimal bundle size and vanilla-level runtime speed.

---

## 1. Introduction & Motivation

### 1.1 The Runtime Tax
Framework-driven UI architectures treat the browser DOM as a hostile target to be shielded behind layers of runtime abstraction:
- **Re-execution overhead:** State updates re-run entire component functions and reconstruct intermediate tree objects (VDOM nodes) only to diff them against the previous render.
- **Bundle overhead:** Even trivial interactive pages pay a fixed baseline cost for the reconciler, scheduler, and synthetic event layers.
- **Memory & GC churn:** Frequent allocations of fibers, closures, and prop objects increase garbage collection pressure on constrained devices.

### 1.2 The Framework-Less Thesis
As articulated in *Framework-Less Web Development — Part 1*, component-driven architecture does not require a heavy runtime. Native browser primitives already provide:
- **`<template>`** for one-time HTML parsing and fast C++-level DOM subtree cloning (`cloneNode(true)`).
- **`Text` nodes & direct setters** for $O(1)$ targeted mutations without tree diffing.
- **Signals** (`{ value, subs }`) for explicit, push-based reactive synchronization between state and DOM slots.
- **`addEventListener` / event delegation** for low-overhead interaction handling.

Native Next bridges developer ergonomics and runtime minimalism: **author in Next.js/React, ship framework-less primitives.**

### 1.3 Prior Lineage & Empirical Foundation
This architecture is not speculative; it consolidates patterns validated across prior prototypes:

1. **Gen 1 — Raw Vanilla (`purejs`, `testss/Library-main`):** Confirmed the simplicity of returning `template.content` (`DocumentFragment`) and proved that hoisting a single `<template>` and cloning it via `cloneNode(true)` beats re-parsing HTML per component instance.
2. **Gen 2 — Declarative Builder Runtime (`clarityjs`, `@indivice/omega-lang`, `@indivice/omega-web-driver`):** Validated real-world application ergonomics (Todo App with `localStorage`, conditional `$switch`/`$when`, list `$builder`). Surfaced the hazards of positional index diffing, dual `el[prop]`/`setAttribute` writes, and deep `Proxy` recursion on arrays.
3. **Gen 3 — Auto-Tracking Runtime (`@indivice/omega` `2.0.2-alpha`, `omegajs`):** Validated `DetectorStack`-based dependency tracking, two-phase `State.batch()`, and explicit condition-key short-circuiting (`$(setKey => ...)`). Surfaced the scaling and correctness limits of `requestAnimationFrame`-based `isConnected` polling and global flat tracking stacks.
4. **Gen 4 — Compiled Primitive IR (`omega-compiler`, `retailx/version_1.0`, `omega-todo-app/src/main.ts`, `omegajs-compiled`):** Converged on the exact target codegen shape: hoisted `<template>`, bare `Text` node handles, operation-specific array patching (`pure_change`, `push`, `direct_mutation`, `splice`), container-level event delegation, and a unified `hydrate = false` CSR/SSR component signature.

---

## 2. Design Principles & Non-Goals

### 2.1 Core Principles
1. **Zero Virtual DOM:** Compiled output never allocates intermediate VDOM trees or runs generic tree-diffing algorithms.
2. **Run-Once Components:** Like compiled fine-grained systems (Solid, Svelte 5), component setup executes **once**. Reactivity flows through signals and scoped effects bound to exact DOM nodes.
3. **Deterministic Memory & Synchronous Disposal:** Every subscription, effect, timer cleanup, and child branch belongs to a lexical **Owner Scope**. Unmounting a branch synchronously tears down its entire subgraph—no polling loops.
4. **Single-IR Dual Emission:** Client-side rendering (CSR), static generation (SSG), server rendering (SSR), and hydration derive from the same normalized IR to guarantee structural parity.
5. **Explicit Diagnostics Over Silent Miscompilation:** Unsupported React semantics or untransformable third-party imports fail loudly with actionable `file:line:col` diagnostics rather than emitting subtly broken code.
6. **Reuse Best-in-Class Infrastructure:** Native Next owns the React-to-primitive compiler, micro-runtime, and Next.js shims. Parsing (`esbuild` Go API), CSS processing (CSS Modules / LightningCSS / Tailwind), and bundling/minification are delegated to proven tools.
7. **Behavioral Parity, Not Process Parity (Vanilla-Level Performance):** The goal of compilation is **identical observable behavior** using the smallest, fastest **native browser and HTTP primitives**—never replicating React/Next.js internal protocols (RSC Flight trees, fiber lanes, synthetic event classes, or framework cache runtimes). Where an API can be lowered directly to `<template>`, `Text.data`, `el.$$<ev>`, `fetch()`, `FormData`, HTTP `Cache-Control`, or O(1) DOM `append`/`remove`, `ncc` always chooses the native fast path.

### 2.2 Explicit Non-Goals (Draft 0.1 / v1 Scope)
- **Full React Fiber compatibility:** Suspense fiber scheduling, concurrent transitions (`startTransition`), and libraries relying on React internal dispatcher hacks are out of scope for v1.
- **Replacing the JS/TS bundler:** Native Next will not implement a general-purpose module bundler from scratch.
- **Silent `Proxy` magic over arbitrary objects:** Deep `Proxy` observation introduces edge-case recursion and inspection hazards; reactivity is driven by explicit signal lowering at compile time.

---

## 3. System Overview & 4-Layer Stateless Adapter Pipeline

Native Next is structured as four isolated Go modules communicating strictly through standardized, stateless I/O adapter contracts (`pkg/adapter`). **Zero manual lexers, regexes, or string heuristics** exist in any layer—every parsing task delegates to official parsers (`github.com/microsoft/TypeScript/tsc` native Go `tsgo`, `tdewolff/parse/v2/css`, `tidwall/jsonc`, `godotenv`, and `esbuild`).

```mermaid
flowchart TD
    IN["Next.js 16 Project Input<br/>(app/ or src/app/, CSS, .env*, public/)"] --> L1["Layer 1: Understand (modules/understand)<br/>tsgo AST + App Router Scan + RSC Boundary Graph"]
    L1 -->|"UnderstandingOutput"| L2["Layer 2: Transform (modules/transform)<br/>AST Lowering to Flat State Tree ($T) + Hoisted &lt;template&gt;<br/>Preserves User TS Annotations"]
    L2 -->|"TransformOutput"| L3["Layer 3: Construct (modules/construct)<br/>Stage .ts + Strict tsgo Type Check (TS2304/2349/2451)<br/>+ _islands.js + entry.js + Runtime Shims"]
    L3 -->|"ConstructOutput"| L4["Layer 4: Bundle (modules/bundle)<br/>esbuild Client Chunks + functions/_rsc/* + functions/_api/*<br/>+ functions/_middleware.func + config.json (v3)"]
    L4 --> OUT[".vercel/output/ (or -o outdir)<br/>static/ + functions/ + config.json"]
```

### 3.1 Pipeline Layers
1. **Layer 1 — Understand (`modules/understand`):** Scans Next.js 16 App Router topology (`page`, `layout`, `template`, `loading`, `error`, `not-found`, `forbidden`, `unauthorized`, parallel `@slot` + `default.tsx`, intercepting `(.)`/`(..)`/`(...)`, `route.ts`, `proxy.ts`/`middleware.ts`), parses all sources in parallel via Microsoft's native Go `tsgo` AST, and computes the exact **RSC Server Graph vs. Client Island Graph** (`ClientBoundaries`, `ClientExports`, `ServerOnlyModules`, `ServerRoutes`).
2. **Layer 2 — Transform (`modules/transform`):** Lowers TS/TSX directly on the `tsgo` AST (preserving user TypeScript annotations, interfaces, and generics) into hoisted `<template>` elements, deterministic DOM paths, Flat State Tree (`$T`) slots, CSS Modules, and Server Action RPC stubs.
3. **Layer 3 — Construct (`modules/construct`):** Stages `.ts` modules alongside embedded runtimes (`runtime.js`, `react_compat.js`, `next_shims.js`, `next_server.js`, `rsc_server.js`), runs in-process **strict `tsgo` semantic type verification** (`TS2304`/`TS2349`/`TS2451` fail the build immediately), and emits `_islands.js`, per-route wrappers with `<title>` metadata, and `entry.js` (never importing server-only routes into client JS).
4. **Layer 4 — Bundle (`modules/bundle`):** Runs `esbuild` to produce code-split, minified browser chunks (with `.env*` `NEXT_PUBLIC_*` inlining), Node/Edge serverless functions for RSC routes (`_rsc/*`, with `rscClientBoundaryPlugin`, `useCachePlugin`, `generateMetadata`, and `generateStaticParams`), API routes (`_api/*`), Server Actions (`_nn_action/*`), and middleware (`_middleware.func`), packaged as **Vercel Build Output API v3**.

---

## 4. The Flat State Tree (`$T`) Architecture

### 4.1 Why a State Tree — and Why It Is Not a Virtual DOM
Traditional React components trap state inside per-render function closures (`useState` hooks + fiber linked lists), while closure-based fine-grained compilers still allocate one `{ value, subs: Set }` object and one setter closure per state variable plus one cleanup closure per binding.

**Native Next replaces framework-level closures with a single Flat State Tree (`$T`):**
- **Not a DOM representation:** `$T` never models DOM elements, never builds intermediate VNodes, and never computes or diffs DOM trees. DOM structure lives exclusively in hoisted `<template>` elements and direct native DOM handles.
- **Eliminates framework closures (not user closures):** User-authored closures inside event handlers or utilities work normally. Framework plumbing—state storage, dependency tracking, effect subscriptions, reactive prop propagation, and unmount disposal—is hoisted out of closures into flat, numeric-indexed frames inside `$T`.
- **Smaller bundles & faster runtime:** Native compiled functions do not need to mimic React/Next function shapes. Every `useState` collapses to a numeric slot index (`0, 1, 2, …`) on one monomorphic frame object `$`, cutting generated code size and GC pressure dramatically.

```ts
// Global flat state tree ($T) in @native-next/runtime
export const $T: Record<number, {
  id: number;                // numeric component frame ID
  v: any[];                  // flat numeric-indexed state slots ($.v[0], $.v[1], ...)
  s: Map<number, Set<Fn>>;   // slotIndex -> reactive DOM watchers / effects
  c: Array<() => void>;      // synchronous unmount cleanups (including nested scopes)
}>;

export function $f(initVals?: any[]): Frame;             // allocate component frame in $T
export function $g(frame: Frame, idx: number): any;      // tracked O(1) slot read
export function $s(frame: Frame, idx: number, v: any);   // O(1) slot write + targeted notify
export function $w(frame: Frame, fn: () => any): void;   // auto-tracked DOM slot / branch binding
export function $e(frame: Frame, slots: number[], fn);   // explicit-dep useEffect subscription
export function $d(frame: Frame): void;                  // synchronous frame & subtree disposal
```

### 4.2 Compiled Component Shape (Flat State Tree Codegen)
A stateful React component:
```tsx
export function Counter({ step = 1 }: { step?: number }) {
  const [count, setCount] = useState(0);
  useEffect(() => { document.title = String(count); }, [count]);
  return <button onClick={() => setCount((c) => c + step)}>{count}</button>;
}
```
Compiles directly to a flat state frame with numeric slot indices:
```ts
const _tmpl$0 = document.createElement("template");
_tmpl$0.innerHTML = "<button><!></button>";

export function Counter($p: Record<string, any> = {}, $h?: Element | null) {
  const $ = $f();
  $.v[0] = 0;
  const setCount = (_n: any) => $s($, 0, _n);
  $e($, [0], () => { document.title = String($g($, 0)); });

  const _el$1 = $h || _tmpl$0.content.firstChild!.cloneNode(true);
  _el$1.__nnDispose = () => $d($);
  const _txt$3 = document.createTextNode("");
  _el$1.firstChild.replaceWith(_txt$3);
  $w($, () => { _txt$3.data = String($g($, 0) ?? ""); });
  _el$1.$$click = () => setCount((c) => c + ($p.step ?? 1));
  return _el$1;
}
(Counter as any).__nnNative = true;
```

### 4.3 Unifying Events, Reactive Props, SSR Hydration & Resumability on `$T`
Because state is externalized into flat, numeric-addressed frames in `$T` rather than trapped inside opaque JS closures, the same structure powers multiple runtime subsystems:

1. **Cross-Component Fine-Grained Reactive Props:** When a parent passes `get open() { return $g($parent, 0); }` to a child component, any `$w($child, ...)` binding inside the child that reads `$p.open` automatically registers on `($parent, 0)`—updating the exact DOM slot or branch in-place without re-mounting the child or wiping its local state frame.
2. **Delegated Event Dispatch:** Single-handler document delegation (`el.$$click`, `data-nn-click`) can dispatch directly against a frame ID in `$T`, eliminating per-element listener registration and framework event wrapper closures.
3. **Serializable SSR Hydration & Streamed RSC Promises:** Because initial state values live in plain arrays (`$T[id].v`), SSR/RSC responses can serialize initial state and streamed `Promise` handles (`{ $nnPromise: streamId }` resolved by `<script>window.__nn.resolve(id, val)</script>`) directly into the HTML stream and hydrate `$T` in-place without re-running server setup closures on the client.
4. **Deterministic Synchronous Disposal:** Calling `$d($)` (wired to `el.__nnDispose` and `createRoot` `onCleanup`) detaches all slot subscribers, runs all effect and portal cleanups in LIFO order, and deletes `$T[$.id]` synchronously—zero memory leaks and zero `requestAnimationFrame` polling.

### 4.4 Two-Tier Compat Boundary & In-Place DOM Morphing (`react_compat.js`)
User components compiled by `ncc` are tagged `Fn.__nnNative = true` and execute on the Flat State Tree with zero VDOM. Pre-compiled third-party npm packages (`@atomity/ui`, Radix UI, `framer-motion`, `@dnd-kit/core`) that ship compiled `react/jsx-runtime` calls execute through `@native-next/react-compat`:
- **Automatic Boundary Bridge (`__nnCompatCall`):** Compiled native components invoking non-native React components transparently enter a reactive compat instance so hooks (`useState`, `useEffect`, `useContext`, `useSyncExternalStore`, `useTransition`, `useFormStatus`) and class `Component` lifecycles work out of the box.
- **In-Place DOM Reconciliation (`_morphNode` / `_reconcileNodes`):** Compat re-renders morph existing same-tag DOM nodes in place (diffing attributes, DOM properties, indirected `el.__nnEvs` handlers, and children), preserving native browser focus, selection, scroll state, CSS transitions, and `ref` stability without teardown hacks.
- **Per-Owner `Context` Scoping (`WeakMap`):** Context providers track subscribers per enclosing provider owner (`_subsByOwner`), ensuring sibling providers never cross-notify or trigger render cascades.

---

## 5. Template Hoisting, DOM Paths & Structural Primitives

### 5.1 Static Template Hoisting & Whitespace Invariant
Every contiguous static JSX subtree is hoisted to module scope and parsed **exactly once**:

```js
const _tmpl$0 = document.createElement("template");
_tmpl$0.innerHTML = '<div class="card"><p class="title"><!></p><button>Count: <!></button></div>';
```

**Whitespace Normalization Invariant:** Pretty-printed JSX whitespace between tags is collapsed at compile time according to a single deterministic rule shared by both the `<template>` emitter and the SSR HTML emitter. Dynamic text slots emit comment markers (`<!>`) replaced by bare `Text` nodes (`document.createTextNode('')`) so adjacent static text never merges with them in the HTML parser. This permanently eliminates the `childNodes[i]` offset bugs encountered in `testss/Library-main` and `retailx/ssr/index.html`.

### 5.1.1 Compile-Time Static Loop Unrolling
Any `.map()` over a non-state static array (either a top-level/local `const` literal or an inline `[...]` literal) whose item JSX contains no components, event handlers, refs, or spreads is **unrolled directly into static HTML inside the hoisted `<template>`** at compile time (`internal/compiler/unroll.go`):

```tsx
const features = [
  { id: 1, label: "Zero runtime signal objects" },
  { id: 2, label: "Compile-time static loop unrolling" },
  { id: 3, label: "Vercel Build Output API v3" },
];
// {features.map((f) => <li key={f.id}>{f.label}</li>)}
```

Compiles to **zero** runtime loop and **zero** array traversal:

```js
_tmpl$0.innerHTML = "...<ul class=\"features\"><li>Zero runtime signal objects</li><li>Compile-time static loop unrolling</li><li>Vercel Build Output API v3</li></ul>...";
```

### 5.2 Deterministic DOM Path Algebra
Rather than brittle `querySelector` calls or numeric `childNodes[i]` lookups, the compiler emits compact linked-node walks from the cloned root:

```js
const _el$0 = _tmpl$0();                 // DocumentFragment / Element
const _p$0  = _el$0.firstChild;          // <p class="title">
const _t$0  = _p$0.firstChild;           // bare Text node (" ")
const _b$0  = _p$0.nextSibling;          // <button>
const _t$1  = _b$0.firstChild.nextSibling; // bare Text node after "Count: "
```

Because updates write directly to `_t$0.data` / `_t$0.textContent`, dynamic text never triggers `innerHTML` parsing, never inserts wrapper `<span>` tags, preserves focus/selection, and is immune to HTML-injection XSS.

### 5.3 Structural Primitives (Comment-Anchor Mounted)
Dynamic subtrees mount relative to a lightweight empty comment marker (`<!--$-->`) generated inside the template:

- **Conditionals (`when` / `switch`):**
  ```ts
  when(anchor: Comment, cond: () => boolean, render: () => Node): void
  ```
  Tracks the active branch key (generalizing `@indivice/omega`'s condition-key short-circuiting). When the boolean/key stays unchanged across signal updates, the existing DOM subtree is preserved untouched. When it flips, the previous branch's `Owner` scope is disposed synchronously and its nodes are removed before mounting the next branch.

- **Keyed List Reconciliation (`each`):**
  ```ts
  each<T>(
    anchor: Comment,
    list: () => readonly T[],
    keyFn: (item: T, index: number) => unknown,
    render: (item: () => T, index: () => number) => Node
  ): void
  ```
  Fixes all limitations of prior `ListView` implementations:
  - Supports **primitives and objects** uniformly.
  - Keys strictly by explicit React `key` (or index fallback with compiler warning `NN-W002`).
  - Owns its own `prevKeys` / `prevNodes` / `prevOwners` arrays locally (never reads `newValue` as `oldValue` during batch flushes).
  - Performs minimal DOM moves via Longest Increasing Subsequence (LIS) / two-ended reconciliation and disposes removed item `Owner` scopes synchronously.
  - Fast-paths `clear` (`empty array`) and pure append operations.

### 5.4 Event Delegation, Streaming SSR Replay & Prop Classification
1. **Single-Handler Root Event Delegation (`internal/vercel/emitter.go` + `internal/compiler/jsx.go`):**
   - A compact inline `<script>` in `<head>` attaches **one** listener per bubbling event type (`click`, `input`, `keydown`, `keyup`, `change`, `submit`, `pointerdown`, `pointerup`) on `document`.
   - Compiled components and `next/link` store handlers directly on DOM nodes (`el.$$click = fn`, `el.$$input = fn`) instead of per-element `addEventListener` calls—reducing bundle size (`13.03 KB` → **`12.82 KB`** on `examples/real-app`).
   - Non-bubbling events (`focus`, `blur`, `scroll`, `load`, `mouseenter`, `mouseleave`) attach directly via `el.addEventListener`.
2. **Dynamic Handler Registration & Streaming SSR Early-Event Replay:**
   - SSR pre-rendering (`internal/compiler/ssr.go`) stamps deterministic handler IDs (`data-nn-click="h0"`) on elements with bubbling handlers.
   - If a user clicks/types **before** a streamed chunk finishes hydrating, the inline delegator buffers `[id, node, event]` into `window.__nn.q`.
   - As each chunk registers its handler via `window.__nn.reg(id, fn, el, type)`, the delegator stores the handler in `window.__nn.h`, assigns `el["$$" + type] = fn` for live delegation, and **replays** any buffered events in FIFO order.
3. **Compile-Time Prop Classification:** Unlike `omega-web-driver` (which redundantly set both `el[k]` and `setAttribute(k, ...)`), the compiler classifies every JSX attribute statically:
   - **DOM Properties:** `value`, `checked`, `selected`, `className`, `textContent`, `innerHTML` (only for `dangerouslySetInnerHTML`).
   - **Boolean Attributes:** `disabled`, `readonly`, `hidden`, `required` (toggled via `el.toggleAttribute`).
   - **Style Objects:** Diffed key-by-key against previous object; removed keys call `el.style.removeProperty(k)`.
   - **Fallback Attributes:** `data-*`, `aria-*`, SVG attributes via `setAttribute` / `removeAttribute`.

---

## 6. React-to-Primitive Lowering Semantics

### 6.1 Hook & Pattern Mapping

| React Construct | Native Next Lowered Output | Notes |
|---|---|---|
| `useState(init)` | `const [x, setX] = signal(init)` | Reads of `x` rewritten to `x()` inside reactive scopes |
| `useReducer(fn, init)` | `signal(init)` + `dispatch` wrapper | `dispatch(a)` calls `setState(p => fn(p, a))` |
| `useMemo(() => expr, deps)` | `const m = memo(() => expr)` | Auto-tracked; emits warning if `deps` diverges from actual reads |
| `useCallback(fn, deps)` | Plain function `fn` | No re-render means stable closure identity by default |
| `useEffect(fn, deps)` | `effect(fn)` | Returned cleanup binds automatically to `onCleanup` |
| `useRef(init)` | `const r = { current: init }` | Direct ref callback assigns `el` without re-render |
| `useContext(Ctx)` | Lexical `Owner`-tree lookup | Resolved once during component mount |
| `cond && <A />` | `when(anchor, () => !!cond, () => A())` | Disposes `<A />` scope when `cond` becomes falsy |
| `cond ? <A /> : <B />` | `when(anchor, () => !!cond, () => A(), () => B())` | Branch-keyed swap |
| `arr.map(x => <Row key={x.id} />)` | `each(anchor, () => arr(), x => x.id, ...)` | Per-item `Owner` scope + reactive index |
| `<div {...props} />` | `spread(_el, () => props)` | Dynamic fallback helper |

### 6.2 Critical Rule: Reactive Props Are Never Eagerly Destructured
In React, `function Badge({ count }) { return <span>{count}</span>; }` works because `Badge` re-executes on every change to `count`. In a run-once signal model, eager destructuring breaks reactivity.

**Compiler rule:** Transform destructured prop parameters into property accesses on `props` (which are getters created by the parent when a passed expression is reactive):

```tsx
// Input (React TSX)
export function Counter({ step = 1 }: { step?: number }) {
  const [count, setCount] = useState(0);
  const doubled = count * 2;
  return (
    <button onClick={() => setCount(c => c + step)}>
      {count} (x2: {doubled})
    </button>
  );
}
```

```js
// Output (Native Next Compiled JS)
import { template, signal, memo, text, on } from '@native-next/runtime';

const _tmpl$0 = template('<button> (x2: )</button>');

export function Counter(props) {
  const [count, setCount] = signal(0);
  const doubled = memo(() => count() * 2);

  const _btn$0 = _tmpl$0();
  const _t$0 = _btn$0.firstChild;
  const _t$1 = _t$0.nextSibling;

  on(_btn$0, 'click', () => setCount(c => c + (props.step ?? 1)));
  text(_t$0, count);
  text(_t$1, () => ` (x2: ${doubled()})`);

  return _btn$0;
}
```

Zero `react` import. Zero Virtual DOM. Zero runtime diffing.

---

## 7. Next.js Integration Layer

Target package: `@native-next/next`.

### 7.1 Route Manifest & Client Router (~1 KB)
The compiler scans `pages/` (or `app/` client subset) and generates a compact route manifest supporting:
- Static routes (`/about`, `/pricing`)
- Dynamic segments (`/blog/[slug]`)
- Catch-all / optional catch-all (`/docs/[...path]`, `/[[...slug]]`)
- Shared layouts (`_app` / `layout.tsx`) and 404/error views

The emitted client router uses the browser History API (`pushState`, `popstate`) and dynamic `import()` to lazy-load per-route compiled chunks. Route parameters and pathnames are exposed as **signals** so layout chrome never re-mounts on navigation.

### 7.2 Built-in Next.js Module Shims
| Import | Native Next Shim Behavior |
|---|---|
| `next/link` | Native `<a href>` with same-origin click interception, SPA navigation, and optional hover prefetch |
| `next/navigation` / `next/router` | Signal-backed `usePathname()`, `useSearchParams()`, `useParams()`, `useRouter()` |
| `next/head` / `metadata` | Static `<head>` emission during SSG/SSR; reactive `document.title` & meta patching during CSR |
| `next/image` | Optimized `<img>` with `width`, `height`, `loading="lazy"`, `decoding="async"`, and static asset hashing |

### 7.3 Styling & Assets
- **Global CSS / CSS Modules:** Scoped class hashing and bundling via LightningCSS or Vite/PostCSS.
- **Tailwind CSS:** Processed directly at build time (zero `@tailwindcss/browser` CDN dependency in production output).
- **Static Assets:** Copied/hashed from `public/` with immutable cache headers.

### 7.4 Vercel Build Output API (v3) Emitter — Day-1 Deployment
To ensure zero-friction production deployment from day 1, `native-next build` targets the **Vercel Build Output API v3** filesystem specification directly (`.vercel/output/`), enabling immediate deployment with `vercel deploy --prebuilt` without requiring Vercel's built-in Next.js builder:

```text
.vercel/output/
├── config.json                # Build Output API v3 routing, headers, redirects & overrides
├── static/
│   ├── index.html             # Pre-rendered SSG entry / route HTML
│   ├── _nn/                   # Hashed immutable JS chunks & CSS bundles
│   │   ├── runtime.<hash>.js
│   │   └── route.<hash>.js
│   └── <public assets>        # Copied static assets from public/
└── functions/                 # Generated only when SSR, API routes, or middleware exist
    ├── api/<route>.func/
    │   ├── .vc-config.json    # Runtime (nodejs20.x / edge), handler, launcher config
    │   └── index.js
    └── _ssr/<route>.func/     # Optional SSR HTML emitter + hydration marker output
        ├── .vc-config.json
        └── index.js
```

**Emitter Responsibilities:**
- **`config.json` (`version: 3`):** Translates the route manifest into ordered `routes` rules covering immutable cache headers for `/_nn/*`, static filesystem resolution (`"handle": "filesystem"`), API/SSR function mappings, dynamic route rewrites (`/blog/[slug]`), SPA fallback handling, and custom `404` status overrides.
- **`static/`:** Emits all SSG HTML pages, hashed client JS/CSS chunks, and `public/` assets ready for global edge CDN caching.
- **`functions/`:** Bundles server-side handlers (`pages/api/*`, `app/**/route.ts`, and SSR routes) as self-contained `.func` directories with valid `.vc-config.json` manifests. Pure static/SSG builds emit zero functions and incur zero serverless cold starts.
- **Deployment Workflow:** `native-next build` → `vercel deploy --prebuilt` (with optional `--target dist` flag for non-Vercel hosts).

---

## 8. Unified CSR / SSG / SSR & Hydration Architecture

Building directly on the `hydrate = false` pattern sketched in `retailx/version_1.0/ssr/index.html`, Native Next emits **dual targets from a single NN-IR**:

1. **SSG / SSR Target (Server):**
   - Renders pure HTML strings with **automatic HTML entity escaping** for all dynamic text and attribute values.
   - Inserts lightweight comment markers (`<!--$-->`) around dynamic text boundaries and structural slots (`when`, `each`).
   - Eliminates any DOM dependency on the server (runs identically in Bun, Node.js, or Edge workers).

2. **Hydration Target (Client):**
   - Invokes the compiled component with an active `HydrationCursor` pointing at the existing server DOM subtree instead of calling `_tmpl$0()`.
   - Walks existing DOM nodes using the exact same deterministic path order established by the IR.
   - Attaches event handlers and subscribes effects/signals directly to the live server-rendered nodes—**no DOM re-creation, no flicker**.

3. **Hydration Safety:**
   - Because whitespace rules are enforced identically across server string emission and client `<template>` generation, cursor alignment cannot drift due to formatting newlines.
   - Development builds include optional cursor tag assertions that warn immediately on structural mismatch.

---

## 9. Compatibility, Diagnostics & Security

### 9.1 Dependency Management, Aliasing & Zero-VDOM React Compat Layer

Drawing from how **webpack** (`resolve.alias` + `preact/compat`), **esbuild** (`Alias` + `jsxImportSource`), and the React 17+ **automatic JSX transform** (`react/jsx-runtime`) work, `ncc` handles third-party npm packages in three tiers via `internal/deps/resolver.go`:

| Tier | Classification Rule | Resolution Strategy | Runtime Cost |
|---|---|---|---|
| **Builtin** (`TierBuiltin`) | `next`, `react`, `react-dom` | First-party JSX lowered to zero-runtime primitives; `next/*` rewritten to `@native-next/next` | **0 KB** React |
| **Pure JS** (`TierPure`) | No `react` / `react-dom` in `dependencies` or `peerDependencies` | Resolved via `esbuild` `NodePaths` (`<project>/node_modules`) and bundled natively | Native code only |
| **React Compat** (`TierReactCompat`) | Declares or peers on `react` / `react-dom` (e.g., `lucide-react`, icon/UI helpers) | Intercepted transparently via `esbuild` `Alias` to `@native-next/react-compat` & `jsx_runtime.js` | **0 KB** if unused (100% tree-shaken) |

**Alias Table Wired in `internal/build/build.go`:**
```go
Alias: map[string]string{
    "@native-next/runtime":      runtimePath,
    "@native-next/next":         shimsPath,
    "@native-next/react-compat": reactCompatPath,
    "react":                     reactCompatPath,
    "react-dom":                 reactCompatPath,
    "react-dom/client":          reactCompatPath,
    "react/jsx-runtime":         jsxRuntimePath,
    "react/jsx-dev-runtime":     jsxRuntimePath,
},
NodePaths: []string{
    filepath.Join(manifest.ProjectDir, "node_modules"),
},
```

**Zero-VDOM React Compat (`internal/runtime/react_compat.js` & `jsx_runtime.js`):**
- Implements `createElement`, `Fragment`, `jsx`, `jsxs`, `jsxDEV`, `cloneElement`, `isValidElement`, `Children`, `forwardRef`, `memo`, `createContext`, `useContext`, `useId`, hook shims (`useState`, `useReducer`, `useRef`, `useMemo`, `useCallback`, `useEffect`, `useLayoutEffect`, `useTransition`), `createRoot`, `hydrateRoot`, and `createPortal`.
- Returns **real native DOM `Node`s** directly (including full **SVG `createElementNS`** and camelCase attribute normalization such as `strokeWidth` → `stroke-width` so icon packs like `lucide-react` render natively).
- Verified **0.00 KB overhead** when a project has no third-party React imports (`examples/real-app` remained exactly `13.03 KB` before and after wiring aliasing).

> **Note:** Complex stateful third-party libraries that rely on React Fiber scheduling internals (concurrent transitions, Suspense fiber trees, or internal dispatcher hacks) remain out of scope for `react_compat.js` and are candidates for future diagnostics (`NN-E101`).

### 9.2 Diagnostic Taxonomy
| Code | Severity | Condition |
|---|---|---|
| `NN-E001` | Error | Unsupported React API / hook (`useTransition`, `flushSync`, legacy class components) |
| `NN-E002` | Error | Dynamic JSX component creation violating static analysis guarantees |
| `NN-E101` | Error | Third-party dependency imports `react`/`react-dom` without an available shim |
| `NN-E201` | Error | App Router feature not yet supported in current edition (e.g., Server Actions, streaming RSC) |
| `NN-W001` | Warning | `useEffect` / `useMemo` dependency array diverges from statically tracked signal reads |
| `NN-W002` | Warning | `.map()` rendered without an explicit `key` prop (falling back to index key) |
| `NN-W003` | Warning | Side effect or local mutation detected directly in component render body |

### 9.3 Security Guarantees
- **No `innerHTML` interpolation by default:** Dynamic text binds strictly via `Text.data` / `textContent`.
- **Escaped SSR output:** All dynamic strings emitted in SSG/SSR templates pass through strict HTML/attribute escaping.
- **Explicit opt-in for raw HTML:** Only `dangerouslySetInnerHTML` writes to `innerHTML`.

---

## 10. Verification & Benchmarking Methodology

Prior benchmark files (`omegajs-vERROR` and `omegajs-compiled-vERROR`) were empty. **Native Next (2027 Edition)** enforces reproducible, automated benchmarking as a release gate:

### 10.1 Test Fixture Suite
1. **Counter & Derived State:** Verifies signal lowering, memoization, prop getters, and zero React imports.
2. **Todo App (Full Parity with `clarityjs/omega-test-ground`):** Verifies controlled inputs, `localStorage` persistence, conditional empty states, animations, and keyed add/delete/reorder.
3. **Multi-Route Blog / Docs Site:** Verifies route manifest, dynamic `[slug]`, layouts, `next/link`, `next/head`, CSS/Tailwind, and SSG + Hydration.
4. **`js-framework-benchmark` Keyed Suite:** Measures create 1k, replace 1k, update every 10th, select row, swap rows, remove row, and clear rows.

### 10.2 Target Metrics (vs. Baseline `next build`)
- **Runtime baseline size (gzipped):** Target **< 2.5 KB** (vs. React + Next.js client runtime baseline).
- **Per-route JS chunk size:** Measured gzipped across all fixture apps.
- **Build time:** Cold and incremental compile times.
- **Web Vitals:** FCP, LCP, TTI, and Total Blocking Time (TBT).
- **Memory leak check:** Zero growth in `signal.subs.size` and detached DOM nodes after 1,000 mount/unmount cycles of conditional and list branches.

---

### 10.3 Measured Results — Real Next.js `16.5.3` App (`examples/real-app`)

Side-by-side production build and live browser verification (`Pulse Dashboard`: RootLayout, KPI grid, Counter with `useMemo`, TaskBoard with keyed `.map()` + controlled input + empty state, `/about`, `/blog/[slug]`):

| Metric | Next.js `16.5.3` (Turbopack) | Native Next (`ncc`) | Delta |
|---|---:|---:|---:|
| **Build Time** | `3,067 ms` | **`39 ms`** | **~78× faster** |
| **Total Client JS** | `581.75 KB` | **`13.03 KB`** | **~44.6× smaller** |
| **Total CSS** | `3.77 KB` | `9.56 KB` | Unminified raw CSS |
| **Console / Page Errors** | `0` *(2 aborted RSC prefetches)* | **`0`** | Full parity (5/5 browser checks) |
| **Deploy Output** | `.next/` | **`.vercel/output/` (v3)** | Ready for `vercel deploy --prebuilt` |

### 10.4 Real Chromium CDP Telemetry (`examples/real-app`, Headless Chrome)

Measured directly via Chrome DevTools Protocol (`Performance.getMetrics`, `HeapProfiler.collectGarbage`, uncached network, followed by stress loop: **20× `+2` clicks + 10 task adds + 10 task removes**):

| Telemetry Metric | Next.js `16.5.3` | `ncc` `1.1.0-draft` | Improvement |
|---|---:|---:|---:|
| **JS Heap Used (Initial, post-GC)** | `2.15 MB` | **`0.57 MB`** | **3.8× lower** |
| **JS Heap Used (Post-Stress, post-GC)** | `2.53 MB` | **`0.69 MB`** | **3.7× lower** |
| **Heap Growth (after stress)** | `+385.8 KB` | **`+123.9 KB`** | **3.1× less** |
| **JS Event Listeners (Init → Post)** | `308 → 313` | **`10 → 10`** | **31.3× fewer (0 leaked)** |
| **DOM Nodes (Init → Post)** | `178 → 203` (`+25`) | **`293 → 293` (`+0`)** | **0 leaked nodes** |
| **Total Script CPU Time** | `14.29 ms` | **`1.97 ms`** | **7.3× faster** |
| **Stress Loop Latency** | `3.10 ms` | **`0.90 ms`** | **3.4× faster** |
| **First Contentful Paint (FCP)** | `52.0 ms` | **`32.0 ms`** | **1.6× faster** |
| **Page Load (`loadEventEnd`)** | `72.9 ms` | **`28.4 ms`** | **2.6× faster** |
| **Network Requests / Transfer** | `16` / `156.05 KB` | **`7` / `33.72 KB`** | **2.3× / 4.6× less** |
| **RecalcStyleCount** | `5` | **`3`** | **1.7× fewer** |

## 11. Open Architectural Questions & Revision Roadmap

### 11.1 Architectural Decisions Resolved (Draft 0.2)
| ID | Question | Decision |
|---|---|---|
| **OQ-1** | Initial router target | **Resolved:** **Next.js 16 App Router** (`src/app/` or `app/`). |
| **OQ-2** | Compiler implementation language | **Resolved:** **Go (`ncc`)** using `github.com/evanw/esbuild` v0.28.2 for TS type erasure (`JSXPreserve`) & bundling (`microsoft/typescript-go` keeps parser/AST under `internal/`). |
| **OQ-3** | First output milestone | **Resolved:** **Zero-runtime SPA + Vercel Build Output API v3** (`.vercel/output/`), ready for `vercel deploy --prebuilt`. |
| **OQ-4** | Primary validation codebase | In-repo fixture suite (`examples/basic-app`) passing `go test` + compiling in **44ms** to **9.17 KB JS / 0.56 KB CSS**. Next: test against a full real-world Next.js repo. |
| **OQ-5** | Third-party compat strategy | **Resolved (v0.3):** 3-tier dependency classifier (`internal/deps`) + zero-VDOM `react`/`react-dom`/`react/jsx-runtime` aliasing (`@native-next/react-compat`, 100% tree-shaken when unused). |

### 11.2 Living Document Roadmap
- **Draft 0.1 (Current):** Core architecture, lineage synthesis, NN-IR specification, memory model, and risk matrix.
- **Draft 0.2:** Resolve `OQ-1` through `OQ-5`; finalize exact NN-IR JSON/AST schema and hydration marker protocol; lock `@native-next/runtime` public API.
- **Milestone 1 (Phase 1):** Implement and unit-test `@native-next/runtime` (including unmount leak tests and LIS keyed list tests).
- **Milestone 2 (Phase 2):** Vertical-slice `@native-next/compiler` turning Counter + Todo TSX into primitive output with zero `react` imports.
- **Milestone 3 (Phase 3):** `@native-next/next` route manifest, History API router, shims, CSS/Tailwind pipeline, Vercel Build Output API v3 emitter (`.vercel/output/`), and `native-next build` CLI.
- **Milestone 4 (Phase 4):** Dual-target SSG/SSR emitter and marker-based hydration cursor.
- **Milestone 5 (Phase 5):** Publish comparative benchmark report (`Native Next` vs. `next build` + `js-framework-benchmark`).

---

## Changelog

| Version | Date | Summary |
|---|---|---|
| `2.3.0-draft` | 2026-12-20 | Adopted the **strict Go-module stateless adapter architecture** via `go.work`: shared contract module `pkg/adapter` (`Adapter[In, Out]`, `ProjectInput` → `UnderstandingOutput` → `TransformOutput` → `ConstructOutput` → `BundleOutput`) + 4 isolated Go modules (`modules/understand`, `modules/transform`, `modules/construct`, `modules/bundle`) with zero cross-layer imports enforced by Go's module compiler. Wired end-to-end in `internal/build/build.go`; all 6 modules pass and all 3 fixtures compile in **`38–57ms`** to byte-for-byte identical outputs. |
| `2.2.0-draft` | 2026-12-20 | **Removed all manual parsing & lexing** across the compiler: deleted `parseJSXElement`, `parseJSXChildren`, `readQuoted`, `readBalancedBraces`, `splitTopLevel`, `splitTernary`, `mapExprRe`, `staticArrayRe`, `anyHookRe`, `selfTagRe`, `tagRe`, `directiveRe`, `metaTitleRe`, `metaDescRe`, `funcHeaderRe`, `sideImportRe`, `cssClassRe`, JSONC regexes, and all 8 `next.config.*` regexes. Powered 100% by **`github.com/microsoft/TypeScript/tsc`**, **`github.com/tdewolff/parse/v2/css`**, **`github.com/tidwall/jsonc`**, and **`github.com/evanw/esbuild`**. All 6 test packages pass (`internal/compiler` `0.095s`); `examples/real-app` dropped to **`13.69 KB` JS** (**`46ms`**). |
| `2.1.0-draft` | 2026-12-20 | Refactored compiler into **4 explicit, ergonomic layers** orchestrated by `internal/build/build.go`: **Layer 1 `internal/understand`** (official `TypeScript/tsc` AST, `router.Scan`, `deps.Analyze`, `next.config.*` — zero custom parsers), **Layer 2 `internal/transform`** (AST → zero-runtime JS, Qualance coalescing, CSS Modules, RPC stubs, layout-wrapped SSG), **Layer 3 `internal/construct`** (runtime/shims, route wrappers, assets, `entry.js`), and **Layer 4 `internal/bundle`** (built-in `esbuild` → Vercel Build Output API v3). Added structured internal error reporting (`internal/errors`: `NCC-INT-1001`–`9001`) with panic recovery in `cmd/ncc/main.go`. Verified byte-for-byte identical outputs across all 3 fixtures. |
| `2.0.0-draft` | 2026-12-19 | Completed **full compiler migration to Microsoft's official native Go TypeScript/TSX AST** (`github.com/microsoft/TypeScript/tsc` via `scripts/tsshim.go.tmpl` + `internal/compiler/ast_walk.go`). Replaced `funcHeaderRe`, `directiveRe`, `metaTitleRe`, `metaDescRe`, `useServerHeaderRe`, `exportedAsyncFnRe`, and custom `parseJSX` across `compiler.go`, `jsx.go`, `ssr.go`, `coalesce.go`, and `actions.go`. All 5 test packages pass (`internal/compiler` `0.131s`); all 3 fixtures compile to byte-for-byte identical outputs (`real-app` `14.07 KB`, `basic-app` `10.50 KB`, `stress-app` `8.90 KB`). |
| `1.4.0-draft` | 2026-12-19 | Integrated **Microsoft's official native Go TypeScript/TSX AST** (`github.com/microsoft/TypeScript/tsc` `v0.0.0-20261218193212-fa381208a351`) via a thin 38-line `shim/tsshim.go` + gitignored `.tsgo/` staging script (`scripts/setup_tsgo.ps1`) + `go.mod` `replace`. Added `ParseTSX` (`internal/compiler/tsgo_parse.go`) and verified `TestOfficialTSGoASTParse` (**0.00s**). Also added `next/server`, `next/font/local`, `next/font/google`, `tsPathAliasPlugin` for `@/*`, and `*.test.*`/`*.spec.*` exclusion from real-world testing on `D:\Atomity\atomity-product`. |
| `1.3.0-draft` | 2026-12-19 | Added **out-of-order streaming SSR slot replacement** (`window.__nn.swap(sid, tid)` + `internal/vercel/ssr_stream.go`), **dynamic metadata handlers** (`robots.ts` / `sitemap.ts` → Vercel `.func`), and **Tailwind CSS v4 auto-detection** (`internal/build/tailwind.go`). All tests pass across 5 packages. |
| `1.2.0-draft` | 2026-12-19 | Added **real headless Chrome CDP telemetry benchmark** (Section 10.4) comparing Next.js `16.5.3` vs `ncc` `1.1.0-draft`: **3.8× lower JS heap** (`0.57 MB` vs `2.15 MB`), **31× fewer event listeners** (`10` vs `313`), **7.3× less script CPU time** (`1.97 ms` vs `14.29 ms`), **3.4× faster stress loop** (`0.90 ms` vs `3.10 ms`), **+0 leaked DOM nodes**. |
| `1.1.0-draft` | 2026-12-19 | Added **`ncc dev [dir] [port]`** live-reload SSE dev server (`internal/dev/server.go`), **intercepting route** prefix stripping (`(.)`, `(..)`, `(...)`), **Vercel `images` config** emission in `config.json` v3, and **CSS chunk deduplication** (`examples/real-app` CSS `9.56 KB` → `7.62 KB`, `37ms` build; `examples/stress-app` JS `8.91 KB`, `53ms` build). |
| `1.0.0-draft` | 2026-12-19 | Validated full Next.js 16 App Router feature matrix on `examples/stress-app`: **`64ms`** compile, **`8.99 KB` JS / `0.38 KB` CSS**, **`coalesced: 1`** (`<StatusBadge>`), unrolled static loop, `tsconfig.json` `@/*` alias trailing-slash fix, CSS Module scoping, `template.tsx`, `loading.tsx`, `error.tsx`, `(marketing)` route group, `[...path]` catch-all, `robots.txt`, `middleware.ts` Edge `.func`, `route.ts` API `.func`, `'use server'` RPC `.func`, `useReducer`/`useId`/`useEffect` cleanup, and full `next.config.ts` (`headers`/`redirects`/`rewrites`) translation into Vercel `config.json` v3. Fixed multi-child `<body>` unwrapping in `WrapLayoutHTML`. |
| `0.9.0-draft` | 2026-12-19 | Added **Component Template Coalescing ("Qualance")** (`internal/compiler/coalesce.go`): merges pure-static child components into their parent's single hoisted `<template>` and constructor when no dynamic behavior is expected and within DRY budgets (`MaxCoalesceUses = 2`, `MaxCoalesceHTMLBytes = 512`). |
| `0.8.0-draft` | 2026-12-19 | Upgraded hot-path dispatch to **numeric jump tables**: inline event delegator (`window.__nn.h = []`, `data-nn-<ev>="0"`, `h[+id]`, zero `Map` hashing) and static-first route jump table (`routes[routeId]` before falling back to dynamic regex matching). |
| `0.7.0-draft` | 2026-12-19 | Codified **Principle 7: Behavioral Parity, Not Process Parity (Vanilla-Level Performance)**. Fixed synchronous unmount disposal in `each()` (`el.__nnDispose()` + `_c.push(...)` subscriber cleanup) and added O(1) `sig._append` / `sig._remove` direct-DOM list fast paths (inspired by `omegajs-compiled`). All tests pass (`38ms` / `13.87 KB JS` on `examples/real-app`, `40ms` / `10.30 KB JS` on `examples/basic-app`). |
| `0.6.0-draft` | 2026-12-19 | Executed Next.js 16 compliance sprint (Phases A–F): added zero-runtime unmount cleanup scopes (`el.__nnDispose`) & `NN-W001` dep warnings; first-party lowering for `useReducer`, `useId`, `useContext`, `useOptimistic`, `useActionState`; App Router `template.tsx`, `global-error.tsx`, `default.tsx`, parallel `@slot` routes, `robots.txt`/`sitemap.xml`/`icon` metadata files, and `middleware.ts`/`proxy.ts` Edge `.func` bundling; `next/script`, `next/dynamic`, and `next_server.js` (`cookies`, `headers`, `draftMode`, `redirect`, `permanentRedirect`, `notFound`, `cacheTag`, `revalidateTag`, `revalidatePath`, `unstable_cache`); and `next.config.*` `headers` & `trailingSlash`. All Go tests pass (`46ms` / `13.37 KB JS` on `examples/real-app`, `41ms` / `9.86 KB JS` on `examples/basic-app`). |
| `0.5.0-draft` | 2026-12-19 | Added **`tsconfig.json` `@/*` path alias resolution** (`internal/build/tsconfig.go`), **CSS Modules** deterministic scoping (`internal/build/css.go`), **`loading.tsx` / `error.tsx`** route wrapper wiring, **`RootLayout`-wrapped SSG pre-rendering** (`WrapLayoutHTML`), **`'use server'` RPC stub + Vercel `.func` compilation** (`internal/compiler/actions.go`), and **`next.config.{ts,mjs,js}`** (`basePath`, `redirects`, `rewrites`) translation into Vercel `config.json` (`internal/vercel/config.go`). All tests pass; `examples/real-app` compiles in **43ms** (**12.82 KB JS**). |
| `0.4.0-draft` | 2026-12-19 | Implemented **single-handler root event delegation** (`el.$$<ev>` + inline `document` delegator) and **SSR/streaming SSR dynamic handler registry + early-event replay queue** (`window.__nn.reg`, `data-nn-<ev>="hN"`). Reduced `examples/real-app` JS bundle further to **`12.82 KB`** (**38ms** build). |
| `0.3.0-draft` | 2026-12-19 | Added **3-tier dependency classifier** (`internal/deps/resolver.go`), webpack/esbuild-style **`react`/`react-dom`/`react/jsx-runtime` aliasing**, and **zero-VDOM React compat layer** with SVG support (`internal/runtime/react_compat.js`, `jsx_runtime.js`). Verified 0.00 KB tree-shaking overhead and recorded real **Next.js 16.5.3 vs `ncc`** benchmarks (**39ms vs 3,067ms**, **13.03 KB vs 581.75 KB**, 5/5 browser parity checks). Resolved `OQ-5`. |
| `0.2.0-draft` | 2026-12-19 | Added **zero-runtime codegen** (plain `{ v, s: new Set() }` signal objects, inline setter loops, native `<template>` hoisting) and **compile-time static loop unrolling** (Section 4 & Section 5.1.1). Recorded Go + `esbuild` v0.28.2 implementation decisions (`OQ-1`–`OQ-3`) and initial `ncc` benchmark (**44ms**, **9.17 KB JS**, **0.56 KB CSS** on `examples/basic-app`). |
| `0.1.1-draft` | 2026-12-19 | Added **Vercel Build Output API v3** (`.vercel/output/`) emitter architecture (Section 7.4, pipeline diagram, Abstract, and Milestone 3) for day-1 deployment via `vercel deploy --prebuilt`. |
| `0.1.0-draft` | 2026-12-19 | Initial whitepaper draft synthesized from *Framework-Less Web Development — Part 1* and full empirical review of `D:\Projects`. |
