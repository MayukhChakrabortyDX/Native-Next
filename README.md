<p align="center">
  <img src="website/public/icon.png" alt="Native Next logo" width="76" height="76" />
</p>

<h1 align="center">Native Next (<code>ncc</code>)</h1>

<p align="center">
  <strong>Ahead-of-Time Go compiler for Next.js 16 + React 19 App Router.</strong><br/>
  Compiles React &amp; Next.js into hoisted <code>&lt;template&gt;</code> elements, a Flat State Tree (<code>$T</code>), and Vercel Build Output API v3 — with zero VDOM overhead.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+" />
  <img src="https://img.shields.io/badge/Next.js-16_App_Router-000000?style=flat-square&logo=next.js&logoColor=white" alt="Next.js 16" />
  <img src="https://img.shields.io/badge/React-19-149ECA?style=flat-square&logo=react&logoColor=white" alt="React 19" />
  <img src="https://img.shields.io/badge/Output-Vercel_Build_Output_API_v3-000000?style=flat-square&logo=vercel&logoColor=white" alt="Vercel Build Output API v3" />
</p>

---

## Why Native Next?

`ncc` is a strict **Next.js 16 + React 19 App Router** compiler written in Go. Instead of shipping a Virtual DOM reconciler and per-hook closure trees to the browser, `ncc`:

- **Hoists static JSX into `<template>` elements** cloned in C++ (`cloneNode(true)`) with direct DOM-walk bindings and single-text-node string coalescing.
- **Stores reactive state in a Flat State Tree (`$T`)** — numeric-slot state frames (`$.v[i]`) with zero-copy borrowed parent references (`$w(null, ...)`), eliminating per-signal closures.
- **Enforces the Principle of Templates** — Pure AOT constructors run **once**; prop and state changes propagate directly through signals, and anchorless single-child containers (`<ul>{items.map(...)}</ul>`) emit zero comment anchors.
- **Preserves full RSC & ecosystem parity** — Server Components stay in `functions/_rsc/*` (bundled with `Conditions: ["react-server"]` and `next.config.*` `turbopack.resolveAlias`), named-export island stubs tree-shake unused barrel exports, and third-party React libraries (Radix UI, TanStack Table, Recharts, Zustand, Clerk, next-intl) run seamlessly through `@native-next/react-compat`.
- **Uses official parsers only** — zero custom regex lexers: Microsoft `tsgo` (AST + strict semantic type checking), `esbuild`, `tdewolff/parse/v2/css`, `tidwall/jsonc`, and `godotenv`.

---

## Benchmarks (Real Open-Source Next.js 16 + React 19 Apps)

Cold builds (`next build` vs `ncc compile`) and headless Chrome CDP runtime (`next start` vs `ncc start`) on an **AMD Ryzen 7 7700 (16 cores) · Windows 11 x64 · Node `v22.17.0` · Go `1.27.4`**. Zero dependency patches.

### Cold Compilation & Static JS

