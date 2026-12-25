# 03 — True AOT Compilation: Morphing All React 19 Hooks onto One Pure Signal Primitive

## Core Thesis
If `useState()` compiles to **one pure, batched signal primitive** on the Flat State Tree (`$T` — `{ v, n, d, s, e }` with one shared microtask `flush()`), then **almost every other React 19 hook disappears at compile time** — morphed into either **zero bytes** or a direct lowering onto that exact same signal primitive.

---

## How Every React 19 Hook Morphs at Compile Time

| React 19 Hook | Compile-Time Morph onto Pure `$T` Signal | Runtime Cost |
|---|---|---|
| **`useState(init)`** | `$.v[i] = init; set = (x) => $s($, i, x)` *(inline arrow `() => e` unwraps directly to `e`!)* | 1 slot in `$T` |
| **`useCallback(fn, deps)`** | **Erased to `fn`** — setup-once constructor already gives permanent referential stability, and `$g($, i)` always reads live state (zero stale closures!). | **0 bytes** |
| **`useEffectEvent(fn)`** *(19.2)* | **Morphed to `(...a) => untrack(() => fn(...a))`** — reads latest `$g($, i)` without subscribing enclosing effects. | **0 bytes** |
| **`useRef(init)`** | **Morphed to `const r = { current: init }`** — setup-once gives permanent identity. | **0 bytes** |
| **`useMemo(() => e, deps)`** | Cheap expr → inline getter `() => (e)`. Expensive / multi-read → cached derived slot in `$T` subscribed to `deps`. | **0–1 slot** |
| **`useReducer(r, arg, init?)`** | **Morphed to `useState`:** `$.v[i] = init ? init(arg) : arg; dispatch = (a) => $s($, i, p => r(p, a))`. Chained `st.n` gives exact FIFO dispatch batching! | Same as `useState` |
| **`useEffect(fn, deps)`** | `[]` → single mount `queueMicrotask` + `$.c.push(cleanup)`. `[a, b]` → subscribes directly to slots `[0, 1]` in **Phase 3 (post-DOM passive queue)**. Zero runtime `deps` array diffing! | 1 subscriber fn |
| **`useLayoutEffect(fn, deps)`** | Same as `useEffect`, but subscribes to **Phase 2.5 (post-DOM, pre-passive queue)** instead of Phase 3! *(No longer needs to bail out to `react_compat.js`!)* | 1 subscriber fn |
| **`useOptimistic(base, fn?)`** | **Morphed to 1 signal slot + 1 base-sync watcher** (auto-resets to `base` when `base` changes or transition settles). | 1 slot |
| **`useActionState(act, init)`** | **Morphed to 2 signal slots (`state`, `isPending`) + FIFO promise chain** (`_q = _q.then(...)`). | 2 slots |
| **`useId()`** | **Morphed to `":nn" + $.id + "_" + k + ":"`** — zero global counter, guaranteed unique per mounted frame! | **0 bytes** |

---

## Why the One Tiny Requirement on `$s` Matters
For **all 11 morphed hooks above** to have **100% React 19 semantics** without a VDOM or Fiber tree, the underlying `$T` signal primitive only needs **3 tiny properties** (~25 lines in `runtime.js`):
1. **Committed (`v`) vs. Pending (`n`)** — preserves React's render snapshot semantics (`set(c + 1); set(c + 1)` → `1`) while chaining functional updaters & `useReducer` dispatches (`set(c => c + 1); set(c => c + 1)` → `2`).
2. **One shared microtask `flush()`** — automatic batching across all `setState` / `dispatch` calls, zero duplicate DOM work, `Object.is` bailout on revert (`set(1); set(0)` → 0 DOM writes), and trivial `flushSync(fn) = { fn(); flush(); }`.
3. **3-phase flush order:** `Phase 1: commit v=n` → `Phase 2: DOM watchers ($w) & layout effects` → `Phase 3: passive effects ($e)`.

## What Still Stays in `react_compat.js`
Only code we **cannot** compile away:
- Pre-compiled third-party npm packages (`radix-ui`, `recharts`, `@tanstack/react-table`, `zustand`).
- Components with dynamic conditional returns (`if (!ready) return <Spinner />`) or runtime-conditional `use(promise)` / `useContext` trees.
