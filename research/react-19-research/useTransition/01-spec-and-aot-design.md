# `useTransition` — React 19 Spec, Current Audit & Bitmask AOT Design

> Part of the hook-by-hook React 19 AOT compilation & optimization feedback loop (`research/react-19-research/`).
> Coordinates directly with `useOptimistic` (via transition settlement notifications) and matches the 0-bit stable identity contract of `useState` setter / `useReducer` `dispatch`.

---

## 1. Official React 19 `const [isPending, startTransition] = useTransition()` Contract

| # | Contract | Exact React 19 Behavior |
|---|---|---|
| **1** | **Initial State & Return Tuple** | Returns `[isPending, startTransition]`. `isPending` starts `false`. Both bindings may be elided (`const [, startTransition] = useTransition()` or `const [isPending] = useTransition()`). |
| **2** | **Async Action (`startTransition(async () => ...)`)** | When `fn()` returns a thenable (`res && typeof res.then === "function"`), `isPending` flips to `true` and resets to `false` once the returned Promise settles (resolves or rejects). Sync throws inside `fn()` also settle the transition immediately. |
| **3** | **Sync Action (`startTransition(() => setState(v))`)** | Executes `fn()` synchronously inside the transition scope; after settlement (no thenable returned), `isPending` remains `false` (no spurious `true → false` flip or extra DOM flush). |
| **4** | **Overlapping / Nested Transitions** | Multiple concurrent or nested `startTransition(async () => ...)` calls for the same hook keep `isPending === true` until **all** in-flight transitions have settled (per-hook integer counter `_tr$N`, incrementing on enter and decrementing on settle; only flip `isPending` on `0 → 1` and `1 → 0`). |
| **5** | **Guaranteed 0-Bit Stable `startTransition` Identity** | `startTransition` is created once at mount, never reassigned, and never registered in `slotByName`, `signals`, or `propBits`. `useEffect(..., [startTransition])` is mount-only (`stateMask == 0`) and `<Child startTransition={startTransition} />` pushes 0 bits (`$u` 0-bit). |
| **6** | **Transition Settlement Notification (`$trEnter` / `$trExit` / `$onTrEnd`)** | A lightweight global transition depth counter + listener `Set` in `runtime.js` lets `useOptimistic` subscribe to enclosing transition completion and automatically revert optimistic state when the enclosing transition settles (`_trDepth === 0`) **even if `passthrough` did not change**. |
| **7** | **Post-Unmount Safety** | Calling `startTransition` after unmount is a safe no-op (`if (_d < 0) return;` in bitmode; `if (inst.disposed) return;` in `react_compat.js`). Async `.finally(...)` handlers also guard `if (_d >= 0)` before mutating `_n$k` or calling `$q(_fl)`. |

---

## 2. Audit of Current Implementation (Exact Gaps & Bugs)

