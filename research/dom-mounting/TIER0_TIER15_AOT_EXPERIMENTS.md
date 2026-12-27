# Native Next (`nat`) — Tier 0, Tier 1.5, `cn()` Folding & Tier 2 Spread/Ref Experiments (Chrome 159 CDP)

> **Date:** 2026-12-27  
> **Browser:** Chrome `159.0.8154.113` (V8 `15.9.128.73`), COOP/COEP `5µs` timer, 1 warmup + median of 5 interleaved runs, double forced GC + `Memory.getDOMCounters`, `esbuild 0.25.12` + `gzip -9` / `brotli -11`.  
> **Audit Target:** `tests/next-shadcn-admin-dashboard` (360 files, 639 JSX components, 166 `lucide-react` imports, 496 `cn()` calls, 119 stateless UI wrappers).

---

## Ranked Yield Matrix (Speed, Memory, Wire Size & Real-World AOT Coverage)

| Rank | Optimization | Speedup (Chrome 159 CDP) | Memory / Blink DOM | Bundle Size (Gzip / Brotli) | Safety / Gate |
| :-: | :--- | :--- | :--- | :--- | :--- |
| **1** | **Tier 0: `lucide-react` Inline `<svg>` Folding** *(99.2% of 481 JSX sites!)* | **`2.76×`** cold mount, **`3.86×`** warm mount, **`1,437×`** parent re-renders (`373.8ms → 0.26ms`) | **`-61.4%` JS heap** (`259 → 100 KB`), eliminates 80 detached anchors | **`-66.3%` gz / `-67.7%` br** (`15.3 KB → 5.6 KB` br across 481 sites; `-74.8%` full app gz) | Always prefer **inline `<svg>` (no `xmlns`)** over `<symbol>/<use>` (`<use>` adds `+65%` Blink DOM nodes via ShadowRoots & `1.58×` slower layout!) |
| **2** | **Tier 1.5: Size-Budgeted Stateless Wrapper Inlining** *(+ Tier 1.2 Static-Spread Elimination)* | **`2.35×`** cold mount (`4.34ms → 1.84ms`, 729 wrappers) | **`2.75×` lower heap** (`648 → 236 KB`, `-63.6%`) | **`1.61×` SMALLER** (`6.09 KB → 3.78 KB` gz) when gated! | Gate: `B <= 150 \|\| (B <= 450 && N*B <= 8000) \|\| N <= 3` (never inline `Card 404B × 110`; use T1.2 Static-Spread Elimination instead!) |
| **3** | **Tier 2: `OP_SPREAD` + `OP_REF` + `<form>`/`<svg>` + `minTags=1`** | **`8.3×–9.2×`** wall (`2.1×–2.2×` `ScriptDuration`), `501/501` React 19 ref cleanup parity | **`1.55×–3.42×` lower peak heap Δ**, `0` leaks | **`+580 B` gz** (`+13 B` for `OP_REF` alone) | Mandatory prerequisite for Tier 1.5 (`99.2%` of `components/ui/*` use `{...props}`). Lifts total dashboard AOT from **`93.6%` → `94.8%`** alone, **`97.0%` (`620/639`)** with Tier 1.5! |
| **4** | **Compile-Time `cn()` Folding + Empty Fast-Path + 1-Entry Memo** *(496 calls in dashboard)* | **`5.0×`** on empty `className`, **`1.31×`** overall DOM, **`9.25×`** updates under LRU thrash | `-4%` heap | Neutral (rarely tree-shakes `cn`/`twMerge` out of full routes) | **NEVER** use naive concat on unknown `className` (breaks `24–76/1000` nodes!) or skip conflict merging on Cat 3 (`21.8%` have real Tailwind conflicts). |
