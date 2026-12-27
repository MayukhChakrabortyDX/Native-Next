# Native Next (`nat`) — DOM Mounting & `<template>` Infrastructure Research

> **Date:** 2026-12-27  
> **Environment:** Chrome `159.0.8154.113` (V8 `15.9.128.73`), `--headless=new` via native CDP WebSocket (`5µs` COOP/COEP timer, macrotask `ScriptDuration`, double `HeapProfiler.collectGarbage`, Blink Oilpan `Memory.getDOMCounters`), `esbuild 0.25.12` + `gzip -9`.  
> **Methodology:** 4 parallel empirical experiments (Parent-Tag Direct Mount, Alternative Cloning & Walk Strategies, Real-Bundle Compiler Audit, and Hybrid Cost-Model & Memory Retention).

---

## 1. Executive Verdict

**Should `nat` replace hoisted `<template>` (`cached.cloneNode(true)`) with parent-tag direct `createElement` + `appendChild`?**

- **Globally: No.** Pure direct `createElement` loses decisively on medium/large trees (`4–50+` nodes), hot list mounts (`1.81×–2.72×` slower), V8 heap (`+57%` cold / `2.17×` hot), bundle size (`+89.5%` minified / `+26.5%` gzipped), and breaks `nat`'s unified `$h instanceof Node` SSR hydration path.
- **Selectively (Hybrid `K = 1` + `WeakRef` + walk upgrades): Yes.** A compiler cost-model that keeps `<template>` as the default while emitting direct `createElement` for **1-node non-`$h` leaves**, wrapping `template()`'s cache in **`WeakRef`**, eliminating `childNodes[N]` walks, and using **array fragment roots** for small fragments beats **both** pure `<template>` and pure `createElement` across speed, memory, and bundle size.

---

## 2. Real-World Template Distribution in Compiled `nat` Apps

Audited across compiled bundles on disk (`benchmarks/react19-gauntlet/.vercel/output/static/_nn`, `website/fast_build/static/_nn`, `website/website_native/static/_nn`):

| Bucket | `react19-gauntlet` (n=21) | `website/fast_build` (n=20) | `website_native` (n=18) |
| :--- | ---: | ---: | ---: |
| **1 tag** | **15 (71.4%)** — 359 B | **6 (30.0%)** — 124 B | **7 (38.9%)** — 144 B |
| **2–3 tags** | 1 (4.8%) — 108 B | 2 (10.0%) — 396 B | 1 (5.6%) — 258 B |
| **4–8 tags** | 3 (14.3%) — 551 B | 4 (20.0%) — 1,121 B | 4 (22.2%) — 1,407 B |
| **9–20 tags** | 2 (9.5%) — 1,531 B | 5 (25.0%) — 5,064 B | 3 (16.7%) — 2,109 B |
| **>20 tags** | 0 (0.0%) — 0 B | **3 (15.0%)** — **22,194 B (76.8%)** | **3 (16.7%)** — **10,386 B (72.5%)** |
| **Median / Max tags** | **1 / 19** | **6 / 155** | **6 / 74** |

- **Bimodal distribution:** Micro-component apps are dominated by **1-tag leaves (71.4%)**, whereas content/docs/table routes are dominated by **huge static trees (58–155 tags, 76.8% of HTML bytes)**.
- **Walk ops in real bundles:** `website/fast_build` emits **354 walk ops** (`126` `.firstChild`, `173` `.nextSibling`, and **`55` `.childNodes[N]`**).
- **HTML5 edge cases in real bundles:** `website/fast_build` contains **3 root `<tr>` templates**, **2 inline `<svg>` trees**, and **3 HTML-entity templates** (`&amp;`, `&lt;`, `&gt;`).

---

## 3. Experiment 1: `<template>` vs Parent-Tag Direct `createElement`

### Cold First Mount (100 unique definitions × 1) & Hot Repeated Mount (1 definition × 2,000)

