# React 19.2 `useEffectEvent` — Spec & Native Next AOT Design

## 1. Official React 19.2 Specification

```ts
const onEvent = useEffectEvent(callback);
```

- **Always reads latest values:** When called from inside `useEffect` / `useLayoutEffect` / `useInsertionEffect` (or event callbacks invoked by them), `onEvent` sees the latest state, props, and derived/memoized values without capturing a stale closure.
- **Non-reactive:** Calling `onEvent` inside an Effect does **not** make the Effect reactive to the state/props/memos read inside `onEvent`. It must **never** be added to an Effect dependency array and never triggers Effect re-execution.
- **Stable identity:** In React 19.2 / Compat mode, the returned wrapper function maintains a stable reference across renders (or always dispatches to the latest `fn`).
- **Supported forms:** Arrow expressions (`(x) => expr`), block-bodied arrows (`(x) => { ... }`), function expressions (`function(x) { ... }`), and function identifier references (`myHandler`).
- **No cleanup/return contract restrictions on Effects:** Returning a value from `onEvent` is allowed for arbitrary callbacks called inside Effects; `useEffectEvent` allocates **0** reactive bits and **0** reactive subscriptions.

---

## 2. Core AOT Insight (Why Native Next Gets Zero-Overhead Lowering)

In React's Fiber/VDOM model, components re-execute their function body on every render, creating fresh closures that capture stale state snapshots. That is why React 19.2 needs runtime Effect Event machinery (a mutable handler box updated during commit + identity-stable trampoline wrapper).

In **Native Next AOT components**:
1. A component constructor runs **once** per mount.
2. State slots are live mutable `let` variables (`bitMode`) or signal cells; props and memos are live getters (`p.foo`, `memo()`).
3. Therefore, `const onTick = useEffectEvent((x) => log(count, theme, x));` lowers directly to:
   ```js
   const onTick = (x) => log(count, theme, x);
   ```
   (with identifiers inside the callback rewritten via `lctx.rewriteExpr(...)` to live mutable `let`s / memo getters / prop reads).

**Cost in AOT mode:**
- **0** bitmask bits allocated (`bitmask.go` untouched)
- **0** runtime wrappers or helpers (`runtime.js` untouched)
- **0** extra allocations per render (function object created once on mount, naturally stable identity forever)
- **0** effect re-runs when state/props/memos read inside `onTick` change

### Interaction with `useEffect`, `NN-W001`, and `SnapshotEffectCleanup`
- **`NN-W001` (missing Effect dep warnings):** In `compiler.go`, `NN-W001` iterates `bodyDeps := lctx.collectDeps(h.ArrowBody)` against `h.DepNames`. Because `useEffectEvent` bindings are **not** inserted into `lctx.signals`, `lctx.memos`, or `lctx.propsMap`, calling `onTick(...)` inside `useEffect` does **not** emit `NN-W001`.
- **`SnapshotEffectCleanup`:** In `compiler.go`, `mutableVars` is built exclusively from `lctx.bit.slotByName` and `lctx.propsMap` (excluding `children`). A `useEffectEvent` binding is never in `mutableVars`, so calling `onTick()` inside a `useEffect` cleanup function is **never** rewritten to `_s_onTick`.
- **Pass 1.5 (`FindDerivedConsts`):** Adding `"useEffectEvent"` to `skipDecls` in Pass 1 prevents Pass 1.5 from re-wrapping `const onTick = useEffectEvent(...)` as a derived getter.

---

## 3. Current Codebase Audit

| File | Current State | Needs Edit? |
|---|---|---|
| `scripts/tsshim.go.tmpl` | `isSupportedHook` (line 1154) and `builtInAOTHooks` (line 2297) do **not** list `"useEffectEvent"`, so any component using `useEffectEvent` falls back out of Pure AOT mode. | **Yes** |
| `internal/transform/compiler/compiler.go` | Pass 1 `skipDecls` (`case "useCallback", "useRef", "useId":`, line 635) and Pass 2 lowering (`case "useCallback":`, line 1310) do **not** handle `"useEffectEvent"`. | **Yes** |
| `internal/transform/compiler/bitmask.go` | Tracks state slots, `bitMemo`, and `bitEffect`. `useEffectEvent` allocates 0 bits. | **No** |
| `internal/construct/runtime/runtime.js` | No `useEffectEvent` symbol or helper needed in AOT output. | **No** |
| `internal/construct/runtime/react_compat.js` | Exports `useEffectEvent` (lines 1362, 1694), **bug:** currently returns raw `fn` directly (`export function useEffectEvent(fn) { return fn; }`). Because Compat components re-run their function body on every render, this causes stale closures inside `useEffect(..., [])` and unstable function identity! | **Yes** |
| `internal/construct/runtime/rsc_server.js` | Exports `useEffectEvent(fn) { return fn; }` (lines 145, 320). On SSR, components render once and effects never run. | **No** (already exported & valid for SSR) |

