# Native Next (`nat`) — Tier 2 AOT Deep Architecture Research (5-Agent Chrome 159 CDP Synthesis)

> **Date:** 2026-12-27  
> **Browser:** Chrome `159.0.8154.113` (V8 `15.9.128.73`), COOP/COEP `5µs` timer, 1 warmup + median of 5 interleaved runs, double forced GC + `Memory.getDOMCounters`, `esbuild 0.25.12` + `gzip -9` / `brotli -11`.

---

## 1. The Winning 3-Tier Architecture

Instead of a binary cliff from Tier 1 Bitmask AOT → Compat VDOM, `nat` should combine **4 surgical Tier-1 promotions** with a **data-driven Tier-2 Block AOT engine (`$blkm` + `Hole-3` + Sub-Block `.map()`)**:

### A. Shrink Tier 2 Surface Area First (Promote 32/68 Dashboard & 2/2 Website Comps → Tier 1!)
- **Pass 2 (`next/navigation` in Tier 1, ~35 lines):** Lower `useRouter` to static singleton `__nnRouter` (0 bits) and `usePathname`/`useSearchParams`/`useParams` onto existing `$ses` bitmask engine.
- **Pass 1b (Same-file context hooks, ~50 lines):** Allow `if (!ctx) throw ...` via `$throw(...)` IIFE + allow `const { ... } = useHook()` when hook returns an identifier (`return context`).
- **Pass 3 (Guarded `const` in `NormalizeEarlyReturns`, ~80 lines):** Rewrite pure derived `const`s between `if (g) return null;` and final `return` into `const x = g ? undefined : init;` (takes `website` to **100.0% Pure Tier 1 AOT**!).
- **Pass 1a (Cross-file local hooks, ~150 lines):** Wire `CompileFileWithHooks` in `transform.go:154` + free-var/context export forwarding + object-destructured hook params.
- **Net result:** `website` = **`100.0%` Tier 1** (`0` Compat); `next-shadcn-admin-dashboard` = **`91.2%` Tier 1** (`372/408`), leaving only **`36` components (`8.8%`)** using third-party hooks (`@tanstack/react-table`, `@dnd-kit`, `react-hook-form`, `zustand`) for Tier 2!

---

## 2. Pareto-Optimal Tier 2 Codegen: `Arch B+C` (`$blkm` Data-Driven Descriptor + Dirty Mask)

| Architecture (100 × 15-node comps, 4 dyn slots) | App-Only Min / Gz / Br | App Gz vs `_nnH` | 100-Comp Heap Δ | DashCard Partial (1k) | List200 Sparse (50×) | List200 Heap Δ |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| **Compat VDOM (`_nnH`)** | `71.4 / 7.03 / 5.38 KB` | — | `442.1 KB` | `26.69 ms` | `17.40 ms` | `61.0 KB` |
| **Arch A: Inline Patcher** | `122.6 / 10.25 / 7.10 KB` | `+45.8%` | `350.7 KB` | `0.141 ms` | `2.25 ms` | `55.3 KB` |
| **Arch B: Compact Descriptor (`direct-fn`)** | `65.4 / 7.29 / 5.59 KB` | **`+3.7%`** | `111.6 KB` | `0.146 ms` | `2.50 ms` | `49.5 KB` |
| **Arch C: Dirty-Mask Inline** | `116.3 / 10.00 / 7.13 KB` | `+42.3%` | `338.1 KB` | `0.138 ms` | `1.41 ms` | `42.9 KB` |
| **Arch D: Walk-Index (Million, `direct-fn`)** | `67.8 / 7.33 / 5.58 KB` | `+4.3%` | `107.6 KB` | `0.156 ms` | `2.62 ms` | `49.7 KB` |
| **WINNER — Arch B+C (`$blkm` + `direct-fn`)** | **`65.4 / 7.29 / 5.60 KB`** | **`+3.7%` (`-8.4%` min)** | **`107.7 KB` (`3.2×`↓)** | **`0.137 ms`** | **`1.39 ms`** | **`37.0 KB` (`#1`)** |

