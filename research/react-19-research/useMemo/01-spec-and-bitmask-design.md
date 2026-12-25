# `useMemo` — React 19 Spec, Current Gaps & Bitmask Phase 1.5 Reduction Design

> Part of the hook-by-hook React 19 AOT compilation & optimization feedback loop (`research/react-19-research/`).
> Builds on `useState` (Phase 1 `_d`/`_c` commit + `$m`/`$u` prop push) and `useEffect` (Phase 3a/3b + `$qp` passive queue).

---

## 1. Official React 19 `useMemo(calculateValue, dependencies)` Contract

| # | Contract | Exact React 19 Behavior |
|---|---|---|
| **1** | **Pure Synchronous Computation** | `calculateValue()` runs synchronously during render on mount and whenever any dependency changes; its return value is cached. |
| **2** | **Single Evaluation per Commit** | Even if the memoized value `x` is read 10 times in JSX, derived expressions, and `useEffect`s, `calculateValue()` runs **at most once** per dependency change. |
| **3** | **Referential Stability (`Object.is`)** | While dependencies are unchanged, `useMemo` returns the **exact same reference** (`x === x`). Critical for `useEffect(..., [cfg])`, `React.memo` children, and `WeakMap` keys. |
| **4** | **Dependency Modes** | • **`[]`**: computed **once** on mount, never recomputed.<br>• **`[a, b]`**: recomputed only when `!Object.is(prev[i], next[i])` for any dep.<br>• **`[obj.id]`** (expression dep): compares evaluated expression via `Object.is`.<br>• **Omitted (`undefined`)**: recomputed on every render/commit. |
| **5** | **Chained Memos (DAG)** | `memoB = useMemo(() => g(memoA), [memoA])` only recomputes if `memoA`'s **output** actually changed (`!Object.is(prevA, nextA)`). |
| **6** | **Flexible Setup Forms** | Supports expression arrows `() => a + b`, block arrows `() => { ...; return res; }`, `function() { ... }`, and function references `useMemo(computeFn, [a])`. |

---

## 2. Audit of Current `ncc` Implementation

In `internal/transform/compiler/compiler.go` (`lowerHookCall`, `case "useMemo"`):

```go
case "useMemo":
    if len(h.Bindings) < 1 || h.Bindings[0] == "" || h.ArrowBody == "" {
        return "", false
    }
    if h.IsBlock {
        eff := tsshim.RewriteBodyIdentifiers(h.ArrowBody, ...)
        return fmt.Sprintf("const %s = () => {\n%s\n};", h.Bindings[0], eff), true
    }
    expr := lctx.rewriteExpr(strings.TrimSpace(h.ArrowBody))
    if lctx.isBitMode() {
        deps := lctx.collectDeps(h.ArrowBody)
        lctx.bit.memoMasks[h.Bindings[0]] = lctx.depsBitmask(deps)
    }
    return fmt.Sprintf("const %s = () => (%s);", h.Bindings[0], expr), true
```

### 6 Real Gaps Today

| # | Gap | Impact |
|---|---|---|
| **G1** | **Zero Caching — Recomputes on Every Read** | `const sorted = useMemo(() => heavySort(items), [items])` compiles to `const sorted = () => heavySort(items)`. Reading `sorted.length`, `sorted[0]`, and `sorted.map(...)` runs `heavySort` **3× on mount and 3× on every update**. |
| **G2** | **Broken Reference Identity (`cfg() !== cfg()`)** | `useMemo(() => ({ theme }), [theme])` allocates a fresh object on every read — breaking `Object.is`, `useEffect(..., [cfg])`, and child prop bailout. |
| **G3** | **Block-Bodied `useMemo` Has `memoMask = 0` (Silent Bug!)** | `if h.IsBlock` returns before setting `lctx.bit.memoMasks[name]`, so JSX and `useEffect` depending on a block-bodied `useMemo` **never update** in bitmask mode! |
| **G4** | **Ignores Explicit Dependency Array (`h.DepExprs`)** | `[]` still recomputes on every read; `[obj.id]` isn't guarded by `Object.is`; `[prop]` isn't wired into `propMemoMasks` / `_el.$u`. |
| **G5** | **Function-Reference `useMemo(computeFn, [a])` Skipped** | `h.ArrowBody == ""` returns `false`, leaving it uncompiled. |
| **G6** | **No Downstream `Object.is` Bailout** | When `const isAdult = useMemo(() => age >= 18, [age])` stays `true` as `age` changes `20 → 21`, downstream DOM updates and `useEffect(..., [isAdult])` still fire unnecessarily. |

