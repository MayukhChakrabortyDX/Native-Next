# Native Next (`ncc`) — Client-Side Runtime Performance Benchmarks

Real headless Chrome (CDP) measurements comparing `next start` vs. `ncc start` (**median of 3 cold-cache navigations** + 1 discarded warmup per route, `1280×800`).

## Environment & Reproduction

- **Generated:** `2026-12-20T19:38:23.049Z`
- **Machine:** AMD Ryzen 7 7700 8-Core Processor               (16 cores) · `win32 x64`
- **Runtime:** Node `v22.17.0`

```bash
node scripts/perf-benchmark.mjs
```

## Results (Median of 3 Runs)

| Route | Metric | Next.js (`next start`) | Native Next (`ncc start`) | Delta |
|---|---|---:|---:|---:|
| **Native Next Marketing Site (`/`)** | **Route JS Decoded** | 471.0 KB (8 reqs) | **46.6 KB** (14 reqs) | **-90.1%** |
| | **V8 Script Exec Time** | 13.2 ms | **3.2 ms** | **-75.5%** |
| | **JS Heap Used** | 3.08 MB | **1.25 MB** | **-59.4%** |
| | **TTFB** | 1.6 ms | **0.3 ms** | -81.3% |
| | **FCP** | 40.0 ms | **180.0 ms** | +350.0% |
| | **LCP** | 40.0 ms | **212.0 ms** | +430.0% |
| | **DOMContentLoaded / Load** | 11.6 ms / 54.1 ms | **138.8 ms / 217.6 ms** | +302.2% |
| | **Layout + Style Time** | 15.0 ms | **32.3 ms** | +115.4% |
| | **DOM Nodes / Console Errs** | 801 / 0 | 1281 / 0 | — |
| **Native Next Marketing Site (`/docs`)** | **Route JS Decoded** | 471.0 KB (8 reqs) | **36.3 KB** (9 reqs) | **-92.3%** |
| | **V8 Script Exec Time** | 12.3 ms | **2.9 ms** | **-76.2%** |
| | **JS Heap Used** | 2.87 MB | **0.98 MB** | **-65.9%** |
| | **TTFB** | 1.4 ms | **0.3 ms** | -78.6% |
| | **FCP** | 40.0 ms | **168.0 ms** | +320.0% |
| | **LCP** | 40.0 ms | **168.0 ms** | +320.0% |
| | **DOMContentLoaded / Load** | 10.3 ms / 49.0 ms | **147.5 ms / 226.4 ms** | +362.0% |
| | **Layout + Style Time** | 11.2 ms | **23.8 ms** | +112.7% |
| | **DOM Nodes / Console Errs** | 290 / 0 | 243 / 0 | — |
| **arhamkhnz/next-shadcn-admin-dashboard (`/dashboard/default`)** | **Route JS Decoded** | 1381.3 KB (25 reqs) | **1074.5 KB** (67 reqs) | **-22.2%** |
| | **V8 Script Exec Time** | 230.4 ms | **37.4 ms** | **-83.8%** |
| | **JS Heap Used** | 24.16 MB | **10.39 MB** | **-57.0%** |
| | **TTFB** | 18.4 ms | **2.8 ms** | -84.8% |
| | **FCP** | 152.0 ms | **80.0 ms** | -47.4% |
| | **LCP** | 152.0 ms | **124.0 ms** | -18.4% |
| | **DOMContentLoaded / Load** | 147.7 ms / 399.4 ms | **21.3 ms / 21.3 ms** | -94.7% |
| | **Layout + Style Time** | 88.7 ms | **121.8 ms** | +37.3% |
| | **DOM Nodes / Console Errs** | 1669 / 0 | 5766 / 0 | — |
| **TailAdmin/free-nextjs-admin-dashboard (`/en`)** | **Route JS Decoded** | 2007.7 KB (24 reqs) | **24.1 KB** (3 reqs) | **-98.8%** |
| | **V8 Script Exec Time** | 84.5 ms | **1.3 ms** | **-98.5%** |
| | **JS Heap Used** | 10.79 MB | **0.85 MB** | **-92.1%** |
| | **TTFB** | 3.4 ms | **2.3 ms** | -32.4% |
| | **FCP** | 60.0 ms | **36.0 ms** | -40.0% |
| | **LCP** | 60.0 ms | **36.0 ms** | -40.0% |
| | **DOMContentLoaded / Load** | 23.9 ms / 90.9 ms | **19.3 ms / 19.4 ms** | -78.7% |
| | **Layout + Style Time** | 50.7 ms | **3.6 ms** | -92.9% |
| | **DOM Nodes / Console Errs** | 1636 / 0 | 53 / 0 | — |
| **Kiranism/next-shadcn-dashboard-starter (`/dashboard/overview`)** | **Route JS Decoded** | 0.0 KB (0 reqs) | **0.0 KB** (0 reqs) | **—** |
| | **V8 Script Exec Time** | 0.1 ms | **0.1 ms** | **0.0%** |
| | **JS Heap Used** | 0.76 MB | **0.76 MB** | **0.0%** |
| | **TTFB** | 4.1 ms | **1.3 ms** | -68.3% |
| | **FCP** | 20.0 ms | **20.0 ms** | 0.0% |
| | **LCP** | 20.0 ms | **20.0 ms** | 0.0% |
| | **DOMContentLoaded / Load** | 9.2 ms / 9.4 ms | **6.6 ms / 6.8 ms** | -27.7% |
| | **Layout + Style Time** | 2.1 ms | **5.0 ms** | +138.2% |
| | **DOM Nodes / Console Errs** | 19 / 0 | 19 / 0 | — |
| **aurorascharff/next16-commerce (`/`)** | **Route JS Decoded** | 0.0 KB (0 reqs) | **0.0 KB** (0 reqs) | **—** |
| | **V8 Script Exec Time** | 2.5 ms | **0.1 ms** | **-95.2%** |
| | **JS Heap Used** | 0.96 MB | **0.76 MB** | **-20.8%** |
| | **TTFB** | 0.0 ms | **1.3 ms** | — |
| | **FCP** | 36.0 ms | **16.0 ms** | -55.6% |
| | **LCP** | 36.0 ms | **16.0 ms** | -55.6% |
| | **DOMContentLoaded / Load** | 20.3 ms / 21.7 ms | **6.1 ms / 6.3 ms** | -71.0% |
| | **Layout + Style Time** | 10.5 ms | **3.6 ms** | -66.0% |
| | **DOM Nodes / Console Errs** | 393 / 0 | 19 / 0 | — |
