# React 19 `useDebugValue` — Official Spec, Zero-Byte AOT Elimination & Backwards Regressions

## 1. Official React 19 Specification

### 1.1 Signature & Return Value
```ts
function useDebugValue<T>(value: T, format?: (value: T) => any): void;
```
- **Returns:** `undefined` (`void`).
- **Purpose:** Displays a label for custom hooks (or components) inside **React DevTools** only.
- **Arguments:**
  - `value`: The value to display in React DevTools.
  - `format?`: Optional formatting function `(value) => formattedValue`.
- **Lazy formatting guarantee:** React does **not** call `format(value)` unless React DevTools actually inspects the hook. In production builds without DevTools, `format` is never invoked.
- **No runtime semantics:** `useDebugValue` does not allocate state, schedule re-renders, subscribe to context/stores, run effects, or affect DOM output in any way (both client and SSR).
- **Rules of Hooks:** React requires calling it unconditionally at the top level of a custom hook or component. In AOT-compiled Native Next output, the call is eliminated completely at compile time.

---

## 2. Current State in Native Next

| File | Current Handling | Status |
|---|---|---|
| `scripts/tsshim.go.tmpl` | `isHookName("useDebugValue")` returns `true` (starts with `use` + uppercase `D`), **missing** from `builtInAOTHooks` (lines 2297–2308), `isSupportedHook` (line 1154), and `FindTopLevelHooks` `KindExpressionStatement` (line 1283). | **Gap — forces Compat fallback!** |
| `internal/transform/compiler/compiler.go` | No `case "useDebugValue":` in `lowerHookCall`. | **Gap — not lowered/eliminated.** |
| `internal/construct/runtime/react_compat.js` | Line 1372: `export function useDebugValue() {}`; re-exported on default `React` at line 1697. | **OK — already a no-op (no edit needed).** |
| `internal/construct/runtime/rsc_server.js` | Line 154: `export function useDebugValue() {}`; re-exported on default at line 320. | **OK — already a no-op (no edit needed).** |

---

## 3. Zero-Byte AOT Elimination & Backwards Regression

### 3.1 Elimination Strategy
- Treat top-level `useDebugValue(...)` and `React.useDebugValue(...)` as a pure AOT statement hook.
- Lower the entire AST statement span `[h.Start, h.End]` to `""` (empty string) in `compiler.go`.
- **Result:**
  - **0 bytes** emitted in compiled output.
  - **0 runtime calls**.
  - **0 state slots** (`$.v`) and **0 bitmask bits** (`_d` / `_c`).
  - **0 `markFrame()`** overhead.
  - **`format` is never called** (and never even emitted in production bundles).

> **Note (rare edge case):** If user code ever captures the return value (`const x = useDebugValue(v, fmt);`), it is not a `KindExpressionStatement`; in React it evaluates to `undefined`. The minimal edit below covers standard statement usage (`useDebugValue(...)` / `React.useDebugValue(...)`).

### 3.2 Backwards Regression Fix
Previously, because `isHookName("useDebugValue")` returned `true` while `builtInAOTHooks["useDebugValue"]` was `false`, **any component or custom hook calling `useDebugValue` tripped `pure = false`** inside `scripts/tsshim.go.tmpl` (lines 2339, 2347) and fell back from **Pure AOT** to **Compat** mode. Adding `"useDebugValue": true` to `builtInAOTHooks` keeps all such components and hooks on the **Pure AOT** fast path.

---

## 4. Exact Minimal Edits Needed

### 4.1 `scripts/tsshim.go.tmpl`

1. **`isSupportedHook`** (line 1154) — add `"useDebugValue"`:
```go
func isSupportedHook(name string) bool {
	switch name {
	case "useState", "useReducer", "useId", "useContext", "useOptimistic", "useActionState", "useRef", "useMemo", "useCallback", "useEffect", "useDebugValue":
		return true
	}
	return false
}
```

2. **`FindTopLevelHooks` → `case KindExpressionStatement:`** (lines 1277–1294) — extract `useDebugValue` alongside `useEffect`:
```go
		case KindExpressionStatement:
			ex := UnwrapParens(stmt.AsExpressionStatement().Expression)
			if ex == nil || ex.Kind != KindCallExpression {
				continue
			}
			ce := ex.AsCallExpression()
			hook := extractHookName(ce.Expression)
			if hook != "useEffect" && hook != "useDebugValue" {
				continue
			}
			s, e := NodeSpan(sf, stmt)
			s -= off
			e -= off
			if s < 0 || e > len(body) || s >= e {
				continue
			}
			hc := buildHookCall(sf, s, e, hook, nil, ce)
			out = append(out, hc)
```

3. **`builtInAOTHooks`** (lines 2297–2308) — add `"useDebugValue": true,`:
```go
	builtInAOTHooks := map[string]bool{
		"useState":       true,
		"useReducer":     true,
		"useEffect":      true,
		"useMemo":        true,
		"useCallback":    true,
		"useRef":         true,
		"useId":          true,
		"useContext":     true,
		"useOptimistic":  true,
		"useActionState": true,
		"useDebugValue":  true,
	}
```
(`isHookName` at line 2310 already matches `"useDebugValue"` — no change needed there.)

### 4.2 `internal/transform/compiler/compiler.go`

In `lowerHookCall` (right after `case "useId":`, around line 849), add:
```go
	case "useDebugValue":
		return "", true
```
Because `compiler.go` (lines 713–719) replaces `[h.Start, h.End]` with `repl` whenever `ok == true`, returning `"", true` eliminates the statement with 0 bytes. Do **not** add `"useDebugValue"` to Pass 1 slot/effect/memo counters or `skipDecls`.

### 4.3 `internal/construct/runtime/react_compat.js`
**No edit needed.** Line 1372 already defines `export function useDebugValue() {}` and line 1697 re-exports it on the default `React` object.

### 4.4 `internal/construct/runtime/rsc_server.js`
**No edit needed.** Line 154 already defines `export function useDebugValue() {}` and line 320 re-exports it on the default export.

---

## 5. Parity Test Cases for `tests/hook-lab`

Add to a new `tests/hook-lab/src/suites/useDebugValueSuite.tsx` (or `edgeCasesSuite.tsx`):

1. **Zero-byte elimination & lazy `format` never invoked on mount/update**
   - Component holds reactive state `count` (`useState(0)`) and calls `useDebugValue(count, (v) => { formatCalls++; return "Count: " + v; })` plus `React.useDebugValue("static-label")`.
   - Assert rendered DOM displays `count` accurately on mount and after multiple button clicks (incrementing `count`).
   - Assert `formatCalls === 0` (the `format` callback is never executed without DevTools, in both React 19 production/no-DevTools parity and AOT output).
   - Verify compiled AOT output contains zero references to `useDebugValue` or `static-label` (Pure AOT, no Compat fallback).

2. **Custom hook calling `useDebugValue` stays Pure AOT with identical state transitions**
   - Define `function useOnlineLabel(initial: boolean)` calling `useState(initial)` and `useDebugValue(on, (v) => (v ? "Online" : "Offline"))`, returning `[on, setOn]`.
   - Render a component that uses `useOnlineLabel(true)` and toggles state via a button.
   - Assert initial text (`"Online"`), toggled text (`"Offline"`), and second toggle (`"Online"`) match React 19 1:1 with no runtime errors and no Compat fallback.
