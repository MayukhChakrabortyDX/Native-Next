# React 19 `useSyncExternalStore` — Spec & Bitmask AOT Design

## 1. Current State (Verified)

| File | Current `useSyncExternalStore` / `useContext` status |
| --- | --- |
| `scripts/tsshim.go.tmpl` | `isSupportedHook` (L1152–1157) has `useContext`, **missing** `useSyncExternalStore`. `FindTopLevelHooks` (L1227) only allows `ObjectBindingPattern` for `useContext` and `useMemo`. `IsPureAOTComponent` `builtInAOTHooks` (L2304–2320) has `useContext`, **missing** `useSyncExternalStore` — so any Zustand / TanStack / `matchMedia` component is currently rejected from Pure AOT. |
| `internal/transform/compiler/compiler.go` | No `case "useSyncExternalStore":` in Pass 0 (`totalStateSlots`, L400), Pass 1 (`slot` allocation, L602), or Pass 2 (lowering, L874). `useContext` is the exact template: bit slot + `$cx` + `lctx.bit.disposes` + dynamic `bitMemo` + destructured `_ctx$N` Phase 1.5 promotion. |
| `internal/transform/compiler/bitmask.go` | `bitState` already supports `slots`, `slotByName`, `memos` (Phase 1.5 `Object.is`), `usedCtxSlots` (reusable or parallel `usedSesSlots`), `disposes`, `hasPropMemos()`. |
| `internal/construct/runtime/runtime.js` | Has `$cx(ctx, onChange)` (L243–250), `$q(fn)` (L258), `$fl()` (L287). No `$ses` helper yet. |
| `internal/construct/construct.go` | Ambient decls have `$cx` (L652), `$q` (L650), `$fl` (L659), `$flSync` (L660), `useSyncExternalStore: any` (L769). No `$ses` decl yet. |
| `internal/construct/runtime/react_compat.js` | `useSyncExternalStore` (L1329–1379) already works in the compat path: `readSnap(gs, gss)` picks `getServerSnapshot` when `typeof document === "undefined"`, subscribes via `subFn`, compares with `!Object.is(next, h.v)`, resubscribes when `subscribe` identity changes, and cleans up via `inst.unsubs`. Note: currently L1347 checks `typeof document === "undefined"` inside the `onStoreChange` callback too, and L1353–1358 guards `h.unsub === u` on unmount. |
| `internal/construct/runtime/rsc_server.js` | `useSyncExternalStore(_sub, getSnap, getServerSnap)` (L146–149) already calls `getServerSnap()` if it is a function, else `getSnap()`. **No edit needed.** |

---

## 2. Official React 19 Spec & Bitmask Semantics

Signature:
```ts
const snapshot = useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot?)
```

1. **Initial synchronous read:** On mount, call `getSnapshot()` synchronously (or `getServerSnapshot()` during SSR/hydration if provided and `typeof document === "undefined"`).
2. **Subscription & cleanup:** Call `const unsub = subscribe(onStoreChange)` and register cleanup `if (typeof unsub === "function") unsub()` on `lctx.bit.disposes` (runs in `__nnDispose` after `_d = -1` and ref detach). Guard against unmount: `if (_d < 0) return;` inside `onStoreChange`.
3. **Store change callback (`onStoreChange`):**
   - Re-read `const _nv = _gs()`.
   - Compare against the **committed** value `cur` (not `_n$i` if a flush hasn't happened yet, or read `_n$i`? React 19 checks against the latest rendered snapshot `cur`; if `onStoreChange` fires twice with A → B → A before microtask flush, Phase 1's `if ((_dm & bit) && !Object.is(cur, _n$i))` already bails out cleanly!).
   - Commit into the pending slot:
     ```ts
     if (_d < 0) return;
     const _nv = _gs();
     if (!Object.is(cur, _nv)) { _n$i = _nv; if (!_d) $q(_fl); _d |= bit; }
     ```
   - Note: if `cur` is updated from `A` to `B` and reverted to `A` before `$fl()` drains:
     - First call: `!Object.is(A, B)` → `_n$i = B; $q(_fl); _d |= bit;`
     - Second call: `!Object.is(A, A)` is false → `_n$i` stays `B` unless we reset `_n$i = _nv` when `(_d & bit)` is already set!
     - **Important nuance:** Always update `_n$i = _nv` when `(_d & bit) || !Object.is(cur, _nv)` so that a revert A → B → A sets `_n$i = A`, allowing Phase 1's `Object.is(A, A)` check to bail out with zero DOM work and zero effect fires!
