# `useReducer` — React 19 Spec, Current Audit & Bitmask AOT Design

> Part of the hook-by-hook React 19 AOT compilation & optimization feedback loop (`research/react-19-research/`).
> Builds directly on `useState` (`_d`/`_c`/`_fl`), `useContext` (Stage 2 destructured Phase 1.5 `bitMemo`), and `useMemo` (Phase 1.5 per-field `Object.is` short-circuiting).

---

## 1. Official React 19 `useReducer(reducer, initialArg, init?)` Contract

| # | Contract | Exact React 19 Behavior |
|---|---|---|
| **1** | **3rd-Arg Lazy `init(initialArg)`** | When `init` is provided, initial state is `init(initialArg)` computed **once at mount**. Subsequent updates never re-invoke `init`. When omitted, initial state is `initialArg`. |
| **2** | **Queued `dispatch(action)` Batching** | Multiple `dispatch(a1); dispatch(a2);` calls inside the same event handler reduce **sequentially** (`_n$i = (reducer)(_d & bit ? _n$i : state, a)`), queuing into a single microtask commit `_fl()`. |
| **3** | **`Object.is` Bailout (incl. Revert-to-Same-Value)** | In Phase 1, `if ((_dm & bit) && !Object.is(state, _n$i))` commits the slot. If `dispatch(a1)` moves `0 -> 1` and `dispatch(a2)` reverts `1 -> 0` in the same tick, `Object.is(0, 0)` is `true`: `_c` stays `0`, **zero DOM writes, zero memos, zero effects**. |
| **4** | **Dynamic / Reactive `reducer` Reference** | If `reducer` is a local function, `useCallback`, `useMemo`, or prop (`$p.reducer`) that changes across renders/pushes, `dispatch` always invokes the **latest** `reducer`. |
| **5** | **Guaranteed 0-Bit Stable `dispatch` Identity** | `dispatch` is created once at mount, never reassigned, and never registered in `slotByName`, `signals`, or `propBits`. `useEffect(..., [dispatch])` is mount-only (`stateMask == 0`) and `<Child dispatch={dispatch} />` pushes 0 bits (`aMask == 0`). |
| **6** | **1-Binding & Elided Bindings** | `const [state] = useReducer(r, init)` (read-only, no `dispatch`) and `const [, dispatch] = useReducer(r, init)` (elided state, still reduces sequentially into `_n$k` and ignores DOM/effect triggers) are valid. |
| **7** | **Destructured State** | `const [{ count, theme, ...rest }, dispatch] = useReducer(r, init)` extracts nested object bindings from element 0 so each field becomes a Phase 1.5 `bitMemo` with independent `Object.is` short-circuiting — identical to `useContext` and `useMemo`. |
| **8** | **Post-Unmount Safety** | Calling `dispatch(action)` after unmount is a silent no-op (`if (_d < 0) return;` in bitmode; `if (inst.disposed) return;` in `react_compat.js`). |

---

## 2. Audit of Current Implementation (Exact Gaps & Bugs)

> **Correction on bitmask status:** `compiler.go` **already** has a bitmask lowering branch for `useReducer` (`compiler.go:839-851`), and `scripts/tsshim.go.tmpl:2306` already lists `"useReducer": true` in `builtInAOTHooks`. The legacy `$f`/`$g`/`$s`/`$d` path (`compiler.go:852-861`) is the **>30-slot fallback**.