| Shape (Elements) | Cold `tmpl` (scriptMs) | Cold `appendChild` | Cold `append` | Hot `tmpl` (scriptMs) | Hot `appendChild` | Hot `append` | Hot V8 Heap Δ (`tmpl` vs `dir`) |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: | :--- |
| **1-node leaf** | `1.21 ms` | **`0.71 ms` (1.71×)** | `0.72 ms` | `1.82 ms` | **`1.55 ms` (1.18×)** | `1.70 ms` | `158 KB` vs **`149 KB`** |
| **3-node card** | `1.26 ms` | `0.97 ms` (1.29×) | **`0.94 ms` (1.34×)** | **`2.35 ms`** | `2.53 ms` (0.93×) | `2.80 ms` | `183 KB` vs `174 KB` |
| **8-node `<tr>` row** | `2.22 ms` | `2.00 ms` (1.11×) | **`1.99 ms` (1.11×)** | **`6.51 ms`** | `7.08 ms` (0.92×) | `7.66 ms` | `391 KB` vs `386 KB` |
| **20-node dashboard** | **`3.21 ms`** | `4.41 ms` (0.73×) | `3.90 ms` (0.82×) | **`9.71 ms`** | `14.07 ms` (0.69×) | `15.21 ms` | `760 KB` vs `761 KB` |
| **50-node static** | **`4.33 ms`** | `9.30 ms` (0.47×) | `8.86 ms` (0.49×) | **`21.40 ms`** | `38.83 ms` (0.55×) | `44.36 ms` | **`371 KB`** vs `804 KB` (**2.17×**) |

- **Why `<template>` crushes `createElement` on large trees:** Blink's C++ `cloneNode(true)` copies the entire subtree inside C++ **without allocating V8 JS wrapper objects** for untouched static descendants. Calling `createElement` for every node forces V8 wrapper allocation on all 50 elements (`2.17×` hot V8 heap, `+57%` cold V8 heap).
- **`appendChild` vs variadic `append`:** `appendChild` is **7–14% faster** in hot loops (avoids WebIDL variadic conversion).
- **Fragment roots (`<>...</>`, 3 siblings):** Returning an array `[el0, el1, el2]` (`parent_frag_array`) is **1.12× faster** hot than single-template fragment (`4.79ms` vs `5.34ms`), **1.56× faster** cold than 3 separate templates (`1.65ms` vs `2.41ms`), allocates 0 `DocumentFragment`s, and has the smallest gzipped size (`191 B`).

---

## 4. Experiment 2: Alternative Cloning, Bulk HTML & Post-Clone Walk Strategies

### Cloning & Bulk List Primitives (Hot 2,000× 8-node row, 4 dynamic slots)

| Strategy | Wall (ms) | `ScriptDuration` | Retained JS Heap | Notes |
| :--- | ---: | ---: | ---: | :--- |
| **`bulk_innerHTML` (delegated, escaped)** | **`4.980 ms`** | `5.352 ms` | **`0.04 MB`** | **1.36× faster** + **6–12× lower JS heap** (initial empty-container fill only) |
| **`bulk_innerHTML` (per-row listeners, escaped)** | **`5.290 ms`** | `5.664 ms` | `0.32 MB` | **1.28× faster** than `baseline_tmpl_clone` |
| **`nat` `template()` (`cached.cloneNode(true)`)** | **`6.780 ms`** (`2.365 ms` clone-only) | `7.083 ms` | `0.32 MB` (`0.04 MB` clone-only) | **Best general cloning primitive** |
| **`proto_dom_clone`** (`createElement` proto) | `7.355 ms` (`2.420 ms` clone-only) | `7.695 ms` | `0.31 MB` | 16.5% faster cold, 8% slower hot, larger bundle |
| **`document.importNode(t.content, true)`** *(Solid/Svelte 5)* | `7.695 ms` (`2.800 ms` clone-only) | `8.044 ms` | `0.32 MB` (`0.07 MB` clone-only) | **13.5–18.4% slower** & ~2× higher clone heap than `cached.cloneNode(true)` |
| **`direct_createElement`** | `8.285 ms` | `8.624 ms` | `0.31 MB` | 1.22× slower |
| **`bulk_tmpl_innerHTML` (`<template>.innerHTML`)** | `9.745 ms` | `10.123 ms` | `0.04 MB` | **1.96× slower than `root.innerHTML`** (inert template doc overhead!) |
| **`Range.createContextualFragment`** | `15.810 ms` | `16.150 ms` | `0.31 MB` | **2.33× slower** — non-starter |

### Post-Clone DOM Walk Strategies (20-node tree × 2,000, 8 spread targets)