---

## 3. Compile-Time Bitmask Phase 1.5 Reduction Design

Because our bitmask pipeline already has **Phase 1** (state commit → `_c`), **Phase 2** (DOM updates), and **Phase 3** (`$qp` passive effects), `useMemo` slots directly into **Phase 1.5** — and unlocks something **even React 19 itself cannot do**: **bare `let` cached values with automatic downstream `Object.is` bit-short-circuiting**.

### Specialization by Dependency Kind

#### 1. Constant Memo: `useMemo(fn, [])`
Computed once on mount, never invalidated, **not even a function**:
```ts
// Input:
const config = useMemo(() => ({ retries: 3 }), []);

// Compiled:
const config: any = ({ retries: 3 });
```
- Zero cache variable, zero bitmask bit, zero function call, exact reference identity `config === config`.

#### 2. State-Dependent Memo: `useMemo(fn, [a, b])` → Allocated Its Own Bit in `_c`!
Instead of a getter function `x()`, `x` becomes a **cached local `let`** that owns bit `memoBit` inside `_c`:
```ts
// Input:
const [age, setAge] = useState(20);
const isAdult = useMemo(() => age >= 18, [age]);
const label = useMemo(() => (isAdult ? "Adult" : "Minor"), [isAdult]);

// Compiled:
let age: any = 20, _n$0: any = age;
// ... setAge sets bit 1 ...
let isAdult: any = (age >= 18);             // owns bit 2 in _c!
let label: any = (isAdult ? "Adult" : "Minor"); // owns bit 4 in _c!

_fl = (): void => {
  if (_d <= 0) return;
  const _dm = _d; _d = 0;
  let _c = 0;
  // Phase 1: atomic state commit
  if ((_dm & 1) && !Object.is(age, _n$0)) { age = _n$0; _c |= 1; }
  if (!_c) return;

  // Phase 1.5: topological cached memo recomputation + Object.is short-circuit!
  if (_c & 1) {
    const _mv$0 = (age >= 18);
    if (!Object.is(isAdult, _mv$0)) { isAdult = _mv$0; _c |= 2; }
  }
  if (_c & 2) {
    const _mv$1 = (isAdult ? "Adult" : "Minor");
    if (!Object.is(label, _mv$1)) { label = _mv$1; _c |= 4; }
  }

  // Phase 2: DOM updates (only fires if bit 4 actually flipped!)
  if (_c & 4) _u$1(_c);

  // Phase 3: passive effects (only fires if bit 2 or 4 actually flipped!)
  ...
};
```
**Trace `setAge(21)`:**
1. Phase 1 commits `age = 21`, sets `_c = 1`.
2. Phase 1.5 checks `_c & 1`, evaluates `21 >= 18` (`true`), sees `Object.is(true, true) === true` → **does NOT set bit `2`!**
3. `label` (`_c & 2`) is **skipped**!
4. Phase 2 DOM update (`_c & 4`) is **skipped**!
5. Phase 3 `useEffect(..., [isAdult])` is **skipped**!
6. And everywhere in the component, `isAdult` and `label` are **direct `let` reads** (zero `isAdult()` function calls, exact `Object.is` reference stability!).