| File & Lines | Current State | Exact Bug / Gap |
|---|---|---|
| `scripts/tsshim.go.tmpl:1154` | `isSupportedHook` lists `useState`, `useReducer`, `useId`, `useContext`, `useSyncExternalStore`, `useOptimistic`, `useActionState`, `useRef`, `useMemo`, `useCallback`, `useEffect`, `useLayoutEffect`, `useInsertionEffect`, `useEffectEvent`, `useImperativeHandle`, `useDebugValue` | **`"useTransition"` is missing** — top-level `useTransition()` calls are ignored by `FindTopLevelHooks`. |
| `scripts/tsshim.go.tmpl:2347` | `builtInAOTHooks` map contains `"useOptimistic": true`, `"useActionState": true`, etc. | **`"useTransition": true` is missing** — components using `useTransition` are treated as unknown-hook components. |
| `internal/transform/compiler/compiler.go:389-403` | Pass 1 counts state slots for `useState`, `useReducer`, `useOptimistic`, `useActionState`, `useContext`, `useSyncExternalStore` | **No `case "useTransition":`** — `isPending` slot is never counted toward `totalStateSlots` (so a component with only `useTransition` won't even enter bitmask mode). |
| `internal/transform/compiler/compiler.go:425-502` | Pass 1 registers slots and `skipDecls` for each supported hook | **No `case "useTransition":`** — neither `isPending` slot (`@idx` / `#idx`) nor `skipDecls[startTransition]` is registered. |
| `internal/transform/compiler/compiler.go:1273-1356` | Pass 2 lowers `useOptimistic` and `useActionState` | **No `case "useTransition":`** — falls through unlowered. |
| `internal/transform/compiler/bitmask.go` | Defines `bitSlot`, `bitMemo`, `bitEffect`, `bitState` | **No edit needed.** Per-hook `_tr$N` counter is a plain local `let _tr$N = 0;` emitted directly by `compiler.go` in Pass 2; `isPending` is a standard 1-bit `bitSlot`. |
| `internal/construct/runtime/runtime.js` (after line 271) | Has `$f`, `$g`, `$s`, `$w`, `$e`, `$d`, `$id`, `$ref`, `$unmount`, `$depsChanged`, `$cx`, `$ses`, `$q`, `$qp`, `$flSync`, `$fl` | **No transition coordination helpers** (`$trEnter`, `$trExit`, `$onTrEnd`). `useOptimistic` has no hook to revert when an enclosing transition settles without a `passthrough` change. |
| `internal/construct/construct.go:759, 776` | Already declares `export const startTransition: any;` and `export const useTransition: any;` inside `declare module "react"` | **Already declared.** No edit required. |
| `internal/construct/runtime/react_compat.js:1540-1561` | `startTransition(fn)` just calls `fn()`; `useTransition()` uses a boolean `setPending(true/false)` | **(1)** Missing overlapping/nested counter (first async call finishing clears `isPending` while second is still in-flight). **(2)** Missing `$trEnter()` / `$trExit()` notifications. **(3)** Missing `inst.disposed` unmount guard. **(4)** Sync `startTransition(() => setState(v))` unnecessarily calls `setPending(true)` then `setPending(false)`. |
| `internal/construct/runtime/rsc_server.js:152, 159` | `useTransition()` returns `[false, (fn) => { if (typeof fn === "function") fn(); }]`; `startTransition(fn)` calls `fn()` | **Already spec-compliant** for SSR/RSC. No edit required. |

---

## 3. Exact Minimal Edits Needed

### 3.1 `scripts/tsshim.go.tmpl`
1. Line **1154** (`isSupportedHook`): add `"useTransition"`:
   ```go
   case "useState", "useReducer", "useId", "useContext", "useSyncExternalStore", "useOptimistic", "useActionState", "useTransition", "useRef", "useMemo", "useCallback", "useEffect", "useLayoutEffect", "useInsertionEffect", "useEffectEvent", "useImperativeHandle", "useDebugValue":
   ```
2. Line **2347** (`builtInAOTHooks`): add `"useTransition": true,`.

### 3.2 `internal/construct/runtime/runtime.js` (after `$ses`, line ~271)
Add the minimal global transition depth tracker and settlement subscription API (zero overhead when no transition is active):

```js
let _trDepth = 0;
const _trEnd = new Set();

export function $trEnter() {
  _trDepth++;
}

export function $trExit() {
  if (_trDepth > 0 && --_trDepth === 0 && _trEnd.size > 0) {
    const list = Array.from(_trEnd);
    for (let i = 0; i < list.length; i++) {
      try { list[i](); } catch {}
    }
  }
}

export function $onTrEnd(fn) {
  _trEnd.add(fn);
  return () => { _trEnd.delete(fn); };
}
```

### 3.3 `internal/transform/compiler/compiler.go`

#### Pass 1 — count state slots (around line 399):
```go
case "useTransition":
	if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
		totalStateSlots++
	}
```

#### Pass 1 — register slot & `skipDecls` (around line 502):
```go
case "useTransition":
	if len(h.Bindings) >= 1 && h.Bindings[0] != "" {
		if lctx.isBitMode() {
			sl := lctx.bit.addSlot(h.Bindings[0])
			lctx.signals[h.Bindings[0]] = fmt.Sprintf("@%d", sl.idx)
			skipDecls[h.Bindings[0]] = true
		} else {
			lctx.signals[h.Bindings[0]] = fmt.Sprintf("#%d", slotIdx)
			lctx.markFrame()
			slotIdx++
			skipDecls[h.Bindings[0]] = true
		}
	}
	if len(h.Bindings) >= 2 && h.Bindings[1] != "" {
		// Guaranteed 0-bit stable: do NOT add to slotByName, signals, or propBits.
		skipDecls[h.Bindings[1]] = true
	}
```

#### Pass 2 — lower `case "useTransition":` (around line 1357, after `useActionState`):
- **Bitmask mode (`lctx.isBitMode()`):**
  - Emit a per-hook counter `let _tr$N = 0;`.
  - If `pendingVar != ""`: emit `let <pending>: boolean = false, _n$k: boolean = false;`.
  - On `startTransition(fn)`:
    - Guard: `if (_d < 0 || typeof _fn !== "function") return;`.
    - Increment `_tr$N` and call `$trEnter()`.
    - Run `_r = _fn()` inside `try / catch`.
    - If `_r && typeof _r.then === "function"`:
      - **Only now** flip `pendingVar` to `true` (if `_tr$N === 1` and `_d >= 0`): `_n$k = true; if (!_d) $q(_fl); _d |= <bit>;`.
      - Attach `_r.then(_done, _done)` (or `.finally(_done)`) where `_done` does:
        `if (--_tr$N === 0 && _d >= 0) { _n$k = false; if (!_d) $q(_fl); _d |= <bit>; } $trExit();`
    - Else (sync `fn()`):
      - Immediately `--_tr$N; $trExit();` — `isPending` never flips to `true` (0 wasted flushes).
    - In `catch (_e)`: `--_tr$N; $trExit(); throw _e;` (no stuck `isPending` on sync throw).
  - *Note on overlapping sync+async edge case:* if an async transition `A` is already in-flight (`_tr$N === 1`, `isPending === true`) and a sync transition `B` enters (`_tr$N === 2`) and exits (`_tr$N === 1`), `isPending` stays `true` until `A` settles (`_tr$N === 0`). If `A` settles while `B` hasn't finished, `B` keeps `_tr$N > 0` until `B` exits.
  - Because `pendingVar` is only set `true` when `_r` is a thenable, check `if (_tr$N === 1)` **or** track a separate async counter `_tra$N` if a sync call wraps an async call — using `let _tr$N = 0;` and incrementing only for async (`_tr$N++` on thenable branch, wait: call `$trEnter()` before `_fn()` so `useOptimistic` inside `_fn()` sees `_trDepth > 0`). Even cleaner:
    ```js
    let _tr$0 = 0;
    let isPending = false, _n$0 = false;
    const startTransition = (_fn) => {
      if (_d < 0 || typeof _fn !== "function") return;
      $trEnter();
      let _r;
      try {
        _r = _fn();
      } catch (_e) {
        $trExit();
        throw _e;
      }
      if (_r && typeof _r.then === "function") {
        if (++_tr$0 === 1 && _d >= 0) { _n$0 = true; if (!_d) $q(_fl); _d |= 1; }
        const _done = () => {
          if (--_tr$0 === 0 && _d >= 0) { _n$0 = false; if (!_d) $q(_fl); _d |= 1; }
          $trExit();
        };
        _r.then(_done, _done);
      } else {
        $trExit();
      }
    };
    ```
    Notice how clean that is:
    - `$trEnter()` runs **before** `_fn()`, so any nested `addOptimistic()` inside `_fn()` sees active transition depth.
    - Sync `_fn()` calls `$trExit()` immediately and **never** touches `_tr$0`, `_n$0`, or `$q(_fl)`.
    - Async `_fn()` increments `_tr$0` and flips `isPending` to `true` only on `0 → 1`, and flips back to `false` only on `1 → 0`.
    - `_r.then(_done, _done)` handles both resolve and reject without creating an unhandled rejected Promise (unlike `.finally()`, which re-rejects a chained promise).
    - Elided `isPending` (`const [, startTransition] = useTransition()`) omits `_n$0` and the dirty-bit statements while keeping `$trEnter()` / `$trExit()`.

- **>30-slot fallback (`!lctx.isBitMode()`):**
  Same control flow using `$s($, <idx>, true)` / `$s($, <idx>, false)` instead of `_n$k` / `_d |= bit`, with `lctx.use("$trEnter")` and `lctx.use("$trExit")`.

- **No `bitmask.go` edit needed.**

### 3.4 `internal/construct/runtime/react_compat.js` (lines 1540-1561)
Update `startTransition` and `useTransition` to:
1. Import/call `$trEnter` and `$trExit` from `./runtime.js` (already available in the same runtime bundle).
2. In `useTransition()`, keep a per-hook async ref-count `h.c = 0` inside the hook slot (via `useRef(0)` or `inst.hooks`), guard `if (inst.disposed) return;`, and only flip `setPending(true)` on `0 → 1` and `setPending(false)` on `1 → 0` for thenable returns (sync `fn()` calls `$trExit()` without flipping `isPending`).
3. Use `res.then(done, done)` so rejected async transitions don't emit spurious unhandled-rejection chains from `.finally()`.

### 3.5 `internal/construct/construct.go` & `internal/construct/runtime/rsc_server.js`
- **No edits required.** `construct.go` already declares `startTransition` and `useTransition` (lines 759, 776), and `rsc_server.js` already exports spec-compliant SSR/RSC implementations (lines 152, 159).

---

## 4. Concrete Parity Test Cases for `tests/hook-lab`

1. **Sync vs. Async `isPending` Lifecycle**
   - Clicking a sync button calls `startTransition(() => setCount(c => c + 1))`. Assert `count` updates to `1` and `isPending` is **never** `true` (0 extra pending renders / DOM flips).
   - Clicking an async button calls `startTransition(async () => { await deferred.promise; setCount(c => c + 1); })`. Assert `isPending` immediately becomes `true`, stays `true` while pending, and resets to `false` once `deferred.resolve()` settles (and also resets to `false` on `deferred.reject()` without sticking).

2. **Overlapping / Nested Async Transitions (Counter Test)**
   - Trigger transition `A` (`deferredA`) and, before `A` resolves, trigger transition `B` (`deferredB`).
   - Resolve `A` first: assert `isPending` remains `true` (counter `2 → 1`).
   - Resolve `B` second: assert `isPending` flips to `false` (counter `1 → 0`).
   - Repeat resolving `B` before `A` (out-of-order settlement) and assert the same invariant.

3. **0-Bit Stable `startTransition` Identity**
   - Track `effectRuns` in `useEffect(() => { effectRuns++; }, [startTransition])` and child prop-push count on `<Child startTransition={startTransition} />`.
   - Trigger multiple state changes and async transitions in the parent.
   - Assert `effectRuns === 1` (mount-only) and `<Child />` receives **0** redundant updates (`aMask == 0`).

4. **Coordinated `useOptimistic` Revert on Settled Transition (Unchanged `passthrough`) + Post-Unmount Safety**
   - Inside `startTransition(async () => { addOptimistic("pending..."); await deferred.promise; /* intentionally do NOT change passthrough */ })`, assert UI shows `"pending..."` while in-flight and automatically reverts to the original `passthrough` value when `deferred` resolves (or rejects) via `$onTrEnd`.
   - Capture `startTransition` via a ref/window hook, unmount the component while an async transition is in-flight, then resolve the deferred promise and invoke `startTransition` again: assert no thrown errors and no post-unmount DOM/state mutations.
