# `useEffect` — React 19 Spec, Current Gaps & Compile-Time Bitmask Reduction Design

> Part of the hook-by-hook React 19 AOT compilation & optimization feedback loop (`research/react-19-research/`).
> Builds directly on the 32-bit dirty bitmask (`_d` / `_c` / `_fl`) and static prop-bitmask push (`Comp.$m` / `_el.$u`) introduced in `useState/`.

---

## 1. Official React 19 `useEffect(setup, dependencies?)` Contract

| # | Contract | Exact React 19 Behavior |
|---|---|---|
| **1** | **Post-Commit Timing** | Runs asynchronously **after** DOM mutations are committed (and after `useLayoutEffect`), never during render, and **never on SSR**. |
| **2** | **3 Dependency Modes** | • **Omitted (`undefined`)**: runs after mount AND after **every** commit (any state or prop update).<br>• **Empty (`[]`)**: runs **once** on mount; cleanup runs **once** on unmount.<br>• **List (`[a, b, ...]`)**: runs on mount + whenever `!Object.is(prev[i], next[i])` for any entry `i`. |
| **3** | **Batch Cleanup-Before-Setup Order** | When multiple effects in a component (or tree) re-run on the same commit, React executes **all** previous cleanups first (`cl1(); cl2();`), then **all** new setups (`ef1(); ef2();`). |
| **4** | **Cleanup Closure Snapshot** | A cleanup function returned by `setup` closes over the **old** render's state/prop values — **not** the newly committed values that triggered the re-run. |
| **5** | **Expression / Property Dependencies** | `[user.id]` or `[count > 0]` compares the evaluated expression via `Object.is`, not the container object identity. If `user` changes reference while `user.id` stays `42`, the effect does **not** re-run. |
| **6** | **Unmount Safety** | If a component unmounts **before** its initial mount microtask runs, `setup` must **not** fire. If mounted, every returned cleanup function runs on unmount. |
| **7** | **Flexible Setup Forms** | `setup` may be a block arrow `() => { ... }`, an expression arrow `() => doThing()`, a `function() { ... }`, or a function reference `useEffect(syncFn, [a])`. |
| **8** | **Strict Cleanup Return** | Only a returned `function` is invoked as cleanup (`undefined` / non-functions are ignored). |
| **9** | **State Updates Inside `useEffect`** | Calling `setState(...)` inside a passive effect schedules a follow-up flush cleanly (never dropped or infinitely looped if `Object.is` bails out). |

---

## 2. Audit of Current `ncc` Implementation

In `internal/transform/compiler/compiler.go` (`lowerHookCall`, `case "useEffect"`):

```go
case "useEffect":
    if len(h.Args) < 1 || !h.IsBlock {
        return "", false
    }
    ...
```

### Gaps Identified Today

| # | Gap | Impact |
|---|---|---|
| **G1** | **Mutated-`let` Cleanup Snapshot Bug** | In `_fl()`, Phase 1 mutates `roomId = _n$0` *before* Phase 3 calls `_ef$1()`. Inside `return () => disconnect(roomId)`, `roomId` already holds the **new** value instead of the **old** value. |
| **G2** | **Prop-Dependent Effects Never Re-Run** | `mask := lctx.depsBitmask(subDeps)` only ORs local `useState` bits. `useEffect(() => { ... }, [userId])` gets `mask == 0` and never hooks into `_el.$u(_m)`. |
| **G3** | **Omitted Deps (`!h.HasDeps`) Uses Static Body Scan** | Falls back to `collectDeps(h.ArrowBody)` instead of re-running on *every* state/prop commit. |
| **G4** | **Expression / Property Deps (`[user.id]`) Ignored** | `h.DepNames` only captures bare identifiers; member expressions or derived expressions in `[...]` are dropped or over-triggered without `Object.is` comparison. |
| **G5** | **Non-Block Setups Silently Skipped** | `if !h.IsBlock { return "", false }` leaves `useEffect(() => log(x), [x])` and `useEffect(syncFn, [x])` uncompiled. |
| **G6** | **Interleaved Multi-Effect Cleanup & Setup** | Currently `_ef$1()` runs `cl1(); setup1();` before `_ef$2()` runs `cl2(); setup2();`, violating React 19's all-cleanups-before-all-setups rule. |
| **G7** | **Stateless `useEffect` Components Allocate `$f()`** | `lctx.bit.enabled` is only true when `totalStateSlots >= 1`, so a component with `0` `useState` + `1` `useEffect` still imports `$f`, `$d`, `$e`. |