#### 3. Prop-Dependent & Mixed Memos: `useMemo(fn, [propA])` or `useMemo(fn, [stateA, propA])`
- Gets a bit in `_m` (inside `_el.$u(_m)`) AND/OR a bit in `_c` (inside `_fl()`).
- When `_el.$u(_m)` receives `propBit(propA)`:
  1. Recomputes the memo in Phase 1.5 of `$u`.
  2. If `!Object.is(prev, next)`, updates `let x = next` and ORs `x`'s prop-memo bit into `_m` so downstream prop DOM updates and `_fle` passive effects fire — and **bails out completely** if `Object.is` is true!

#### 4. Expression-Dep Memos: `useMemo(fn, [profile.id])`
- Reuses the exact same scalar `let _md$K: any;` `Object.is` guard we built for `useEffect`:
  - Gated by root state/prop bitmask (`_c & profileBit`), then checks `!Object.is(_md$K, profile.id)` before running `calculateValue()`!

#### 5. Omitted Deps: `useMemo(fn)` (no 2nd arg)
- Recomputes on every non-zero `_c` (in `_fl`) and every non-zero `_m` (in `_el.$u`), still with `!Object.is` short-circuiting downstream!

---

## 4. Feedback Loop with `useState`, `useEffect` & `useCallback`

1. **Amplifies `useState`:** Expensive derived computations (sorting, filtering, object creation) now execute **once per commit** instead of once per read, and downstream DOM/effects bail out automatically on `Object.is` equality.
2. **Amplifies `useEffect`:** `useEffect(..., [memoObj])` now receives a **stable object reference** and triggers on the memo's exact bit — never over-firing on unrelated state or equal memo outputs!
3. **Unlocks `useCallback` for free:** `useCallback(fn, deps)` is literally `useMemo(() => fn, deps)` — though in setup-once AOT, because state vars are direct `let` bindings, `useCallback((x) => fn(count, x), [count])` only needs to allocate a new closure identity if a caller actually compares function identity (e.g. passing to a `React.memo` Compat child or `useEffect(..., [cb])`).

---

## 5. Open Design Questions to Discuss Before Implementation

1. **30-Bit Budget (`slots + cachedMemos <= 30`):**
   - A 32-bit JS signed int gives us 30 safe positive bits (`1 << 0` .. `1 << 29`).
   - If a component has e.g. 5 `useState` + 8 `useMemo` = 13 bits, everything fits cleanly in one 32-bit int!
   - If `totalStateSlots + totalMemos > 30`, we simply fall back gracefully (either keep extra memos as un-allocated getters or fall back to `$f`).
2. **Eager (Phase 1.5) vs. Lazy (on-read) Recomputation:**
   - **Eager Phase 1.5** (proposed above): matches React 19's exact semantics (runs synchronously during commit, enables `!Object.is` bit-short-circuiting for downstream DOM + `useEffect`, and lets `x` be a bare `let` variable with zero function-call overhead).
   - **Edge case:** What if a `useMemo` is inside a component where a conditional branch hides its JSX consumer? In React 19, `useMemo` *still* runs eagerly during render even if its result isn't rendered in that branch — so **Eager Phase 1.5 is 100% React 19 compliant!**
3. **Should we keep Pass 1.5 auto-lifted derived `const`s (`const sum = a + b;`) as getters `() => (a + b)` while giving explicit `useMemo` cached `let` + Phase 1.5 bits?**
   - **Yes!** Cheap derived expressions like `const isComplete = code.length === 6;` are faster as inline getters (zero extra bit, zero `Object.is` check, zero `let` slot), whereas explicit `useMemo(...)` signals either expensive computation or required reference stability — so giving explicit `useMemo` full Phase 1.5 caching + `Object.is` bit-short-circuiting is the ideal split!
4. **Hook Lab Expansion:**
   - Add `useMemoSuite.tsx` (testing single-eval count, reference stability `cfg === cfg`, block-bodied `useMemo`, `[]` constant memo, `[prop]` memo, `[obj.id]` expression dep memo, chained `memoA → memoB` `Object.is` bailout, `useMemo` + `useEffect` conjunction) AND a **3-way stress workload** (Standard React 19 vs. Optimized React 19 vs. NCC AOT) for expensive `useMemo` + downstream `Object.is` bailout!
