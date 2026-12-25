# `useContext` — React 19 Spec, Current Gaps & Bitmask Cell-Push Design

> Part of the hook-by-hook React 19 AOT compilation & optimization feedback loop (`research/react-19-research/`).
> Builds directly on `useState` (`_d`/`_c`/`_fl`), `useEffect` (`$qp`), and `useMemo` (Phase 1.5 `Object.is` bit-short-circuiting).

---

## 1. Official React 19 `useContext(SomeContext)` & `<SomeContext value={...}>` Contract

| # | Contract | Exact React 19 Behavior |
|---|---|---|
| **1** | **Nearest Ancestor Provider** | `useContext(Ctx)` reads the `value` of the nearest enclosing `<Ctx.Provider value={v}>` or React 19 `<Ctx value={v}>` above the calling component. |
| **2** | **Default Value Fallback** | If no enclosing Provider exists, returns `defaultValue` passed to `createContext(defaultValue)`. |
| **3** | **Nested Provider Shadowing** | Inner `<Ctx value={inner}>` overrides outer `<Ctx value={outer}>` for its subtree; updates to `outer` must **not** trigger consumers inside `inner`. |
| **4** | **`Object.is` Bailout** | Updating a Provider's `value` to an `Object.is`-equal value does **not** notify consumers. |
| **5** | **Bypass Intermediate `React.memo`** | Context updates reach deep consumers even through memoized/static intermediate components that receive no changing props. |
| **6** | **Reactive `useMemo` & `useEffect` Integration** | Context values used in `useMemo(..., [ctx])` or `useEffect(..., [ctx])` (including cleanup snapshots!) behave identically to reactive state/props. |
| **7** | **Destructured Reads** | `const { theme, toggle } = useContext(ThemeCtx)` is idiomatic and ubiquitous. |
| **8** | **Clean Unmount Unsubscription** | Unmounting a consumer immediately removes it from its Provider's subscriber set (zero leaks, zero post-unmount updates). |
| **9** | **Hybrid Interop** | Must work seamlessly across all 4 boundaries: AOT→AOT, AOT→Compat, Compat→AOT, Compat→Compat. |

---

## 2. Audit of Current `ncc` Implementation

1. **`IsPureAOTComponent` (`scripts/tsshim.go.tmpl`):**
   - `useContext` is **NOT** in `builtInAOTHooks` — every component calling `useContext` bails out to Compat mode!
   - On `tests/next-shadcn-admin-dashboard`, this is the **#1 cause** of Compat bailouts (`Sidebar`, `Tabs`, `Select`, `Dialog`, `DropdownMenu`, `Form`, `Tooltip`, `Theme`).
2. **`compiler.go:722` (`case "useContext"`):**
   - Currently emits a **static one-time read** `const val = (Ctx)._value;` — completely non-reactive!
3. **`react_compat.js:962` (`createContext` / `ctx.Provider`):**
   - Supports Compat consumers via `ctx._subsByOwner` + `ctx._ownerStack`, but has **no** `$m` / `$u` update hook for Pure AOT parents — meaning a Pure AOT parent updating `<Ctx.Provider value={state}>` would **destroy and remount `props.children`** instead of pushing the new value in-place!
4. **`FindTopLevelHooks` (`scripts/tsshim.go.tmpl`):**
   - Only extracts `KindIdentifier` and `KindArrayBindingPattern` (`const [a, b] = ...`), not `KindObjectBindingPattern` (`const { theme } = useContext(Ctx)`).

---

## 3. Stage 1 Design: Provider Cell-Push + Bitmask Consumer Slot

### 3.1 Provider Cell (`_cell = { v, s }`) + In-Place `$u` Update
In `react_compat.js` (`createContext`):
- Attach `(ctx as any).__nnNative = true; (ctx as any).$m = { value: 1 };` (and on `ctx.Provider` too!) so Pure AOT parents recognize `<Ctx value={x}>` and `<Ctx.Provider value={x}>` as native prop-push targets and **never tear down/remount children**!
- Each mounted Provider creates a cell `_cell = { v: nextVal, s: new Set() }` and pushes it onto `ctx._cellStack` while rendering `props.children`.
- On update (`_anchor.$u(1)` from a Pure AOT parent, OR re-render from a Compat parent via `ctx._cellByOwner`):
  1. `if (Object.is(_cell.v, nextVal)) return;`
  2. `_cell.v = nextVal;`
  3. Push to every subscriber in `_cell.s`:
     - Pure AOT consumers: invoke `sub(nextVal)` → sets `_n$k = nextVal; if (!_d) $q(_fl); _d |= bit;`
     - Compat consumers: update `inst.ctxSnap` + `_scheduleRerender(inst)`