---

## 3. Compile-Time Bitmask Reduction Design

Instead of a uniform runtime wrapper (`$e($, [slots], fn)`), the compiler specializes each `useEffect` at compile time along **four orthogonal axes**:

### Axis 1: Cleanup Presence & Snapshot Analysis (via `tsgo` AST)

1. **No `return` statement at top level of `setup`** *(~70% of real-world effects — `document.title`, `localStorage`, analytics, DOM focus)*:
   - Emit **zero** cleanup variable, **zero** `typeof === "function"` check, **zero** `try/catch`, **zero** dispose entry!
   ```ts
   // Input:
   useEffect(() => { document.title = String(count); }, [count]);

   // Compiled:
   const _ef$1 = (): void => { document.title = String(count); };
   // In _fl() Phase 3b:
   if (_c & 1) _ef$1();
   ```
2. **Has `return` statement(s) in `setup`:**
   - Emit `let _ef$1_c: any;` + a dedicated cleanup helper (or inline guard).
   - **Targeted Snapshot Capture:** Walk ONLY the AST of returned cleanup function(s) to find referenced local bitmask state vars (or destructured props).
     - If the cleanup references **zero** mutable state/prop vars (e.g., `const id = setInterval(...); return () => clearInterval(id);`), emit **zero** snapshot locals!
     - If the cleanup references `roomId` (e.g., `return () => disconnect(roomId);`), emit a single `const _s_roomId = roomId;` at setup entry and rewrite `roomId` inside the cleanup body to `_s_roomId`:
     ```ts
     let _ef$1_c: any;
     const _ef$1 = (): void => {
       const _s_roomId = roomId;
       _ef$1_c = (() => {
         connect(roomId);
         return () => disconnect(_s_roomId);
       })();
     };
     ```
     Now `disconnect` receives the **exact old `roomId`**, while Phase 3 still runs **strictly after Phase 2 DOM updates**.

---

### Axis 2: Dependency Classification

| Dependency Form | State Mask (`_c`) | Prop Mask (`_el.$u`) | Runtime Guard |
|---|---|---|---|
| **`[]`** (mount-only) | `0` (omitted from `_fl`) | `0` (omitted from `$u`) | None — runs once in mount `queueMicrotask(() => { if (_d >= 0) ... })`. |
| **`[a, b]`** (bare state vars / state memos) | `bit(a) \| bit(b)` | `0` | None — Phase 1 already checked `!Object.is`. |
| **`[propA]`** (bare props / prop memos) | `0` | `propBit(propA)` | Optional `Object.is` guard on `$p.propA` (since parent pushes prop bitmask before comparing). |
| **`[a, propA]`** (mixed state + prop) | `bit(a)` | `propBit(propA)` | Guard prop side or run unified `_ef$N`. |
| **`[user.id, items.length]`** (expression deps) | `depsBitmask(expr)` | `propMask(expr)` | Single scalar `let _ed$N: any;` with `!Object.is(_ed$N, _v)` check (zero dep array). |
| **Omitted (`undefined`)** | `-1` (any non-zero `_c`) | `-1` (any non-zero `_m`) | None — runs on every commit. |

---

### Axis 3: 3-Phase Commit & All-Cleanups-Before-All-Setups

```ts
_fl = (): void => {
  if (_d <= 0) return;
  const _dm = _d; _d = 0;
  let _c = 0;
  // Phase 1: atomic Object.is commit
  if ((_dm & 1) && !Object.is(a, _n$0)) { a = _n$0; _c |= 1; }
  if ((_dm & 2) && !Object.is(b, _n$1)) { b = _n$1; _c |= 2; }
  if (!_c) return;

  // Phase 2: static DOM updates
  if (_c & 1) _u$1();
  if (_c & 2) _u$2();

  // Phase 3a: ALL dirty effect cleanups first
  if ((_c & 1) && typeof _ef$1_c === "function") { try { _ef$1_c(); } catch {} _ef$1_c = null; }
  if ((_c & 3) && typeof _ef$2_c === "function") { try { _ef$2_c(); } catch {} _ef$2_c = null; }

  // Phase 3b: ALL dirty effect setups second
  if (_c & 1) _ef$1();
  if (_c & 3) _ef$2();
};
```

And on unmount:
```ts
_el$1.__nnDispose = (): void => {
  _d = -1;
  if (typeof _ef$1_c === "function") { try { _ef$1_c(); } catch {} _ef$1_c = null; }
  if (typeof _ef$2_c === "function") { try { _ef$2_c(); } catch {} _ef$2_c = null; }
};
```