- One tiny **`570 B` gzipped** runtime interpreter replaces 2 unique closures per component → **3.2× less V8 bytecode heap**, **-28.9% smaller gzip** than Arch A, **-8.4% smaller minified** than `_nnH`, and **#1 fastest** on partial/sparse updates!

---

## 3. Mixed HTML + Component Hole Slots (`Hole-3`) & Sub-Block `.map()`

- **Mixed Dashboard Table + KPI Cards (54 entities, 216 hole slots, 200 updates + 50 conditional toggles):**
  - `Compat VDOM`: `785.69 ms` `ScriptDuration`, `22.29 ms` Layout, **10 state steals + 265 phantom duplicated DOM nodes**
  - `Hole-1` (Isolated Per-Slot Owner): `338.66 ms` (`2.32×`, 0 steals)
  - `Hole-2` (+ Shallow-Equal Prop Skip): `21.21 ms` (`37.04×`, 0 steals)
  - **`Hole-3` (+ Direct Tier-1 `$u(mask)` Fast Path):** **`12.33 ms` (`63.72×` faster `ScriptDuration`!)**, **`4.88×` lower Layout**, **`2.14×` lower heap**, **`96.3%–100%` fewer child renders**, **0 steals, 0 leaks** (~35 lines in `react_compat.js`).
- **Sub-Block `.map()` inside Compat-Bailed Parents (200-row TanStack Table Pattern):**
  - Marking the list host (`<tbody>`) opaque (`__nnPortalTarget = true`) + Row Sub-Block + `$reconcile` LIS: **`34.2×` faster wall (`1,046ms → 30.6ms`) / `17.3×` faster native `taskMs`** (**`76.8×`** on single-cell updates, **`67.1×`** on row swaps, **`11.7×`** on filter/sort).
  - Without opaque host flag, performance drops `7.7×` because `_morphNode` moves all 200 `<tr>`s back and forth.
- **Nested `{cond && <SubBlock />}`:** **`21.9×–34.9×` faster** (`39.6×–41.4×` on updates).
- **Branch-DOM Caching (opt-in for side-effect-free toggles):** `3.1×` faster JS toggle than destroy-and-remount & `22.5×` less pre-GC DOM garbage (same Blink Layout cost).

---

## 4. Chrome 159 Low-Level Primitive Rules (Do's & Don'ts)

| Primitive | Winner (USE) | Trap (AVOID) | Measured Delta |
| :--- | :--- | :--- | :--- |
| **Dynamic Slot / Fragment Swap** | `el.replaceChildren(...)` / `textContent=""` (sole child) or `parent.insertBefore(frag, end)` + `parent.removeChild(cur)` | `new Range()` per op | `new Range()` is **`855 ms`** (O(N²) Blink `Document::ranges_` poison, regresses other Ranges by `8.1×`!) |
| **Event Binding & Cleanup** | `delegated_expando` (`el.$$click = fn`, `= null` on unmount); `indirected_nnEvs` for non-bubbling | `AbortController` per element | `AbortController` is **`17.5×` slower mount, `165.6×` slower unmount, `78.4×` slower re-bind** |
| **Block State Storage** | `closure_holder` (`inst.blk`, **1.6 ns/lookup**); `expando_prop` (`= null` on unmount) if from DOM node | `delete el.__nnBlk` | `delete` is **`16×` slower** unmount than `= null` |
| **Attr / Class / Style Patching** | `el.className = v`, `el.style[k] = v`, `el.disabled = v` (mut) / `el.toggleAttribute` (no-op) | `classList.toggle`, `setAttribute("style")`, `style.cssText` | `className` **`1.55×`** faster; `style[k]` **`1.24×–2.03×`** faster |