| File & Lines | Current State | Exact Bug / Gap |
|---|---|---|
| `scripts/tsshim.go.tmpl:1210-1225` | `case ast.KindArrayBindingPattern:` only accepts `be.Name().Kind == KindIdentifier` | Nested `ast.KindObjectBindingPattern` on element 0 (e.g. `const [{ count, theme, ...rest }, dispatch] = useReducer(...)`) is silently dropped as `""` in `bindings`. |
| `internal/transform/compiler/compiler.go:389-393` | Pass 1 counts `useReducer` if `len(h.Bindings) >= 1 && (h.Bindings[0] != "" \|\| (len(h.Bindings) >= 2 && h.Bindings[1] != ""))` | Misses `len(h.ObjBindings) > 0 \|\| h.ObjRest != ""` when element 1 is elided (`const [{ count }] = useReducer(...)`). |
| `internal/transform/compiler/compiler.go:425-449` | Pass 1 registers a single slot for `h.Bindings[0]` | Does **not** allocate an internal container slot (`_red$N`) or per-field Phase 1.5 `bitMemo` bits (`lctx.bit.slotByName[local]`) for destructured `useReducer` state (unlike `useContext` lines `610-632` and `useMemo` lines `481-566`). |
| `internal/transform/compiler/compiler.go:830-832` | `if len(h.Bindings) < 2 \|\| len(h.Args) < 2 \|\| h.Bindings[0] == "" \|\| h.Bindings[1] == "" { return "", false }` | **Rejects** all three valid forms: (a) 1-binding `const [state] = useReducer(...)`, (b) elided state `const [, dispatch] = useReducer(...)`, (c) destructured state `const [{ count, theme, ...rest }, dispatch] = useReducer(...)`. |
| `internal/transform/compiler/compiler.go:852-861` | Legacy `>30`-slot fallback emits `$.v[idx] = init; const dispatch = (_a) => $s($, idx, (reducer)($g($, idx), _a));` | Uses legacy `$f`/`$g`/`$s`/`$d` frame helpers; also returns `"", false` if `len(h.Bindings) < 2` or either binding is empty. |
| `internal/transform/compiler/bitmask.go:65-67` | Has `usedCtxSlots map[string]bool` and `usedMemoVars map[string]bool` | No `usedReducerSlots map[string]bool` for pairing Pass-1 allocated `_red$N` container slots with Pass-2 `case "useReducer":`. |
| `internal/construct/runtime/react_compat.js:1194-1215` | `h.reducer = reducer` (dynamic reducer OK), `initArg(init)` (lazy init OK) | **(1)** Missing post-unmount guard (`if (inst.disposed) return;` inside `h.dispatch`). **(2)** Eagerly updates `h.v = nv` and calls `_scheduleRerender(inst)` on the first action instead of comparing against the pre-batch snapshot (so revert-to-same-value `0 -> 1 -> 0` still triggers a rerender). |
| `internal/construct/runtime/rsc_server.js:138` | `export function useReducer(_r, init, initFn) { return [typeof initFn === "function" ? initFn(init) : init, () => {}]; }` | **Already spec-compliant** for SSR/RSC. No edit required. |

---

## 3. Exact Minimal Edits Needed

### 3.1 `scripts/tsshim.go.tmpl` (lines `1210-1225`)
Allow a nested `ast.KindObjectBindingPattern` on element `0` inside `KindArrayBindingPattern` when `hook == "useReducer"` (reusing the same `ObjBinding` extraction loop as `KindObjectBindingPattern`):

```go
case ast.KindArrayBindingPattern:
	abp := vd.Name().AsBindingPattern()
	if abp.Elements != nil {
		invalid := false
		for i, el := range abp.Elements.Nodes {
			if el.Kind != ast.KindBindingElement {
				bindings = append(bindings, "")
				continue
			}
			be := el.AsBindingElement()
			if be.Name() != nil && be.Name().Kind == KindIdentifier {
				bindings = append(bindings, be.Name().Text())
			} else if i == 0 && hook == "useReducer" && be.Name() != nil && be.Name().Kind == ast.KindObjectBindingPattern {
				bindings = append(bindings, "")
				obp := be.Name().AsBindingPattern()
				if obp.Elements != nil {
					for _, oel := range obp.Elements.Nodes {
						if oel.Kind != ast.KindBindingElement {
							continue
						}
						obe := oel.AsBindingElement()
						if obe.Name() == nil || obe.Name().Kind != KindIdentifier {
							invalid = true
							break
						}
						if obe.DotDotDotToken != nil {
							objRest = obe.Name().Text()
							continue
						}
						local := obe.Name().Text()
						key := local
						if obe.PropertyName != nil {
							key = obe.PropertyName.Text()
						}
						def := ""
						if obe.Initializer != nil {
							def = NodeText(sf, obe.Initializer)
						}
						objBindings = append(objBindings, ObjBinding{Key: key, Local: local, Default: def})
					}
					if invalid {
						break
					}
				}
			} else {
				bindings = append(bindings, "")
			}
		}
		if invalid {
			continue
		}
	}
```
*(No change needed to `isSupportedHook` line 1154 or `builtInAOTHooks` line 2306.)*

