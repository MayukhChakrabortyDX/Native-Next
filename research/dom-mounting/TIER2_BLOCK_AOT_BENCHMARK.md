# Native Next (`nat`) — Tier 2 Block AOT Empirical Benchmark & Real-World Audit

> **Date:** 2026-12-27  
> **Browser:** Chrome `159.0.8154.113` (CDP, COOP/COEP `5µs` timer, 1 warmup + median of 5 interleaved runs, double forced GC + `Memory.getDOMCounters`).  
> **Baseline:** Unmodified `internal/construct/runtime/react_compat.js` (`_nnH` + `_morphNode`) vs **Tier 2 Block AOT** (`+110` lines / `+475 B` gz in `react_compat.js`) vs **Tier 1 Pure Bitmask AOT** (`runtime.js` only).

---

## 1. Speed, Memory & Gap-Capture Results (Chrome 159 CDP, 100% DOM Parity)

| Workload | Compat VDOM (Current) | Tier 2 Block AOT | Tier 1 Bitmask AOT | Tier 2 vs VDOM | % of VDOM→Tier-1 Gap Captured |
| :--- | ---: | ---: | ---: | ---: | :---: |
| **W1: 30-Node Dashboard Card** *(3p hook, 1,000×)* | `78.41 ms` (`3.26 MB` peakΔ) | **`4.13 ms`** (`1.00 MB`) | `2.48 ms` (`0.79 MB`) | **`18.97×` faster** (`3.26×` lower peakΔ) | **97.8%** |
| **W2: Non-Trailing Early Return** *(100 sw + 500 upd)* | `28.60 ms` (`376 KB` retΔ) | **`2.68 ms`** (`253 KB`) | — | **`10.67×` faster** (`1.49×` lower retΔ) | — |
| **W3: 200-Row Compat List** *(hook/row, 12k updates)* | `250.50 ms` (`44.7ms` lay, `208` ev) | **`11.16 ms`** (`25.8ms` lay, `8` ev) | `7.00 ms` (`23.7ms` lay) | **`22.44×` faster** (`1.74×` layout, `2.29×` peakΔ) | **98.3%** |
| **W4: `use(Context)` in `if`** *(15-node, 500×)* | `20.09 ms` (`1.32 MB` peakΔ) | **`1.82 ms`** (`0.99 MB`) | — | **`11.01×` faster** (`1.37×` lower retΔ) | — |
| **Interop A: Block wrapping stateful Compat children** *(500×)* | `32.56 ms` | **`2.11 ms`** | — | **`15.44×` faster** (`2.07×` on GP `{children}`) | — |
| **Interop B: Block w/ `{...spreadProps}` + fresh `onClick`** *(500×)* | `14.57 ms` | **`3.27 ms`** | — | **`4.45×` faster** (0 stale closures, 0 leaks) | — |
| **Cold Mount: 100 unique 15-node comps** *(1,500 els)* | `5.31 ms` (`1,112 KB` Δ) | **`4.79 ms`** (`556 KB` Δ) | — | **`1.11×` faster** (**50% less transient heap**) | — |

---

## 2. Real-World Bailout Audit (`next-shadcn-admin-dashboard` 360 files + `website`)

- **Current Tier 1 Pure AOT coverage:** **`83.3%`** of `"use client"` components (`340 / 408`) and **`87.6%`** overall (`560 / 639`).
- **Why the remaining `68` `"use client"` components in `dashboard` bailed (`1,484` `_nnH` calls = `41.0%` of client JSX):**
  - `36.8%` (`25` comps): third-party hooks (`@tanstack/react-table` 12, `@dnd-kit` 7, `react-hook-form` 5, `zustand` 4)
  - `23.5%` (`16` comps): local imported custom hooks (`useSidebar`, `useIsMobile`, `useMail`, `useChat`) — `transform.go:154` passes `externalHooks = nil`
  - `13.2%` (`9` comps): non-trailing `multi-return`
  - `11.8%` (`8` comps): same-file context hooks (`useCarousel`, `useSidebar`, `useChart`) blocked only by `if (!ctx) throw new Error(...)`
  - `4.4%` (`3` comps): Next.js nav hooks (`usePathname`, `useRouter`, `useSearchParams`) — also accounts for **90%** of `website`'s bailed JSX (`Navbar.tsx`)!
- **Critical JSX shape finding:** `70.6%` of Compat-bailed components are **mixed HTML + Component trees** (`77.8%` Component tags, `21.4%` HTML tags), and `16.2%` are pure component wrappers (0 HTML tags). Therefore Tier 2 **must** support child component hole slots and **skip** 0-HTML wrappers.

---

## 3. Tradeoffs & Mandatory Prerequisites

1. **Bundle size tradeoff:** Tier 2 adds **`+475 B` gzip** one-time runtime overhead and **`+8.6%` to `+15.9%` gzip** per compiled component vs `_nnH(...)` (HTML closing tags + dirty-check patchers vs compact `_h(...)`). Gate Tier 2 to Compat-bailed components with **≥ 2 HTML elements** (or dynamic update slots), keeping `_nnH` for 0-HTML component wrappers.
2. **3 `react_compat.js` fixes required before shipping Tier 2:**
   - Isolate `_renderOwner` per Tier 2 child-component slot (prevents unkeyed sibling state stealing on `{cond && <Child />}` remounts).
   - Attach `__nnUpdateProps` / `__nnDispose` reliably even when `parentOwner` is non-null.
   - Call `$unmount()` inside `createRoot().unmount()`.
