# `useState()` — React 19 Expectations, Spec & Native Next (`$T`) Analysis

> Reference: [react.dev/reference/react/useState](https://react.dev/reference/react/useState)
> Audited against: `internal/transform/compiler/compiler.go`, `internal/construct/runtime/runtime.js`, `internal/construct/runtime/react_compat.js`

---

## 1. What a React 19 Component Expects from `useState`

When a developer writes a React 19 component using `useState`, they rely on **10 concrete behavioral contracts**:

### Contract 1 — Signature & Initialization
- `const [state, setState] = useState(initialState)`
- `initialState` can be:
  1. Any value (`0`, `""`, `null`, `undefined`, `{ ... }`, `[ ... ]`).
  2. A **lazy initializer function** (`useState(() => compute())` **or** `useState(createInitialState)` where `createInitialState` is a function identifier!).
     - React checks `typeof initialState === "function"` at runtime on mount and calls `initialState()` **exactly once** (never on re-renders).
     - To store a function *itself* as state, the developer passes `useState(() => myFn)` (so calling the initializer returns `myFn`).
  3. Omitted (`useState()`) → initializes to `undefined`.

### Contract 2 — Destructuring & Call Forms
Components in the wild use all 5 syntactic forms:
1. `const [count, setCount] = useState(0)` (standard 2-binding)
2. `const [config] = useState({ a: 1 })` (1-binding, no setter — very common, e.g. `RecentCustomersTable`!)
3. `const [, forceTick] = useState(0)` (elided state binding, setter only)
4. `const [count, setCount] = React.useState(0)` (namespace-qualified)
5. `const stateTuple = useState(0)` (un-destructured tuple `[0]`/`[1]`)

### Contract 3 — Setter Overloads (Direct Value vs. Functional Updater)
- `setState(nextValue)`: replaces state with `nextValue`.
- `setState((prev) => nextValue)`: receives the **latest queued pending state** (not necessarily the stale render snapshot!), allowing chained updates:
  ```tsx
  setCount(c => c + 1); // 0 -> 1
  setCount(c => c + 1); // 1 -> 2
  setCount(c => c + 1); // 2 -> 3
  ```
- Mixed direct + updater in one handler:
  ```tsx
  setCount(count + 5);  // queues 0 + 5 = 5
  setCount(c => c + 1); // queues 5 + 1 = 6
  setCount(42);         // queues 42 -> final state is 42
  ```

### Contract 4 — Render Snapshot Semantics
Inside a single event handler (or render), reading `count` after calling `setCount(count + 1)` **still returns the snapshot value from that render**, NOT the newly queued value:
```tsx
function handleClick() {
  setCount(count + 1); // count is 0 -> queues 1
  console.log(count);  // MUST still log 0!
  setCount(count + 1); // count is still 0 -> queues 1 (NOT 2!)
}
```
Only `setCount(c => c + 1)` sees the queued pending value `1`.

### Contract 5 — Automatic Batching & Glitch-Free Updates (React 18/19)
- In React 19, **all** `setState` calls within the same synchronous tick — whether inside React event handlers, native `addEventListener`, `setTimeout`, `Promise.then`, or `async/await` — are **automatically batched** into a single commit.
- A DOM node or effect reading both `firstName` and `lastName` must **never** observe a torn/glitchy intermediate state (`("Ada", oldLastName)`):
  ```tsx
  setFirstName("Ada");
  setLastName("Lovelace");
  // Watcher reading `${firstName} ${lastName}` runs ONCE with "Ada Lovelace".
  ```
- `flushSync(() => { setCount(1); })` explicitly opts *out* of batching and flushes the DOM synchronously before `flushSync` returns.

### Contract 6 — `Object.is` Equality Bailout
- If `Object.is(prevState, nextState)` is `true`, **no re-render / watcher notification occurs**:
  - `Object.is(NaN, NaN) === true` → bails out (unlike `===`).
  - `Object.is(+0, -0) === false` → updates (unlike `===`).
  - Mutating an object/array in place (`arr.push(1); setArr(arr)`) bails out because reference identity is unchanged.

### Contract 7 — Setter Referential Stability
- `setState` has the **exact same function reference** for the entire lifetime of the component instance.
- Passing `setState` into `useEffect(..., [setState])`, `useCallback`, or `React.memo` children must never trigger spurious re-runs.

### Contract 8 — Post-Commit Effect Ordering
- State updates commit to the DOM **before** `useLayoutEffect` runs, and `useLayoutEffect` runs **before** `useEffect` (passive effects).
- `useEffect` must NEVER run synchronously in the middle of an event handler before the DOM has updated.

### Contract 9 — Safe Post-Unmount Calls & Reset on Key Change
- Calling `setState` after a component has unmounted (e.g., from a resolving `fetch`) is a **silent no-op** (zero errors, zero memory leaks).
- Changing a component's `key` prop unmounts the old state frame (`$d`) and mounts a fresh state frame with `initialState`.

### Contract 10 — Calling `setState` During Render (Adjusting State on Prop Change)
- React 19's official pattern for resetting state when a prop changes without `useEffect`:
  ```tsx
  const [prevId, setPrevId] = useState(id);
  const [draft, setDraft] = useState("");
  if (id !== prevId) {
    setPrevId(id);
    setDraft("");
  }
  ```
- React immediately re-runs the component render synchronously (up to 25 iterations) before committing to the DOM.

---

## 2. How `ncc` Handles `useState` Today — Exact Audit & Gaps

| Contract | AOT (`compiler.go` + `runtime.js` `$T`) | Compat (`react_compat.js`) | Gap Severity |
|---|---|---|---|
| **1. Lazy initializer `useState(fnRef)`** | Only calls `init()` if AST sees inline arrow/fn (`h.FirstArgIsFunc`); fails if `useState(createInitial)` passes a function variable! | Works (`typeof init === "function" ? init() : init`). | **High** |
| **2. All 5 destructuring forms** | `compiler.go:347` skips 1-binding `const [x] = useState(0)` and elided `const [, setX] = useState(0)`! | Works for all 5 forms. | **High** |
| **3. Direct vs. functional updater** | Works (`typeof next === "function" ? next(val) : next`). | Works. | **Pass** |
| **4. Render snapshot semantics (`setCount(c+1); setCount(c+1)`)** | **BROKEN:** `$s` mutates `$.v[i]` immediately, so second `$g($, i)` reads `1` instead of `0` → produces `2` instead of `1`! | **Works** (render snapshot `h.v` is read during render, though `setCount(c => c + 1)` reads `h.v` directly!). Wait: in `react_compat.js:1070`, `h.v = nv` ALSO mutates immediately, which works for `count` (captured local var in render closure) AND `c => c + 1`! | **High (AOT)** |
| **5. Automatic batching & glitch-free flush** | **BROKEN:** `$s` notifies all watchers synchronously per call (ignores `batchDepth`!), causing torn intermediate DOM states and redundant DOM writes. | **Works** (`_scheduleRerender` batches via `queueMicrotask`). | **High (AOT)** |
| **6. `Object.is` bailout** | **Pass** (`runtime.js:67`). | **Pass** (`react_compat.js:1071`). | **Pass** |
| **7. Setter referential stability** | **Pass** (constructor runs once, `setCount` created once). | **Pass** (`h.set` created once on mount). | **Pass** |
| **8. Post-commit effect ordering** | **BROKEN:** `$e` subscribes directly to `frame.s`, running synchronously during `$s` alongside DOM watchers! | **Pass** (`_layoutEffectQueue` → `_passiveEffectQueue`). | **High (AOT)** |
| **9. Post-unmount safety** | **Missing guard:** `$s` does not check `if (frame._disposed) return;`. | **Pass** (`_scheduleRerender` checks `inst.disposed`). | **Medium (AOT)** |
| **10. `setState` during render** | Bails out / not supported in setup-once AOT (only runs once). | **Partial:** `_scheduleRerender` queues a microtask instead of re-running synchronously during render. | **Medium** |

---

## 3. How `useState` Should Work in Native Next's Flat State Tree (`$T`)

We can achieve **100% React 19 `useState` parity** in `$T` **without VDOM and without losing AOT speed** by making `$s` a **two-phase queued microtask commit**:

1. **Pending Queue per `(frame, idx)`:**
   - When `$s(frame, idx, next)` is called:
     - If `frame._disposed`, return immediately.
     - Push `next` onto a lightweight pending queue for `(frame, idx)` (do **NOT** mutate `frame.v[idx]` yet!).
     - Schedule a single shared `queueMicrotask(_flushStateTree)` (or drain immediately inside `flushSync()`).
   - **What this gives us for FREE:**
     - **Snapshot semantics (Contract 4):** Inside an event handler, `$g($, 0)` keeps reading `frame.v[0]` (`0`) until the microtask flushes — so `setCount(count + 1); setCount(count + 1);` produces **`1`**, while `setCount(c => c + 1); setCount(c => c + 1);` chains `0 → 1 → 2` during flush!
     - **Automatic batching & glitch-free updates (Contract 5):** `setFirstName("Ada"); setLastName("Lovelace");` commits BOTH `frame.v[0]` and `frame.v[1]` first, collects the deduplicated union of subscribed DOM watchers (`Set`), and runs each watcher **ONCE** with the consistent new state!
     - **Post-commit effect ordering (Contract 8):** Separate `frame.s` (DOM watchers `$w`) from `frame.e` (passive effects `$e`). `_flushStateTree` commits all values → runs all dirty DOM watchers (`$w`) → then runs all dirty passive effects (`$e`)!
     - **`flushSync(fn)`:** Runs `fn()`, then synchronously calls `_flushStateTree()` + Compat `_flushPendingRerenders()`!
2. **Compiler Lowering Fixes (`compiler.go`):**
   - **Lazy initializer:** Emit `typeof (init) === "function" ? (init)() : (init)` whenever `init` is not statically known to be a non-function literal (number, string, boolean, object/array literal, `null`, `undefined`), so `useState(createInitialTodos)` works identically to `useState(() => createInitialTodos())`!
   - **All 5 destructuring forms:** Support 1-binding (`const [x] = useState(0)`), elided first binding (`const [, setX] = useState(0)`), and `React.useState(...)`.
   - **Render-phase `setState` detection:** If `IsPureAOTComponent` sees a top-level `if (...) { setX(...) }` calling a state setter during render, bail out cleanly to `react_compat.js` (where we add React's synchronous render-phase retry loop up to 25 iterations).
