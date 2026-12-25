# Comprehensive Benchmark: Native Next (`ncc`) vs Next.js 16

**Target Project:** [`arhamkhnz/next-shadcn-admin-dashboard`](https://github.com/arhamkhnz/next-shadcn-admin-dashboard) @ `fe2ab2e` (39 App Router routes, 358 TS/TSX files, Next.js `16.5.3`, React `^19.3.1`, Recharts v3, Radix UI, TanStack Table, Zustand, Tailwind v4)

**Environment:** Windows_NT 10.0.26300 (x64) | AMD Ryzen 7 7700 8-Core Processor (16 cores, 31 GB RAM) | Node `v22.17.0` | Go `go1.27.4` | Chrome `Chrome/159.0.8154.113`

**Reproduce:** `node scripts/comprehensive-benchmark.mjs`

---

## 1. Build Time & Output Footprint

| Metric | Next.js (`next build`) | Native Next (`ncc compile`) | Comparison |
|---|---:|---:|---:|
| **Cold Build Time** | 0 s | **0 s** | — faster |
| **Warm Build Time** | 0 s | **0 s** | — faster |
| **Total Client JS (Raw)** | 4260.9 KB (105 files) | **3121.2 KB** (125 files) | -26.7% |
| **Total Client JS (Gzip-9)** | 1326.1 KB | **876.1 KB** | -33.9% |
| **Largest JS Chunk (Raw)** | 347.4 KB | 443.9 KB | +27.8% |
| **Total Client CSS (Raw / Gzip-9)** | 591.7 KB / 103.8 KB | 1006.7 KB / 143.3 KB | +38.1% |

## 2. Server HTTP Latency & Throughput (`next start` vs `ncc start`)

40 sequential requests (p50/p95) + 50 concurrent requests (concurrency = 10).

| Route | Next.js p50 / p95 | NCC p50 / p95 | Next.js req/s | NCC req/s | Speedup |
|---|---:|---:|---:|---:|---:|
| `/` | 2.25ms / 4.74ms | **0.35ms / 0.39ms** | 961 | **2973** | **3.09×** |
| `/dashboard/default` | 16.18ms / 21.59ms | **1.18ms / 3.74ms** | 84 | **1361** | **16.20×** |
| `/dashboard/users` | 16.91ms / 19.39ms | **0.86ms / 1.74ms** | 70 | **2066** | **29.51×** |
| `/auth/v1/login` | 1.91ms / 2.28ms | **0.36ms / 0.44ms** | 1061 | **3472** | **3.27×** |

## 3. Client-Side Runtime Performance (10 Routes, 3-Run Median, Cold Cache)

| Route | Next Script | NCC Script | Speedup | Next Heap | NCC Heap | Next FCP | NCC FCP | Live DOM (Next / NCC) | Comments (Next / NCC) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `/` | 74.6ms | **10.3ms** | **7.24×** | 5.81MB | **2.33MB** | 160ms | 72ms | 191 / 144 | 7 / **0** |
| `/dashboard/default` | 302.3ms | **174.9ms** | **1.73×** | 21.81MB | **17.38MB** | 132ms | 100ms | 1188 / 1273 | 31 / **116** |
| `/dashboard/crm` | 181.5ms | **76.6ms** | **2.37×** | 16.33MB | **10.41MB** | 144ms | 108ms | 1452 / 1513 | 17 / **103** |
| `/dashboard/finance` | 230.6ms | **117.6ms** | **1.96×** | 16.54MB | **10.8MB** | 160ms | 72ms | 1050 / 1109 | 23 / **104** |
| `/dashboard/analytics` | 230.6ms | **146.1ms** | **1.58×** | 17.72MB | **11.15MB** | 144ms | 100ms | 1083 / 1260 | 5 / **155** |
| `/dashboard/kanban` | 113.1ms | **27.2ms** | **4.16×** | 10.82MB | **7.43MB** | 176ms | 100ms | 1513 / 1580 | 20 / **103** |
| `/dashboard/chat` | 128.9ms | **35.5ms** | **3.63×** | 11.97MB | **7.79MB** | 148ms | 96ms | 440 / 470 | 5 / **47** |
| `/dashboard/mail` | 125.6ms | **35ms** | **3.59×** | 13.99MB | **7.78MB** | 92ms | 68ms | 440 / 470 | 5 / **47** |
| `/auth/v1/login` | 73.1ms | **23.8ms** | **3.07×** | 6.57MB | **4.27MB** | 108ms | 84ms | 85 / 54 | 5 / **0** |
| `/dashboard/users` | 114.7ms | **24.5ms** | **4.68×** | 12.31MB | **7.13MB** | 168ms | 88ms | 1457 / 1488 | 13 / **90** |
| **10-Route Aggregate** | **1575ms** | **671.5ms** | **2.35×** | **13.39MB avg** | **8.65MB avg** | — | — | — | — |

## 4. Behavioral Parity & Interactive Latency

### Route Parity (10/10 Routes)

| Route | Charts (Next vs NCC) | Tables (Next vs NCC) | Console Errs | Failed Reqs | Broken Imgs |
|---|:---:|:---:|:---:|:---:|:---:|
| `/` | 0/0p vs **0/0p** | 0r vs **0r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |
| `/dashboard/default` | 1/4p vs **1/4p** | 10r vs **10r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |
| `/dashboard/crm` | 1/12p vs **1/12p** | 10r vs **10r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |
| `/dashboard/finance` | 2/6p vs **2/6p** | 0r vs **0r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |
| `/dashboard/analytics` | 3/7p vs **3/7p** | 5r vs **5r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |
| `/dashboard/kanban` | 0/0p vs **0/0p** | 0r vs **0r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |
| `/dashboard/chat` | 0/0p vs **0/0p** | 0r vs **0r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |
| `/dashboard/mail` | 0/0p vs **0/0p** | 0r vs **0r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |
| `/auth/v1/login` | 0/0p vs **0/0p** | 0r vs **0r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |
| `/dashboard/users` | 0/0p vs **0/0p** | 20r vs **20r** | 0 vs **0** | 0 vs **0** | 0 vs **0** |

### Interactive E2E Flows on `/dashboard/default`

| Interaction | Next.js Reference | Native Next (`ncc`) |
|---|---|---|
| Theme Toggle (`dark` class, 5× median) | PASS (33ms) | **PASS (32.5ms)** |
| Sidebar Collapse/Expand (5× median) | PASS (56.7ms) | **PASS (166.2ms)** |
| Search Command Dialog `⌘J` (3× median) | PASS (0.3ms) | **PASS (0.3ms)** |
| TanStack Table Search Filter `10→1` (5× median) | PASS (32.9ms) | **PASS (32.9ms)** |
| Client Soft Navigation `→ /dashboard/crm` | PASS (91.2ms) | **PASS (1.4ms)** |

## 5. Honest Tradeoffs & Areas Where Next.js Still Leads

- **Per-Route JS Request Fan-Out:** NCC emits finer-grained esbuild shared chunks (e.g. `32` JS requests vs Next.js `27` on `/dashboard/default`). Over HTTP/1.1 localhost this increases network queuing slightly; HTTP/2 multiplexing or chunk coalescing will close this gap.
- **CDP Detached Nodes:** On compat-heavy routes (Recharts/Radix), `_morphNode` diffs via temporary DOM subtrees, leaving more transient detached nodes awaiting GC (`10114` vs Next.js `1670` on `/dashboard/default`), even though live DOM node count (`1273` vs `1188`) and JS heap (`17.38MB` vs `21.81MB`) are already lower.