4. **Dynamic `subscribe` or `getSnapshot`:**
   - Example: `useSyncExternalStore(subFor(id), () => store.get(id))` where `id` is a prop or state.
   - Track `depState = depsBitmask(collectDeps(rawSub) + collectDeps(rawSnap))` and `depProp = propMaskForExpr(rawSub) | propMaskForExpr(rawSnap)`.
   - Split cleanly:
     - `subDeps = depsBitmask(collectDeps(rawSub)) | propMaskForExpr(rawSub)`: when `subscribe` deps change (or `!Object.is(prevSub, nextSub)`), unsubscribe the old `uVar` and re-subscribe with the new `subscribe` fn.
     - `snapDeps`: when `getSnapshot` deps change, re-read `_gs()` synchronously inside Phase 1.5 (`bitMemo`) and OR `sl.bit` into `_c` (and `ownProp` into `_m` if prop-dependent) if `!Object.is(cur, _nv)`.
   - Keep `curGs` in a mutable `let` (or re-bind arrow) so `onStoreChange` **always** reads the latest `getSnapshot` closure (avoiding stale closure reads when `id` changes between renders/flushes).
5. **Destructured snapshot (`const { a, b = def, ...rest } = useSyncExternalStore(...)`):**
   - Mirror `useContext`'s `_ctx$N` pattern exactly using a hidden `_ses$N` slot (or reuse the same slot pattern).
   - Each bound field `a`, `b`, `...rest` gets its own `allocBit()` bit in Phase 1.5 `bitMemo` (`depState: sl.bit`, `ownState: ownBit`), giving **per-field `Object.is` short-circuiting** so unrelated store updates never touch DOM nodes or effects reading only `a`.
6. **Pulling Zustand / TanStack / `matchMedia` into Pure AOT:**
   - Adding `"useSyncExternalStore"` to both `isSupportedHook` and `builtInAOTHooks` in `scripts/tsshim.go.tmpl` allows components calling `useSyncExternalStore` directly (or inlined hooks after hook-inlining) to compile as setup-once Pure AOT bitmask components with zero React compat overhead.
7. **Synchronous store subscription timing:**
   - In React 19, `subscribe(onStoreChange)` runs after commit (or synchronously if reading before paint). In bitmask AOT, subscribing during setup and calling `unsub()` in `__nnDispose` ensures zero missed updates between initial `getSnapshot()` and subscription, matching `react_compat.js` behavior (no tearing window). If a store calls `onStoreChange()` synchronously inside `subscribe`, `_d` is already `0`, so `$q(_fl)` schedules a clean microtask flush.

---

## 3. Runtime Helper `$ses`

A tiny helper in `internal/construct/runtime/runtime.js` avoids emitting repeated subscribe/unsubscribe/cleanup boilerplate in every lowered component:

```js
// Minimal runtime helper for compile-time AOT useSyncExternalStore.
// Returns [initialSnapshot, unsubscribeOrNull].
export function $ses(subscribe, getSnapshot, onChange) {
  const v = getSnapshot();
  if (typeof subscribe !== "function") return [v, null];
  const u = subscribe(onChange);
  return [v, typeof u === "function" ? u : null];
}
```

Ambient declaration in `internal/construct/construct.go` (next to `$cx` at L652):
```ts
export function $ses(subscribe: any, getSnapshot: any, onChange: () => void): [any, (() => void) | null];
```

> **Optional SSR/hydration support in `$ses`:** If Native Next later hydrates AOT components with `getServerSnapshot`, `$ses` can accept a 4th optional arg `getServerSnapshot` and pick `typeof document === "undefined" && typeof getServerSnapshot === "function" ? getServerSnapshot() : getSnapshot()`.