---

## 4. Exact Minimal Edits Needed

### 4.1 `scripts/tsshim.go.tmpl`
1. In `isSupportedHook` (line 1154), add `"useEffectEvent"`:
   ```go
   case "useState", "useReducer", "useId", "useContext", "useOptimistic", "useActionState", "useRef", "useMemo", "useCallback", "useEffect", "useEffectEvent":
       return true
   ```
2. In `builtInAOTHooks` (line 2297), add `"useEffectEvent": true,`:
   ```go
   builtInAOTHooks := map[string]bool{
       "useState":       true,
       "useReducer":     true,
       "useEffect":      true,
       "useEffectEvent": true,
       "useMemo":        true,
       "useCallback":    true,
       "useRef":         true,
       "useId":          true,
       "useContext":     true,
       "useOptimistic":  true,
       "useActionState": true,
   }
   ```

### 4.2 `internal/transform/compiler/compiler.go`
1. In Pass 1 `skipDecls` (line 635), add `"useEffectEvent"` alongside `"useCallback"`:
   ```go
   case "useCallback", "useEffectEvent", "useRef", "useId":
       if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
           skipDecls[h.Bindings[0]] = true
       }
   ```
2. In Pass 2 lowering (line 1310), share the exact zero-overhead lowering with `"useCallback"`:
   ```go
   case "useCallback", "useEffectEvent":
       if len(h.Bindings) < 1 || len(h.Args) < 1 || h.Bindings[0] == "" {
           return "", false
       }
       return fmt.Sprintf("const %s = %s;", h.Bindings[0], lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))), true
   ```
   *(Optional defensive guard if dep analysis ever expands beyond signals/memos/props: record `effectEvents[h.Bindings[0]] = true` and explicitly skip those names in `NN-W001` reporting and `SnapshotEffectCleanup`.)*

### 4.3 `internal/construct/runtime/react_compat.js`
Replace `export function useEffectEvent(fn) { return fn; }` (line 1362) with a hook-slot mutable handler box so Compat components preserve stable function identity and always read latest state/props/memos:
```js
export function useEffectEvent(fn) {
  const inst = _currentInst;
  if (!inst) return fn;
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    const h = {
      fn,
      call(...args) {
        return h.fn.apply(this, args);
      },
    };
    inst.hooks.push(h);
    return h.call;
  }
  const h = inst.hooks[idx];
  h.fn = fn;
  return h.call;
}
```

### 4.4 `internal/construct/runtime/rsc_server.js`
No edit needed — `useEffectEvent` is already exported both as a named export (line 145) and on the default export object (line 320).

---

## 5. Parity Test Environment & Test Cases (`tests/hook-lab`)

### Installed React Version
- `tests/hook-lab/package.json` declares `"react": "^19.1.0"`.
- `tests/hook-lab/node_modules/react/package.json` resolves to **`19.3.1`**.
- Verified directly with Node: `react.useEffectEvent` is exported and `typeof === "function"`.

### Recommended Parity Test Cases
1. **Fresh state & prop reads inside mount-only `useEffect(..., [])` (no re-run):**
   - Component holds `count` (state) and `label` (prop).
   - `const onTick = useEffectEvent(() => record(\`${label}:${count}\`));`
   - `useEffect(() => { effectRuns++; window.__triggerTick = onTick; }, []);`
   - Update `count` and `label`, call `window.__triggerTick()`.
   - Assert: `effectRuns === 1` (Effect never re-ran) and recorded value reflects the latest `label:count`.
2. **Non-reactive dependency separation (Effect re-runs only on listed deps):**
   - `roomId` and `theme` state.
   - `const onConnected = useEffectEvent(() => log(\`${roomId}:${theme}\`));`
   - `useEffect(() => { connects++; onConnected(); }, [roomId]);`
   - Change `theme` → assert `connects` stays `1`.
   - Change `roomId` → assert `connects` becomes `2` and log shows the updated `theme`.
3. **All callback forms + `useMemo` read + argument forwarding:**
   - Arrow expression (`(x) => doubled + x`), block body (`(x) => { const y = doubled + x; return y; }`), and function reference (`function handle(x) { ... }`).
   - Verify all three read the latest `useMemo` value and forward arguments accurately.
4. **Effect cleanup calls `useEffectEvent` without snapshotting:**
   - `useEffect(() => { return () => onCleanupEvent(); }, [key]);`
   - Update state read inside `onCleanupEvent` before changing `key`.
   - Assert: cleanup reads the **latest** state (not a snapshotted `_s_*` value from mount time), and `NN-W001` warning is not emitted for `onCleanupEvent`.