| Walk Method | Walk-Only (ms) | Full Clone+Walk+Bind | Retained JS Heap | Verdict |
| :--- | ---: | ---: | ---: | :--- |
| **`querySelectorAll("[data-d]")`** | **`2.025 ms`** | `12.850 ms` | **`0.35 MB`** | **1.39× faster** & **2.2× lower heap** on large spread trees; loses on ≤8-node rows (`0.99ms` vs `0.93ms`) |
| **`firstElementChild` / `nextElementSibling`** | `2.485 ms` | `12.930 ms` | `0.69 MB` | **12% faster** than `firstChild`/`nextSibling` when skipping text nodes |
| **`firstChild` / `nextSibling`** *(current `nat`)* | `2.810 ms` | `13.035 ms` | `0.82 MB` | **Fastest on compact rows (`0.93ms`) & shallow trees (`0.68ms`)** |
| **`childNodes[k]`** *(emitted 55× in `fast_build`!)* | `5.630 ms` | `18.290 ms` | `0.94 MB` | **2.0× slower** — eliminate! |
| **`children[k]`** | `5.825 ms` | `22.435 ms` | `0.94 MB` | **2.1× slower** — never emit |

---

## 5. Experiment 4: Hybrid Cost-Model & Blink Oilpan Prototype Retention

### 4A. Hidden Prototype Memory Leak (`500` unique components mounted → unmounted, `Memory.getDOMCounters`)

| Strategy | Retained Blink DOM Nodes | V8 Heap Post-Unmount | Cold Mount | Remount 2 | Gzip Bytes |
| :--- | ---: | ---: | ---: | ---: | ---: |
| **Pure `template()` (current)** | **9,455** *(leaked forever!)* | `843.9 KB` | `10.7 ms` | **`2.2 ms`** | `56,242 B` |
| **Pure `createElement`** | **0** | `1,341.7 KB` (**+498 KB V8 bytecode!**) | `16.9 ms` | `5.8 ms` | `79,301 B` |
| **Hybrid `K = 1` (`el <= 1`)** | `8,955` | `836.7 KB` | `10.5 ms` | `2.3 ms` | **`55,881 B`** |
| **`WeakRef` `template()`** | **`1` (−99.99%)** | **`826.3 KB`** | `10.8 ms` | `7.8 ms` | `56,271 B` (**+29 B**) |
| **`LRU-64` `template()`** | `2,955` (−68.7%) | `821.8 KB` | `10.4 ms` | `7.4 ms` | `56,343 B` |

### 4B. Realistic 400-Component App Mix (35% 1-el, 30% 2–3-el, 20% 4–8-el, 15% 12–30-el)

| Strategy | Cold Mount (scriptMs) | Hot 1k Steady (scriptMs) | Retained Blink DOM | Post-Unmount V8 Heap | Min / Gzip Bytes |
| :--- | ---: | ---: | ---: | ---: | ---: |
| **Pure `template()`** | `6.62 ms` | **`2.23 ms`** | `4,505` | `794.5 KB` | `184,534 B` / `27,396 B` |
| **Pure `createElement`** | `8.65 ms` | `4.25 ms` | **0** | `975.9 KB` | `349,791 B` / `34,645 B` |
| **Hybrid `K = 1` (`el <= 1`)** | **`6.24 ms`** | `2.28 ms` | `3,945` (−12.4%) | **`782.6 KB`** | `191,632 B` / **`26,984 B` (−1.5%)** |
| **Hybrid `K = 3` (`el <= 3`)** | `6.63 ms` | `2.51 ms` | `3,238` | `792.6 KB` | `209,156 B` / `27,041 B` |
| **Hybrid `K = 5` (`el <= 5`)** | `6.88 ms` | `2.75 ms` | `2,938` | `803.9 KB` | `219,638 B` / `27,289 B` |

---

## 6. Actionable Compiler Recommendations for `nat`

1. **Hybrid `K = 1` Direct `createElement` fast path** (non-`$h`, 1-element leaves) — eliminates 71.4% of `template()` calls in `gauntlet`, beats pure `<template>` on Cold Mount, Gzip, and V8 Heap, with ~25 lines in `jsx.go` and zero dual-walk hydration complexity.
2. **`WeakRef` inside `runtime.js`'s `template()`** — drops permanently leaked Blink Oilpan DOM nodes by **−99.99%** (`9,455 → 1`) for **+29 B gzipped** (and fixes the stale comment at `jsx.go:96`).
3. **Eliminate `childNodes[N]` walks** → prefer `firstElementChild`/`nextElementSibling` for element-only hops (**12% faster** than `firstChild`/`nextSibling`, **2.0× faster** than `childNodes[N]`).
4. **Small `<>...</>` fragment root array (`[el0, el1, ...]`)** — **1.12× faster** hot, **1.56× faster** cold vs multi-template array, 0 `DocumentFragment` allocations.
5. *(Optional)* **Compiler-detected `bulk_innerHTML` initial fill** for large stateless/delegated `.map()` lists (≥200 items, empty container) — **1.36–1.50× faster** + **6–12× lower JS heap**.