---

## 4. Exact Minimal Edits Required

### 4.1 `scripts/tsshim.go.tmpl`
1. `isSupportedHook` (L1154): add `"useSyncExternalStore"` to the `case` list.
2. `FindTopLevelHooks` (L1227): change `if hook != "useContext" && hook != "useMemo"` to:
   ```go
   if hook != "useContext" && hook != "useMemo" && hook != "useSyncExternalStore" {
   ```
3. `IsPureAOTComponent` `builtInAOTHooks` (L2317): add `"useSyncExternalStore": true,`.

### 4.2 `internal/transform/compiler/bitmask.go`
1. Add `usedSesSlots map[string]bool` next to `usedCtxSlots` on `bitState` (L64) — or simply share `usedCtxSlots` (cleanest is a dedicated `usedSesSlots` map so `_ses$N` and `_ctx$N` never collide).

### 4.3 `internal/transform/compiler/compiler.go`
1. **Pass 0 (`totalStateSlots`, ~L400):** add case right after `"useContext"`:
   ```go
   case "useSyncExternalStore":
       if len(h.Args) >= 2 && ((len(h.Bindings) >= 1 && h.Bindings[0] != "") || len(h.ObjBindings) > 0 || h.ObjRest != "") {
           totalStateSlots++
       }
   ```
2. **Pass 1 (slot allocation, ~L602):** add `case "useSyncExternalStore":` mirroring `case "useContext":`:
   - Identifier binding (`const snap = useSyncExternalStore(...)`): allocate `sl := lctx.bit.addSlot(name)`, set `lctx.signals[name] = fmt.Sprintf("@%d", sl.idx)`, `skipDecls[name] = true`.
   - Object destructuring (`const { a, b = d, ...rest } = useSyncExternalStore(...)`): allocate hidden `sesVar := fmt.Sprintf("_ses$%d", len(lctx.bit.slots))`, and give each field `ob.Local` and `h.ObjRest` its own `allocBit()` in Phase 1.5 (fallback to `lctx.memos` getter if >30 bits).