---

### Axis 4: Zero-Frame Stateless `useEffect` Components

When a Pure AOT component has `0` `useState` hooks and `≥ 1` `useEffect` hooks:
- Enable bitmask lifecycle (`let _d: number = 0;` — acts solely as an alive/unmounted flag `_d >= 0` / `_d = -1`).
- Skip emitting `_fl` entirely when `len(slots) == 0`!
- Mount effects still run in `queueMicrotask(() => { if (_d >= 0) { ... } });`.
- Prop-dependent effects hook directly into `_el.$u(_m)` + `(Comp as any).$m = { ... }`.
- **Result:** Zero `$f()`, zero `$e()`, zero `$d()`, zero `$q()` imports!

---

## 4. Positive Feedback Loop with Other Hooks

1. **Feeds back into `useState`:**
   - Components with `useState` + `useEffect` no longer need `$e` or `$f`.
   - When a `useState` slot is ONLY read inside `useEffect` (not JSX), Phase 2 has zero `_u$N` calls for that bit — it jumps straight to Phase 3.
2. **Unlocks `useLayoutEffect` next:**
   - `useLayoutEffect` is the **exact same bitmask mechanism**, just placed in **Phase 2.5** (synchronous right after Phase 2 DOM updates, before passive Phase 3) and run synchronously on mount instead of inside `queueMicrotask`.
   - Allowing `useLayoutEffect` in `IsPureAOTComponent` will pull a large wave of Radix / shadcn / layout-measuring components out of Compat into Pure AOT.
3. **Unlocks `useEffectEvent` (React 19.2):**
   - Because state variables are direct local `let` bindings in bitmask mode, `const onEvent = useEffectEvent((x) => log(count, x))` compiles directly to `const onEvent = (x) => log(count, x);` — always reading the latest `count` with **zero** reactive bitmask dependency and **zero** ref wrapper!

---

## 5. Open Design Questions to Discuss Before Implementation

1. **Prop-Triggered Effects (`_el.$u(_m)`) — Synchronous vs. Microtask?**
   When a parent's `_fl()` runs Phase 2 (`_last.$u(_pm)`), the parent is *still in Phase 2* (updating DOM).
   - If the child's prop-dependent `useEffect` ran synchronously inside `_el.$u(_pm)`, it would run *during* the parent's DOM update phase (like `useLayoutEffect`).
   - Instead, `_el.$u(_pm)` can either push the child's effect flush into `$q(...)` (so it runs right after the parent finishes Phase 2/3 in the same microtask drain) OR set a child `_ep |= _pm` bit and call `$q(_fle)`.
   - Bonus: `_ep` + `$q(_fle)` automatically **coalesces** multiple prop pushes in the same tick AND runs **after** DOM updates!

2. **Prop-Only `Object.is` Bailout in Child Effects:**
   When a parent has `<Child a={a} b={b} />` and pushes `_pm = (Child.$m.a | Child.$m.b)` whenever *either* `a` or `b` changes, a child effect `useEffect(..., [a])` could be triggered even if only `b` changed — **unless** either:
   - **(Option A — Exact Parent Push):** Parent computes per-prop mask `((_c & 1 ? Child.$m.a : 0) | (_c & 2 ? Child.$m.b : 0))`!
   - **(Option B — Child Guard):** Child caches `let _pa = $p.a;` and checks `!Object.is(_pa, $p.a)`.
   - Notice **Option A** makes **BOTH** DOM updates AND `useEffect` in `Child` 100% exact with zero extra variables in `Child`!

3. **Should `useEffect` with `setState` inside it be guarded against infinite loops?**
   - In our `$q(_fl)` queue (`runtime.js`), if an effect in Phase 3 calls `setCount(count + 1)`, `_d` was already reset to `0` in Phase 1, so `setCount` sets `_d |= 1` and calls `$q(_fl)` which runs in the next iteration of `$fl()`'s `while` loop — matching React's re-flush!
   - Should we add a simple `MAX_FLUSH = 50` loop guard inside `$fl()` in `runtime.js` (matching React's `"Maximum update depth exceeded"` error) so an accidental `useEffect(() => setCount(c => c + 1))` fails fast instead of hanging the tab?

4. **Scope of this pass:**
   - Should we implement **pure `useEffect` first** (all 7 gaps + Option A exact parent prop push + `$fl()` loop guard), verify & benchmark, and then tackle **`useLayoutEffect` + `useEffectEvent`** right after — or bundle `useLayoutEffect` in the same pass?
