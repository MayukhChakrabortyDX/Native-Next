# 04 — True Compile-Time Reduction: Zero-Runtime Bitmask Signals

## The Idea: Static Dependency Graph → 32-Bit Bitmask (Zero Runtime!)

Instead of shipping a runtime reactivity engine (`$f`, `$T`, `Map`, `Set`, `_stCurWatch`) for every `useState`, the compiler already has the **full AST** of the component and **statically knows** which DOM bindings and effects depend on which state variables!

### Tier 1: Non-Escaping State (~80% of all `useState` calls)
When `count` is only read inside the component's own JSX, derived expressions, and effects (never passed as a reactive prop to a child or read inside a dynamic runtime-mounted branch):

**Input (`Counter.tsx`):**
```tsx
export function Counter({ step = 1 }: { step?: number }) {
  const [first, setFirst] = useState("Ada");
  const [count, setCount] = useState(0);

  useEffect(() => {
    document.title = `${first}: ${count}`;
  }, [first, count]);

  return (
    <button onClick={() => { setFirst("Grace"); setCount((c) => c + step); }}>
      {first}: {count} ({count * 2})
    </button>
  );
}
```

**Compiled Output (ZERO signal runtime imported!):**
```js
const _t0 = document.createElement("template");
_t0.innerHTML = "<button></button>";

export function Counter($p = {}, $h) {
  let first = "Ada", _n0 = first;       // bit 1 (0b01)
  let count = 0,     _n1 = count;       // bit 2 (0b10)
  let _d = 0, _e0c;                     // 32-bit V8 Smi dirty bitmask!

  const _el = $h instanceof Node ? $h : _t0.content.firstChild.cloneNode(true);
  const _u0 = () => { _el.textContent = `${first}: ${count} (${count * 2})`; };
  const _e0 = () => { if (_e0c) _e0c(); _e0c = (() => { document.title = `${first}: ${count}`; })(); };

  const _fl = () => {
    const d = _d; _d = 0;
    let c = 0;
    if ((d & 1) && !Object.is(first, _n0)) { first = _n0; c |= 1; }
    if ((d & 2) && !Object.is(count, _n1)) { count = _n1; c |= 2; }
    if (!c) return;
    if (c & 3) _u0();   // Phase 2: DOM update (runs ONCE, zero glitches!)
    if (c & 3) _e0();   // Phase 3: Passive effect (runs AFTER DOM!)
  };

  const setFirst = (x) => { _n0 = typeof x === "function" ? x(_d & 1 ? _n0 : first) : x; if (!_d) queueMicrotask(_fl); _d |= 1; };
  const setCount = (x) => { _n1 = typeof x === "function" ? x(_d & 2 ? _n1 : count) : x; if (!_d) queueMicrotask(_fl); _d |= 2; };

  _el.$$click = () => { setFirst("Grace"); setCount((c) => c + ($p.step ?? 1)); };
  _el.__nnDispose = () => { _d = -1; if (_e0c) _e0c(); };
  _u0();
  queueMicrotask(_e0);
  return _el;
}
```

---

## Why This Beats Both VDOM *and* Runtime Signals

| Property | Runtime Signal (`{ v, s }` / `$T`) | Compile-Time Bitmask Reduction |
|---|---|---|
| **Heap allocations per state** | 1 Frame + 1 `Map` + 1 `Set` + watcher closures | **0 heap objects** (`let` V8 Smi registers!) |
| **Runtime imports needed** | `$f, $g, $s, $w, $e, $d` | **0 bytes** (literally zero imports!) |
| **Dispatch cost** | `Map.get` + `Array.from(Set)` + loop | **Single CPU bitwise `AND` (`c & 3`)** |
| **Glitch-free batching** | Needs global `dirtyStates` `Set` | **Built-in (`_d |= mask` + 1 `queueMicrotask`)** |
| **Snapshot semantics** | Needs `{ v, n }` | **Built-in (`count` vs `_n1`)** |
| **Revert bailout (`set(1); set(0)`)** | Needs commit-time `Object.is` | **Built-in (`if (!c) return`)** |
| **Effect ordering (DOM → Effect)** | Needs 2 Sets (`s`, `e`) | **Built-in (emit `_u*` lines before `_e*` lines!)** |
| **Single-state fast path** | Same overhead as 10 states | Even simpler: no `_d` bitmask needed if only 1 state & 1 sync consumer! |

---

## Tier 2: Escaping State (Only When Needed!)
If a state variable **escapes** the component (passed into a child component prop `<Child count={count} />` or read inside a dynamically mounted branch/loop):
- That specific slot gets a tiny subscriber set (`s0 = new Set()`) notified in `_fl`: `if (c & 2) for (const f of s0) f();`
- All non-escaping states in the same component STILL stay **0-allocation pure bitmask registers**!
- If a component has `> 30` states (rare), fall back cleanly to `$T` frame.