3. **Pass 2 (lowering, ~L874):** add `case "useSyncExternalStore":` in bitmask mode:
   - `lctx.use("$ses")`, `lctx.use("$q")`.
   - `subExpr := lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))`
   - `snapExpr := lctx.rewriteExpr(strings.TrimSpace(h.Args[1]))`
   - Check `subDepState`, `subDepProp`, `snapDepState`, `snapDepProp`.
   - **Static path (`subDep == 0 && snapDep == 0`):**
     ```ts
     const _ses0_g = <snapExpr>;
     let _ses0_u: (() => void) | null = null;
     let <target>: any, _n$i: any;
     [_ses0_v, _ses0_u] = $ses(<subExpr>, _ses0_g, (): void => {
       if (_d < 0) return;
       const _nv = _ses0_g();
       if ((_d & <bit>) || !Object.is(<target>, _nv)) { _n$i = _nv; if (!_d) $q(_fl); _d |= <bit>; }
     });
     <target> = _ses0_v; _n$i = <target>;
     ```
     and append `if (_ses0_u) _ses0_u();` to `lctx.bit.disposes`.
     *(Note: using a temporary `let _ses0_v` avoids reading `<target>` before initialization; when `subscribe` fires synchronously during mount, `_ses0_v` is already assigned before `subscribe` is called if `$ses` returns it, or even simpler: `let <target>: any = (<snapExpr>)(); let _n$i: any = <target>; const _ses0_u = (<subExpr>)((): void => { ... });` — zero extra helper call needed if `$ses` isn't desired, though `$ses` handles non-function `subscribe`/`unsub` guards cleanly.)*
   - **Dynamic path (`subDep != 0 || snapDep != 0`):**
     - Store `let _ses0_s: any = null, _ses0_u: any = null, _ses0_g: any = <snapExpr>;`
     - Emit `_ses0_cb = (): void => { if (_d < 0) return; const _nv = _ses0_g(); if ((_d & <bit>) || !Object.is(<target>, _nv)) { _n$i = _nv; if (!_d) $q(_fl); _d |= <bit>; } };`
     - Emit `_ses0_re = (): any => { const _ns = <subExpr>; _ses0_g = <snapExpr>; if (!Object.is(_ses0_s, _ns)) { if (_ses0_u) { _ses0_u(); _ses0_u = null; } _ses0_s = _ns; if (typeof _ns === 'function') { const _u = _ns(_ses0_cb); _ses0_u = typeof _u === 'function' ? _u : null; } } return _ses0_g(); };`
     - Push `bitMemo{ name: targetName, initExpr: "_ses0_re()", depState: subDepState|snapDepState, depProp: subDepProp|snapDepProp, ownState: sl.bit, ownProp: ownP }`.
     - Append `if (_ses0_u) _ses0_u();` to `lctx.bit.disposes`.
   - **Destructured path:** emit the exact same `Object.entries` field promotion loop as `useContext` (L945–979) targeting `sl.name` (`_ses$N`).
   - **Non-bit fallback:** optional (components using `useSyncExternalStore` with 1–30 slots will hit bitmask mode); if `>30` slots, emit `$s($, idx, _nv)` analogous to `useContext` L1006.

### 4.4 `internal/construct/runtime/runtime.js`
1. Export `$ses(subscribe, getSnapshot, onChange)` right after `$cx` (L250).

### 4.5 `internal/construct/construct.go`
1. Add ambient `export function $ses(...): [any, (() => void) | null];` right after `$cx` (L652).

### 4.6 `internal/construct/runtime/react_compat.js`
1. **Minor parity fix (optional, recommended):** in `useSyncExternalStore` (L1346–1351), only schedule rerender when `!Object.is(next, h.v)`, and on re-render if `h.subscribe` changes, unsubscribe old cleanly before attaching new (already done at L1366–1373). No structural rewrite needed.

### 4.7 `internal/construct/runtime/rsc_server.js`
1. **No change needed.** L146–149 already implements `getServerSnap` → `getSnap` fallback.

---

## 5. 5 Concrete Parity Test Cases for `tests/hook-lab`

1. **Basic counter external store (mount + update + unmount):**
   - Module-level store with `listeners = new Set()`, `get()`, `set(n)`, `subscribe(fn)`.
   - Verify initial DOM renders `0`, external `store.set(5)` updates DOM to `5` in next microtask, and after unmount calling `store.set(6)` does not trigger DOM updates or errors and `listeners.size === 0`.
2. **Revert-before-flush `Object.is` bailout:**
   - Call `store.set(1); store.set(0);` synchronously in the same event handler (starting from `0`).
   - Verify DOM text stays `0` and a `useEffect` depending on the snapshot does **not** re-run (0 extra invocations).
3. **Dynamic `getSnapshot` keyed by prop / state (`() => store.get(id)`):**
   - Render with `id = "a"` (value `10`), update `store.set("a", 11)` → DOM `11`.
   - Switch `id` to `"b"` (value `20`) → DOM updates synchronously to `20`.
   - Update `store.set("a", 99)` (old key) → DOM stays `20`; update `store.set("b", 21)` → DOM updates to `21` (proves `onStoreChange` reads the fresh `getSnapshot` closure).
4. **Dynamic `subscribe` swap:**
   - Two separate stores `storeA` and `storeB`; toggle `active` state between them.
   - Verify switching from `storeA` to `storeB` unsubscribes from `storeA` (`storeA.listeners.size === 0`), subscribes to `storeB` (`storeB.listeners.size === 1`), displays `storeB`'s snapshot, and ignores subsequent writes to `storeA`.
5. **Destructured snapshot with per-field `Object.is` short-circuiting:**
   - `const { theme, count, ...rest } = useSyncExternalStore(store.subscribe, store.getSnapshot)`.
   - Mutate store returning a new object `{ theme: "dark", count: 1, extra: "x" }` → `{ theme: "dark", count: 2, extra: "x" }`.
   - Verify only the `count` DOM node and `count`-dependent effect update; the `theme`-dependent `useEffect` does **not** re-run, and `rest.extra` remains accurate.