| Open-Source Repository | Files | `next build` | `ncc compile` | Speedup | JS Delta (raw / gz) |
|---|---:|---:|---:|---:|---:|
| [`arhamkhnz/next-shadcn-admin-dashboard`](https://github.com/arhamkhnz/next-shadcn-admin-dashboard) | 360 | 37.17s | **4.20s** | **8.8×** | **-27.5% / -34.2%** |
| [`TailAdmin/free-nextjs-admin-dashboard`](https://github.com/TailAdmin/free-nextjs-admin-dashboard) | 430 | 28.72s | **1.92s** | **15.0×** | +0.5% *(2,948 vs 2,934 KB)* |
| [`Kiranism/next-shadcn-dashboard-starter`](https://github.com/Kiranism/next-shadcn-dashboard-starter) | 328 | 37.72s | **17.73s** | **2.1×** | **-30.6% / -31.9%** |
| [`aurorascharff/next16-commerce`](https://github.com/aurorascharff/next16-commerce) | 89 | FAIL *(needs DB)* | **2.60s** | — | 335.8 KB / 120.6 KB |

### Client-Side Runtime (`arhamkhnz` · `/dashboard/default` · Chrome CDP Median)

| Metric | Next.js (`next start`) | Native Next (`ncc start`) | Delta |
|---|---:|---:|---:|
| **V8 Script Execution Time** | 230.4 ms | **37.4 ms** | **-83.8% (6.2× faster)** |
| **JS Heap Used** | 24.16 MB | **10.39 MB** | **-57.0% (2.3× less)** |
| **TTFB / FCP / LCP** | 18.4 / 152 / 152 ms | **2.8 / 80 / 124 ms** | **6.6× / 1.9× / 1.2×** |
| **Route JS Decoded** | 1,381.3 KB (25 reqs) | **1,074.5 KB** (67 reqs) | **-22.2%** |
| **Console Errors** | 0 | **0** | Parity |

> Full tables, honest list of areas where `ncc` is currently behind baseline (HTTP chunk fan-out, Layout+Style recalc, TailAdmin partial client hydration, Google Fonts self-hosting), and raw JSON outputs live in [BENCHMARKS.md](BENCHMARKS.md) and [PERF_BENCHMARKS.md](PERF_BENCHMARKS.md).

---

## Quick Start

### 1. Prerequisites
- **Go 1.27+**
- **Node.js 22+**
- **Git**

### 2. Setup `tsgo` & Build `ncc`
```powershell
# Clone & wire Microsoft TypeScript-Go (tsgo) AST/checker shim into .tsgo/
./scripts/setup_tsgo.ps1

# Build the ncc CLI binary
go build -o ncc.exe ./cmd/ncc
```

### 3. Compile, Run Locally, or Deploy to Vercel
```bash
# Compile any Next.js 16 App Router project to Vercel Build Output API v3
./ncc.exe compile ./my-app -o ./my-app/.vercel/output

# Serve locally with persistent Node.js RSC / API / Middleware worker
./ncc.exe start ./my-app/.vercel/output --port 3000

# Deploy prebuilt output directly to Vercel
cd my-app
vercel deploy --prebuilt --prod
```

---

## Compiler Pipeline

| Stage | Package | Responsibility |
|---|---|---|
| **01 · Understand** | `internal/understand` | `tsgo` AST parse, App Router scan, layout CSS discovery, RSC Server→Client boundary & named-export graph |
| **02 · Transform** | `internal/transform` | Hoisted `<template>`, anchorless single-child containers, static loop unrolling, `$T` state-tree lowering, `'use server'` RPC extraction |
| **03 · Construct** | `internal/construct` | Strict `tsgo` semantic type checking, named-export `_isl_*.js` stubs, `@native-next/runtime` & `@native-next/react-compat` staging |
| **04 · Bundle** | `internal/bundle` | `esbuild` client chunks, `react-server` RSC functions, Node.js API & middleware bundles, compile-time raw HTML SSG, Vercel `config.json` |

For the full design deep-dive, see [ARCHITECTURE_WHITEPAPER.md](ARCHITECTURE_WHITEPAPER.md).

---

## Repository Structure

```text
.
├── cmd/ncc/                    # CLI entrypoint (`compile`, `start`, `dev`, `inspect`)
├── internal/
│   ├── understand/             # Stage 1: tsgo AST, App Router scanner, RSC boundary graph
│   ├── transform/              # Stage 2: AOT JSX-to-template compiler, $T lowering, CSS modules
│   ├── construct/              # Stage 3: Strict tsgo checker, runtime/compat/shims staging
│   ├── bundle/                 # Stage 4: esbuild bundling, SSG, Vercel Build Output API v3
│   ├── build/                  # End-to-end pipeline orchestration & adapter wiring
│   └── dev/                    # Local server (`ncc start`) with persistent Node worker
├── modules/                    # Standalone stage binaries (understand, transform, construct, bundle)
├── pkg/adapter/                # Typed stage boundary interfaces
├── scripts/                    # setup_tsgo.ps1, tsshim.go.tmpl, benchmark.mjs, perf-benchmark.mjs
├── website/                    # Marketing, docs, support matrix & benchmarks site (Next.js 16)
├── examples/                   # Small test apps (basic-app, real-app, stress-app)
├── BENCHMARKS.md               # Standardised compile & bundle benchmark report
├── PERF_BENCHMARKS.md          # Standardised Chrome CDP client-side perf report
└── ARCHITECTURE_WHITEPAPER.md  # Compiler & Flat State Tree architecture whitepaper
```

---

## Reproducing Benchmarks

```bash
# 1. Build ncc
go build -o ncc.exe ./cmd/ncc

# 2. Shallow-clone all 4 open-source repos into tests/ (gitignored) & run cold builds
node scripts/benchmark.mjs --setup

# 3. Run zero-dependency headless Chrome CDP client-side performance suite
node scripts/perf-benchmark.mjs
```

---

## Running Tests

```bash
go test ./internal/...
```
