# React 19 `useId` — Official Spec, Bug Analysis & AOT Design

## 1. Official React 19 Specification

`useId()` generates a unique, stable string ID for accessibility attributes (`htmlFor`/`id`, `aria-labelledby`, `aria-describedby`, etc.) and DOM relationships.

### Guarantees
- **Stable across re-renders:** Returns the exact same string for the entire lifetime of a mounted component instance.
- **Unique per component instance:** Rendering `<Field />` twice produces two distinct IDs (never colliding in the DOM).
- **Unique across multiple `useId()` calls in the same component:** `const a = useId(); const b = useId();` always yields `a !== b`.
- **Valid CSS / HTML identifier format:** React 19 changed the default format from React 18's colon-delimited `:r0:` to underscore-delimited `_r_0_` (base-32 counter, e.g., `_r_0_`, `_r_1_`, ..., `_r_a_`). No colons are emitted, so the ID is directly valid in `document.querySelector('#' + id)` without CSS escaping and in HTML/XML IDs.
- **Never triggers re-renders:** Pure mount-time allocation; zero reactive subscriptions, zero state bits, zero `$.v` slots.
- **Safe in `useEffect` / `useMemo` dependency arrays:** A `useId()` binding is a mount-time constant string (0 bits). Referencing it in `[id]` never causes extra effect re-runs or memo invalidations.
- **Not for list `key`s:** Per React docs, IDs should be derived from data for list keys, not `useId()`.
- **SSR / Hydration considerations:** Server-rendered and client-hydrated trees must avoid ID collisions across independent roots/components. In React 19 SSR, the tree-path prefix ensures deterministic server↔client matching; a shared monotonic counter per document prevents collisions across mixed AOT and Compat components on the client.

---

## 2. Current Implementation & Exact Bugs

| File | Line(s) | Current Behavior | Bug / Gap |
|---|---|---|---|
| `scripts/tsshim.go.tmpl` | `1154`, `2304` | Lists `"useId"` in `isSupportedHook` and supported hooks map. | OK — no edit needed. |
| `internal/transform/compiler/compiler.go` | `635` | `skipDecls[h.Bindings[0]] = true` (0 bits, 0 `$.v` slots). | OK — already zero-bit. |
| `internal/transform/compiler/compiler.go` | `844-849` | `lctx.idCounter++` → emits `const id = ":nn1:";`. | **CRITICAL BUG:** Hardcoded compile-time literal! Every mounted instance of a component receives the **exact same ID** (`":nn1:"`), breaking `<label htmlFor>` / `<input id>` / ARIA wiring whenever a component renders more than once (e.g. inside a list or sibling pair). Also emits React 18-style colons (`:nn1:`) instead of React 19's CSS-safe `_r_0_` format. |
| `internal/transform/compiler/jsx.go` | `54` | `idCounter int` field on `lowerContext`. | Becomes unused once `$id()` is emitted (optional cleanup). |
| `internal/construct/runtime/runtime.js` | — | No `$id()` helper exported. | Missing runtime unique ID generator. |
| `internal/construct/construct.go` | `650-656` | `declare module "@native-next/runtime"` declares `$q`, `$qp`, `$cx`, `$depsChanged`, `$ref`, `$unmount`, etc., but not `$id`. | Missing TypeScript declaration for `$id`. |
| `internal/construct/runtime/react_compat.js` | `26`, `1472-1480` | Uses local `let _idCounter = 0` and emits `` `:nn${++_idCounter}:` `` per hook slot. | Uses colon format (`:nn1:`) instead of React 19 `_r_0_`, and its separate `_idCounter` can collide with AOT `$id()` IDs if both start at `0` on the same page. |
| `internal/construct/runtime/rsc_server.js` | `132`, `150` | `let _ssrId = 0;` → ``export function useId() { return `:nn-ssr-${++_ssrId}:`; }``. | Emits colon format (`:nn-ssr-1:`) instead of React 19 `_r_0_`. |

### Concrete Collision Example (Current Bug)
```tsx
function TextField({ label }: { label: string }) {
  const id = useId();
  return (
    <div>
      <label htmlFor={id}>{label}</label>
      <input id={id} />
    </div>
  );
}
// Currently compiles to: const id = ":nn1:";
// Rendering <TextField label="First" /> and <TextField label="Second" />
// produces TWO <input id=":nn1:"> elements — clicking "Second" focuses "First"!
```

---