- Because each Provider instance owns its own `_cell`, **nested Provider shadowing works automatically with zero extra checks** — inner consumers subscribe to the inner `_cell`, outer consumers to the outer `_cell`!

### 3.2 Pure AOT Consumer (`$cx` Runtime Primitive)
In `runtime.js` (10 lines):
```js
export function $cx(ctx, onChange) {
  if (!ctx) return [undefined, null];
  const stack = ctx._cellStack;
  const cell = stack && stack.length > 0 ? stack[stack.length - 1] : null;
  if (!cell) return [ctx._value, null];
  cell.s.add(onChange);
  return [cell.v, () => cell.s.delete(onChange)];
}
```
Compiled Pure AOT consumer:
```ts
// Input:
function ThemeLabel() {
  const theme = useContext(ThemeCtx);
  useEffect(() => {
    log("theme:" + theme);
    return () => log("cleanup:" + theme);
  }, [theme]);
  return <span>{theme}</span>;
}

// Compiled:
function ThemeLabel($p: Record<string, any> = {}, $h?: Element | null) {
  let _d: number = 0; let _fl: () => void = () => {};
  const [_c0, _cu0] = $cx(ThemeCtx, (_x: any): void => {
    if (_d < 0) return;
    _n$0 = _x;
    if (!_d) $q(_fl);
    _d |= 1;
  });
  let theme: any = _c0, _n$0: any = theme;
  // ... template clone + DOM binding + Phase 3 effect with _s_theme snapshot ...
  _el$1.__nnDispose = (): void => {
    _d = -1;
    if (_cu0) _cu0();
    // ... effect cleanup ...
  };
  return _el$1;
}
```
Notice:
- **Zero intermediate tree traversal** — `O(direct consumers of this Provider)`!
- **Exact React 19 batching:** if a Provider updates 2 contexts in one tick (or state + context), both set bits in `_d` and flush in **one single `_fl()`**!
- **Exact `useEffect` cleanup snapshots & `useMemo` chaining:** because `theme` is a regular bitmask slot in `slotByName`, `useMemo(..., [theme])`, `useEffect(..., [theme])`, and `SnapshotEffectCleanup` work **100% automatically**!

### 3.3 Destructured Context (`const { theme, user } = useContext(AppCtx)`)
- Extend `FindTopLevelHooks` to parse `KindObjectBindingPattern` (storing property keys + local names + defaults).
- Lower to an internal context slot `_ctx$0` plus destructured bindings:
  - In Stage 1: `const theme = () => (_ctx$0.theme);` (or bare `let` via Stage 2!).

---

## 4. Stage 2 Design: The Regression Back into `useState` / `useMemo` / `useEffect`

Once Stage 1 `useContext` is verified at 100% parity with React 19:
- **Automatic Context Selector Short-Circuiting (Phase 1.5):**
  - When a component writes `const { theme } = useContext(AppCtx);` (or reads `ctx.theme`), promote `theme` into a **Phase 1.5 cached `bitMemo`** (`if (_c & ctxBit) { const _mv = _ctx$0.theme; if (!Object.is(theme, _mv)) { theme = _mv; _c |= themeBit; } }`)!
  - Now when `AppCtx` updates `{ theme: "dark", count: count + 1 }`, every consumer that only destructures `{ theme }` **bails out in Phase 1.5**: `theme` stays `"dark"`, `themeBit` is **never set**, and **zero DOM writes, zero `useMemo` recomputations, and zero `useEffect` runs occur**!
  - Neither Standard React 19 nor React Compiler can do this without manual selector libraries (`use-context-selector` / Zustand) — in `ncc` it happens **automatically at compile time**!