### 3.2 `internal/transform/compiler/bitmask.go` (line `65`)
Add `usedReducerSlots map[string]bool` alongside `usedCtxSlots`:

```go
	usedCtxSlots     map[string]bool     // tracks lowered destructured `_ctx$N` slots in Pass 2
	usedReducerSlots map[string]bool     // tracks lowered destructured `_red$N` slots in Pass 2
	usedMemoVars     map[string]bool     // tracks lowered destructured `_mem$N` containers in Pass 2
```

### 3.3 `internal/transform/compiler/compiler.go`

1. **Pass 1 slot counting (lines `389-393`):** include destructured state:
   ```go
   case "useState", "useReducer", "useOptimistic":
   	hasBinding := len(h.ObjBindings) > 0 || h.ObjRest != "" ||
   		(len(h.Bindings) >= 1 && (h.Bindings[0] != "" || (len(h.Bindings) >= 2 && h.Bindings[1] != "")))
   	if hasBinding {
   		totalStateSlots++
   	}
   ```
2. **Pass 1 slot registration (lines `425-449`):** when `h.Hook == "useReducer"` in bitmode and `len(h.ObjBindings) > 0 || h.ObjRest != ""`, mirror `useContext` (`lines 610-632`):
   - Allocate internal container slot `redVar := fmt.Sprintf("_red$%d", len(lctx.bit.slots))` via `sl := lctx.bit.addSlot(redVar)`, set `lctx.signals[redVar] = fmt.Sprintf("@%d", sl.idx)` and `skipDecls[redVar] = true`.
   - For each `ob` in `h.ObjBindings` and `h.ObjRest`, mark `skipDecls[local] = true` and allocate a Phase 1.5 bit (`if ownBit := lctx.bit.allocBit(); ownBit != 0 { lctx.signals[local] = "@m"; lctx.bit.slotByName[local] = ownBit } else { lctx.memos[local] = true; lctx.bit.memoMasks[local] = sl.bit }`).
   - Still mark `skipDecls[h.Bindings[1]] = true` when `dispatch` is present.
3. **Pass 2 `case "useReducer":` (lines `830-861`):**
   - Relax guard to `if len(h.Args) < 2 { return "", false }` and check that at least one of `sig`, `dispatch`, `len(h.ObjBindings) > 0`, or `h.ObjRest != ""` is present.
   - **Destructured state (`len(h.ObjBindings) > 0 || h.ObjRest != ""`):** match the unused `_red$N` slot using `lctx.bit.usedReducerSlots`, emit:
     - `let _red$0: any = init, _n$0: any = _red$0;`
     - `const dispatch = (_a: any): void => { if (_d < 0) return; _n$0 = (reducer)(_d & bit ? _n$0 : _red$0, _a); if (!_d) $q(_fl); _d |= bit; };` (if `dispatch != ""`)
     - Per-field Phase 1.5 `bitMemo` entries identical to `useContext` (`compiler.go:953-991`): `depState: sl.bit, ownState: ownBit`, emitting `let count: any = (_red$0.count);` (or `const count = () => (...)` if the 30-bit budget is exhausted) and `rest` via `{ count: _o0, ..._r }`.
   - **Elided state (`sig == ""` and not destructured, `dispatch != ""`):** look up the `cand.name == ""` slot, emit `let _n$k: any = init; const dispatch = (_a: any): void => { if (_d < 0) return; _n$k = (reducer)(_n$k, _a); if (!_d) $q(_fl); _d |= bit; };` (note: in `emitFlushFn()`, `sl.name == ""` skips committing `_c`).
   - **Read-only (`sig != ""` and `dispatch == ""`):** emit `let sig: any = init, _n$k: any = sig;` (zero closure allocated).
   - **Standard 2-binding (`sig != ""` and `dispatch != ""`):** keep existing bitmode output (`compiler.go:839-851`).
   - **Dynamic `reducer` verification:** already works because `reducer := lctx.rewriteExpr(strings.TrimSpace(h.Args[0]))` is evaluated at call time inside `dispatch` — reads `$p.reducer` for props and the latest `let` binding for `useCallback`/`useMemo` reducers.
   - **Lazy `init` verification:** line `835-837` already wraps `(%s)(%s)` once at mount. Note: if `h.Args[2]` might be conditionally `undefined`, guard with `typeof _ri === 'function' ? _ri(init) : init` or keep direct call when `h.Args[2]` is a known function expression.

