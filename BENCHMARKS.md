# Native Next (`ncc`) — Standardised Benchmarks

Reproducible `next build` vs. `ncc compile` comparison across open-source **Next.js 16 + React 19** App Router applications.

## Environment & Reproduction

- **Generated:** `2026-12-20T19:12:16.351Z`
- **Machine:** AMD Ryzen 7 7700 8-Core Processor               (16 cores) · `win32 x64`
- **Runtimes:** Node `v22.17.0` · `go version go1.27.4 windows/amd64`
- **Methodology:** Cold output directories (`.next/` and `fast_build/` deleted before each run); `NEXT_TELEMETRY_DISABLED=1`; static JS/CSS/font sizes measured recursively on `.next/static` vs. `fast_build/static` (raw + `zlib.gzipSync`).

```bash
go build -o ncc.exe ./cmd/ncc
node scripts/benchmark.mjs --setup
```

## Results

| Project | Stack | Files | `next build` | `ncc compile` | Speedup | Next JS (raw / gz) | `ncc` JS (raw / gz) | JS Reduction |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| **Native Next Marketing Site** (`local`) | Next ^16.0.0 / React ^19.0.0 | 13 | 12.97s | 0.65s | **20.1×** | 594.8 KB / 185.3 KB | 73.9 KB / 29.0 KB | **87.6%** |
| **arhamkhnz/next-shadcn-admin-dashboard** (`fe2ab2e`) | Next 16.5.3 / React ^19.3.1 | 360 | 37.17s | 4.20s | **8.8×** | 4260.9 KB / 1328.3 KB | 3087.1 KB / 873.7 KB | **27.5%** |
| **TailAdmin/free-nextjs-admin-dashboard** (`8075866`) | Next ^16.4.6 / React ^19.3.1 | 430 | 28.72s | 2.98s | **9.6×** | 2934.0 KB / 888.3 KB | 3444.3 KB / 996.8 KB | **-17.4%** |
| **Kiranism/next-shadcn-dashboard-starter** (`52ff8c1`) | Next 16.4.6 / React 19.3.0 | 328 | 37.72s | 17.73s | **2.1×** | 3742.7 KB / 1142.0 KB | 2598.2 KB / 777.8 KB | **30.6%** |
| **aurorascharff/next16-commerce** (`cb8a061`) | Next 16.5.0-canary.3 / React 19.2.6 | 89 | FAIL (20.67s) | 2.60s | **—** | — | 335.8 KB / 120.6 KB | **—** |

## Per-Project Details & Diagnostics

### Native Next Marketing Site
- **Repo:** (local) website/ (`local`) · **TS/TSX files:** 13
- **Next.js:** PASS in 12.97s
  - JS: `594.8 KB` raw / `185.3 KB` gz (13 files) · CSS: `22.8 KB` raw / `5.2 KB` gz (1 files) · Fonts: 3 (123.4 KB)
- **Native Next (`ncc`):** PASS in 0.65s
  - JS: `73.9 KB` raw / `29.0 KB` gz (20 files) · CSS: `39.0 KB` raw / `9.5 KB` gz (2 files) · Fonts: 1 (69.5 KB)

### arhamkhnz/next-shadcn-admin-dashboard
- **Repo:** https://github.com/arhamkhnz/next-shadcn-admin-dashboard (`fe2ab2e`) · **TS/TSX files:** 360
- **Next.js:** PASS in 37.17s
  - JS: `4260.9 KB` raw / `1328.3 KB` gz (105 files) · CSS: `591.3 KB` raw / `104.8 KB` gz (4 files) · Fonts: 97 (2724.1 KB)
- **Native Next (`ncc`):** PASS in 4.20s
  - JS: `3087.1 KB` raw / `873.7 KB` gz (182 files) · CSS: `998.8 KB` raw / `143.4 KB` gz (5 files) · Fonts: 6 (176.6 KB)

### TailAdmin/free-nextjs-admin-dashboard
- **Repo:** https://github.com/TailAdmin/free-nextjs-admin-dashboard (`8075866`) · **TS/TSX files:** 430
- **Next.js:** PASS in 28.72s
  - JS: `2934.0 KB` raw / `888.3 KB` gz (44 files) · CSS: `326.9 KB` raw / `45.8 KB` gz (3 files) · Fonts: 2 (45.9 KB)
- **Native Next (`ncc`):** PASS in 2.98s
  - JS: `3444.3 KB` raw / `996.8 KB` gz (128 files) · CSS: `255.1 KB` raw / `33.6 KB` gz (1 files) · Fonts: 0 (0.0 KB)

### Kiranism/next-shadcn-dashboard-starter
- **Repo:** https://github.com/Kiranism/next-shadcn-dashboard-starter (`52ff8c1`) · **TS/TSX files:** 328
- **Next.js:** PASS in 37.72s
  - JS: `3742.7 KB` raw / `1142.0 KB` gz (83 files) · CSS: `332.5 KB` raw / `52.0 KB` gz (2 files) · Fonts: 83 (1794.7 KB)
- **Native Next (`ncc`):** PASS in 17.73s
  - JS: `2598.2 KB` raw / `777.8 KB` gz (131 files) · CSS: `267.5 KB` raw / `40.6 KB` gz (1 files) · Fonts: 0 (0.0 KB)

### aurorascharff/next16-commerce
- **Repo:** https://github.com/aurorascharff/next16-commerce (`cb8a061`) · **TS/TSX files:** 89
- **Next.js:** FAIL (exit 1) in 20.67s
  ```text
  digest: '2806660162'
}
Error occurred prerendering page "/cart". Read more: https://nextjs.org/docs/messages/prerender-error
[Error: An error occurred in the Server Components render. The specific message is omitted in production builds to avoid leaking sensitive details. A digest property is included on this error instance which may provide additional details about the nature of the error.] {
  digest: '42816226'
}
Export encountered an error on /(store)/cart/page: /cart, exiting the build.
⨯ Next.js build worker exited with code: 1 and signal: null
  ```
- **Native Next (`ncc`):** PASS in 2.60s
  - JS: `335.8 KB` raw / `120.6 KB` gz (35 files) · CSS: `49.3 KB` raw / `8.9 KB` gz (1 files) · Fonts: 0 (0.0 KB)