## 3. Minimal Zero-Overhead AOT Edits

### 3.1 `internal/construct/runtime/runtime.js`
Add a single global monotonic ID counter and exported `$id()` helper (near `$cx` / `$depsChanged`, ~line 235):

```js
let _idSeq = 0;
export function $id() {
  return `_r_${(_idSeq++).toString(32)}_`;
}
```
- **Cost:** 1 integer increment + 1 string alloc per `useId()` call on mount only; 0 bits, 0 `$.v` slots, 0 re-render overhead.
- **Format:** `_r_0_`, `_r_1_`, ..., `_r_a_`, ... — matches React 19 format, valid CSS selector without escaping.

### 3.2 `internal/construct/construct.go`
Inside `declare module "@native-next/runtime"` (next to `$ref` / `$unmount`, ~line 655):

```ts
  export function $id(): string;
```

### 3.3 `internal/transform/compiler/compiler.go`
In `lowerHookCall`, replace `case "useId":` (lines 844–849):

```go
	case "useId":
		if len(h.Bindings) < 1 || h.Bindings[0] == "" {
			return "", false
		}
		lctx.use("$id")
		return fmt.Sprintf("const %s: string = $id();", h.Bindings[0]), true
```
- `skipDecls[h.Bindings[0]] = true` is already set at line 635.
- `id` is not registered in `lctx.signals` or `lctx.memos`, so:
  - It allocates **0 bits** in `_d`/`_c` and **0 slots** in `$.v`.
  - It is treated as a static constant in `useEffect(fn, [id])`, `useMemo(fn, [id])`, and prop-push masks.
- *(Optional)* Remove the now-unused `idCounter int` field from `lowerContext` in `internal/transform/compiler/jsx.go:54`.

### 3.4 `internal/construct/runtime/react_compat.js`
Replace local `_idCounter` string generation (lines 1472–1480) to use the shared `$id()` helper imported from `./runtime.js` (or if keeping standalone, switch format to `` `_r_${(_idCounter++).toString(32)}_` ``):

```js
// Preferred: import { $id } from "./runtime.js";
export function useId() {
  const inst = _currentInst;
  if (!inst) return $id();
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    inst.hooks.push($id());
  }
  return inst.hooks[idx];
}
```
Sharing `$id()` guarantees zero collisions between Pure AOT and Compat components rendered in the same document.

### 3.5 `internal/construct/runtime/rsc_server.js`
Update line 150 to match React 19's CSS-safe `_r_*_` format:

```js
export function useId() { return `_r_${(_ssrId++).toString(32)}_`; }
```
*(Note: For strict multi-request SSR isolation later, `_ssrId` should be reset per request or scoped to the render context; changing the format string now fixes CSS/HTML parity immediately.)*

---

## 4. Parity Test Cases (`tests/hook-lab`)

Add `tests/hook-lab/src/suites/useIdSuite.tsx` (and wire it into `HookLabApp.tsx`) covering:

1. **Multiple instances have distinct IDs:**
   - Render 3 sibling `<Field label="A" />`, `<Field label="B" />`, `<Field label="C" />`, each calling `const id = useId()` and wiring `<label htmlFor={id}>` + `<input id={id} />`.
   - Assert `idA !== idB && idB !== idC && idA !== idC`, and each `document.querySelector('#' + id)` resolves uniquely to its own `<input>`.
2. **Multiple `useId()` calls in one component are distinct & valid CSS identifiers:**
   - Single component calls `const id1 = useId(); const id2 = useId();`.
   - Assert `id1 !== id2`, neither contains `:` (matches `/^_r_[0-9a-z]+_$/`), and both work directly with `querySelector('#' + id)` without escaping.
3. **Stability across re-renders + zero-bit `useEffect`/`useMemo` deps:**
   - Component holds `const [count, setCount] = useState(0);`, `const id = useId();`, a `useEffect` with deps `[id]` that increments a run counter, and a `useMemo(() => id.toUpperCase(), [id])`.
   - Capture `initialId`, click to increment `count` 3 times.
   - Assert `id === initialId`, derived memo value is unchanged, and the `useEffect([id])` run count remains `1` (mount only).
4. **Dynamic list mount / unmount uniqueness:**
   - Maintain a list of items rendered with `<Item key={item.id} />`, each calling `useId()`.
   - Append a new item and assert the new item's ID does not collide with any existing item's ID, and existing items retain their original IDs.