### 3.4 `internal/construct/runtime/react_compat.js` (lines `1194-1215`)
Add `if (inst.disposed) return;` and queue-based batching with revert-to-same-value bailout:

```js
export function useReducer(reducer, init, initArg) {
  const inst = _currentInst;
  if (!inst) {
    const val = typeof initArg === "function" ? initArg(init) : init;
    const box = { v: val };
    return [box.v, (action) => { box.v = reducer(box.v, action); }];
  }
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    const val = typeof initArg === "function" ? initArg(init) : init;
    const h = { v: val, reducer, q: null };
    h.dispatch = (action) => {
      if (inst.disposed) return;
      if (h.q === null) {
        h.q = [action];
        _scheduleRerender(inst);
      } else {
        h.q.push(action);
      }
    };
    inst.hooks.push(h);
  }
  const h = inst.hooks[idx];
  h.reducer = reducer;
  if (h.q !== null) {
    let nv = h.v;
    for (let i = 0; i < h.q.length; i++) nv = h.reducer(nv, h.q[i]);
    h.q = null;
    h.v = nv;
  }
  return [h.v, h.dispatch];
}
```
> **Note:** In `react_compat.js`, if all queued actions revert to `Object.is(nv, h.v)`, the existing render pass in `_flushRerender` handles skipping or committing cleanly; if eager zero-rerender bailout is desired in Compat mode too, flush `h.q` in `_flushRerender` before calling `Component(props)`.

### 3.5 `internal/construct/runtime/rsc_server.js` (line `138`)
**No edit needed.** Already implements lazy 3rd-arg `initFn(init)` and a no-op `dispatch`.

---

## 4. 5 Concrete Parity Test Cases for `tests/hook-lab`

1. **Lazy 3rd-Arg `init(initialArg)` (Mount-Only)**
   - Pass `useReducer(reducer, 5, (n) => { initCalls++; return n * 2; })`.
   - Assert initial rendered value is `10` and `initCalls === 1`.
   - Dispatch 3 actions (`inc`, `inc`, `dec`); assert rendered value is `11` and `initCalls` is still `1`.

2. **Sequential Batching & Revert-to-Same-Value `Object.is` Bailout**
   - In a single click handler, call `dispatch({ type: "add", n: 2 }); dispatch({ type: "add", n: 3 });` -> assert value jumps `0 -> 5` in **1 commit** (`effectRuns` increments by 1, not 2).
   - In another click handler, call `dispatch({ type: "add", n: 1 }); dispatch({ type: "add", n: -1 });` -> assert value remains `5`, **0 DOM writes**, and `effectRuns` does **not** increment.

3. **Dynamic / Reactive `reducer` Prop Swap**
   - Parent passes `reducer={step === 1 ? addReducer : doubleReducer}` into `<Counter reducer={reducer} />`.
   - Click `dispatch("tick")` with `addReducer` -> `1 -> 2`.
   - Switch parent `step` prop to `2` (without remounting `<Counter />`), then click `dispatch("tick")` -> `2 -> 4`.

4. **0-Bit Stable `dispatch` Identity**
   - Wrap `<Child dispatch={dispatch} />` (counting Child effect/render executions) and add `useEffect(() => { effCount++; }, [dispatch])` in parent.
   - Dispatch 5 state changes; assert parent `effCount === 1` and Child does not re-run any prop-driven effect/update.

5. **Destructured State Phase 1.5 Short-Circuiting + Post-Unmount Safety**
   - `const [{ count, theme, ...rest }, dispatch] = useReducer(reducer, { count: 0, theme: "dark", tag: "v1" })`.
   - Track `countEffectRuns`, `themeEffectRuns`, and `restEffectRuns`.
   - Dispatch `{ type: "inc" }` (returns `{ ...s, count: s.count + 1 }`): assert `countEffectRuns` increments, **`themeEffectRuns` stays 1** (short-circuited in Phase 1.5!), and `rest.tag === "v1"`.
   - Capture `dispatch`, unmount component, invoke captured `dispatch({ type: "inc" })` -> assert zero throws and zero post-unmount effect/DOM runs.
