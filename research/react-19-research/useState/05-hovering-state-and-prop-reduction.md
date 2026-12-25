# 05 — Hovering State & Static Prop-Bitmask Reduction (Zero-`Set` Escaping State)

## Core Insight
When `<Parent>` passes `count` to `<Child count={count} />`, `<Child>` does **not** need a runtime `Set` subscription or a getter proxy (`get count() { return $g($, 0); }`).

Instead, we use a **uniform 2-line Component Update ABI** (`Comp.$m` + `el.$u(mask)`):
1. Every compiled Pure AOT component declares a tiny static prop-bitmask map `Comp.$m` (e.g. `Child.$m = { count: 1, title: 2 }`) and attaches a single update dispatcher `el.$u = (m) => { if (m & 1) _u0(); ... }` onto its root DOM node.
2. State hovers in a flat slot (or parent's local `let`), and `<Parent>`'s `_fl()` pushes updates directly into `<Child>` via a **single bitwise `AND`** — **zero `Set`, zero `Map`, zero `_stCurWatch`, zero dynamic subscribe/unsubscribe!**

---

## End-to-End Example (Parent → Child → Conditional Branch)

### Input
```tsx
function Badge({ count, label }: { count: number; label: string }) {
  const doubled = count * 2;
  return <span>{label}: {count} ({doubled})</span>;
}

export function Counter() {
  const [count, setCount] = useState(0);
  const [show, setShow] = useState(true);
  return (
    <div>
      <button onClick={() => setCount(c => c + 1)}>+</button>
      {show && <Badge count={count} label="Score" />}
    </div>
  );
}
```

### Compiled Output (Zero Runtime Signal Graph!)
```js
// Child: Badge.ts
const _t0 = document.createElement("template");
_t0.innerHTML = "<span></span>";

export function Badge($p = {}, $h) {
  const _el = $h instanceof Node ? $h : _t0.content.firstChild.cloneNode(true);
  const _u0 = () => { _el.textContent = `${$p.label}: ${$p.count} (${$p.count * 2})`; };
  _u0();
  _el.$u = (m) => { if (m & 3) _u0(); }; // bit 1 = count, bit 2 = label
  return _el;
}
Badge.__nnNative = true;
Badge.$m = { count: 1, label: 2 };

// Parent: Counter.ts
const _t1 = document.createElement("template");
_t1.innerHTML = "<div><button>+</button></div>";

export function Counter($p = {}, $h) {
  let count = 0, _n0 = 0;       // bit 1
  let show = true, _n1 = true;  // bit 2
  let _d = 0, _ch0 = null;
  const _ch0_p = { count: 0, label: "Score" };

  const _el = $h instanceof Node ? $h : _t1.content.firstChild.cloneNode(true);
  const _btn = _el.firstChild;

  const _mountCh0 = () => {
    if (show && !_ch0) {
      _ch0_p.count = count;
      _ch0 = Badge(_ch0_p);
      _el.append(_ch0);
    } else if (!show && _ch0) {
      _ch0.__nnDispose?.();
      _ch0.remove();
      _ch0 = null;
    }
  };

  const _fl = () => {
    const d = _d; _d = 0;
    let c = 0;
    if ((d & 1) && !Object.is(count, _n0)) { count = _n0; c |= 1; }
    if ((d & 2) && !Object.is(show, _n1))  { show = _n1;  c |= 2; }
    if (!c) return;
    if (c & 2) _mountCh0();
    if ((c & 1) && _ch0) {
      _ch0_p.count = count;
      _ch0.$u ? _ch0.$u(Badge.$m.count) : _ch0.__nnUpdateProps?.(_ch0_p);
    }
  };

  const setCount = (x) => { _n0 = typeof x === "function" ? x(_d & 1 ? _n0 : count) : x; if (!_d) queueMicrotask(_fl); _d |= 1; };
  const setShow  = (x) => { _n1 = typeof x === "function" ? x(_d & 2 ? _n1 : show)  : x; if (!_d) queueMicrotask(_fl); _d |= 2; };

  _btn.$$click = () => setCount(c => c + 1);
  _el.__nnDispose = () => { _d = -1; _ch0?.__nnDispose?.(); };
  _mountCh0();
  return _el;
}
```

---

## Why This Architecture Is Special
1. **Zero `Set`s, zero `Map`s, zero runtime tracker across the ENTIRE AOT component tree** — even across file boundaries and deep Parent → Child → GrandChild prop chains!
2. **Deep forwarding is O(1) bitwise `AND`:** If `Badge` passes `count` to `SubBadge`, `Badge`'s `_el.$u` simply forwards `if (m & 1) { _sub_p.count = $p.count; _sub.$u(SubBadge.$m.count); }`.
3. **Zero-cost Compat Interop:** If `Badge` happens to be a Compat component (`react_compat.js`, e.g., Radix/Recharts/TanStack), `_ch0.$u` is undefined and `_ch0.__nnUpdateProps(_ch0_p)` runs automatically — zero special cases!
4. **Separate compilation preserved:** `Parent.tsx` only reads `Badge.$m.count` at runtime (or compiler inlines the bit if `Badge` is in the same module), so incremental compilation of a single file never invalidates other files.
5. **100% React 19 `useState` parity:** Snapshot semantics (`count` vs `_n0`), chained functional updaters, automatic glitch-free batching, `Object.is` revert bailout, DOM-before-Effect ordering, and `flushSync()` support (via a lightweight global `_flushes` registry for `flushSync` only).
