<p align="center">
  <img src="website/public/icon.png" alt="Native Next logo" width="76" height="76" />
</p>

<h1 align="center">Native Next (<code>nat</code>)</h1>

<p align="center">
  <strong>Ahead-of-Time Go compiler for Next.js 16 + React 19 App Router.</strong><br/>
  Compiles React &amp; Next.js into hoisted <code>&lt;template&gt;</code> elements, a Flat State Tree (<code>$T</code>), linked ESM chunks, and Vercel Build Output API v3 — with zero VDOM overhead.
</p>

<p align="center">
  <a href="https://github.com/MayukhChakrabortyDX/Native-Next/releases/latest"><img src="https://img.shields.io/github/v/release/MayukhChakrabortyDX/Native-Next?style=flat-square&label=download&color=3b62e8" alt="Latest Release" /></a>
  <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+" />
  <img src="https://img.shields.io/badge/Next.js-16_App_Router-000000?style=flat-square&logo=next.js&logoColor=white" alt="Next.js 16" />
  <img src="https://img.shields.io/badge/React-19-149ECA?style=flat-square&logo=react&logoColor=white" alt="React 19" />
  <img src="https://img.shields.io/badge/Runtimes-Node_%7C_Bun_%7C_Deno-111111?style=flat-square" alt="Node, Bun, Deno" />
</p>

---

## Why Native Next?

`nat` is a strict **Next.js 16 + React 19 App Router** compiler written in Go. Instead of shipping a Virtual DOM reconciler and per-hook closure trees to the browser, `nat`:

- **Hoists static JSX into `<template>` elements** cloned in C++ (`cloneNode(true)`) with direct DOM-walk bindings, fixed-sibling anchor elimination, and batched array updates.
- **Stores reactive state in a Flat State Tree (`$T`)** — numeric-slot state frames (`$.v[i]`) with zero-copy borrowed parent references, eliminating per-signal closures.
- **Links compilation units with whole-program LTO (`internal/link`)** — coalesces shared micro-chunks via a route-reachability cost model (zero module/singleton duplication) and emits `<link rel="modulepreload">` hints into SSR & SSG HTML.
- **Preserves full RSC & ecosystem parity** — Server Components stay in `functions/_rsc/*` (bundled with `Conditions: ["react-server"]`), named-export island stubs tree-shake unused barrel exports, and third-party React libraries (Radix UI, TanStack Table, Recharts, FullCalendar, Zustand, Clerk, next-intl) run seamlessly through `@native-next/react-compat`.
- **Supports Node.js, Bun, and Deno** — `nat start` runs a persistent cross-runtime ESM worker (`node` default, selectable via `--rt node|bun|deno`).
- **Uses official parsers only** — zero custom regex lexers: Microsoft `tsgo` (AST + strict semantic type checking), `esbuild`, `tdewolff/parse/v2/css`, `tidwall/jsonc`, and `godotenv`.

---

## Benchmarks (Real Open-Source Next.js 16 + React 19 App)

Measured on [`arhamkhnz/next-shadcn-admin-dashboard`](https://github.com/arhamkhnz/next-shadcn-admin-dashboard) (**39 App Router routes, 358 TS/TSX files, Next.js 16.5.3 / React 19.3.1, Recharts v3, Radix UI, TanStack Table, FullCalendar, Zustand, Tailwind v4**) on **AMD Ryzen 7 7700 · Windows 11 x64 · Node `v22.17.0` · Go `1.27.4`**. Zero dependency patches, **38/38 concrete routes + 5/5 interactive E2E flows passing with 0 console errors**.

| Category | Metric | Next.js 16.5.3 | Native Next (`nat`) | Delta |
|---|---|---:|---:|---|
| **Build** | Cold build | 56.52s | **3.88s** | **14.6× faster** |
| **Build** | Warm build | 12.56s | **4.18s** | **3.0× faster** |
| **Bundle** | Total JS (Gzip-9) | 1,326.1 KB | **872.4 KB** | **-34.2%** |
| **Bundle** | Total JS (Raw) | 4,260.9 KB | **3,126.9 KB** | **-26.6%** |
| **Server** | `/dashboard/default` HTTP | 93 req/s (14.4 ms p50) | **1,364 req/s** (1.2 ms p50) | **14.7× faster** |
| **Server** | `/dashboard/users` HTTP | 66 req/s (19.0 ms p50) | **1,913 req/s** (0.8 ms p50) | **29.0× faster** |
| **Client** | Avg FCP (10 routes, 3-run median) | 125.6 ms | **83.2 ms** | **1.51× faster** |
| **Client** | Total V8 ScriptDuration (10 routes) | 1,446.0 ms | **597.7 ms** | **2.42× faster** |
| **Client** | Avg JS Heap (10 routes) | 13.46 MB | **8.65 MB** | **-35.7% less RAM** |

> Full per-route tables, 5 interactive flow timings, and raw JSON outputs live in [ARHAMKHNZ_BENCHMARK.md](ARHAMKHNZ_BENCHMARK.md), [BENCHMARKS.md](BENCHMARKS.md), and [PERF_BENCHMARKS.md](PERF_BENCHMARKS.md).

---

## Quick Start

### Option A: Install via npm (Recommended)
```bash
npm i -g @blissorg/native-next
```
This installs the `nat` binary for your OS/CPU (Linux, macOS, Windows — `x64` & `arm64`) with zero `postinstall` scripts.

### Option B: Download a Prebuilt Binary
Grab the latest binary for Linux, macOS, or Windows from [GitHub Releases](https://github.com/MayukhChakrabortyDX/Native-Next/releases/latest).

### Option C: Build from Source
Prerequisites: **Go 1.27+**, **Node.js 22+** (or **Bun** / **Deno**), and **Git**.

```bash
# macOS / Linux
bash scripts/setup_tsgo.sh
go build -o nat ./cmd/nat
```

```powershell
# Windows (PowerShell)
./scripts/setup_tsgo.ps1
go build -o nat.exe ./cmd/nat
```

---

## CLI Reference

```text
Usage:
  nat compile [dir] [flags]   Compile project to Vercel Build Output API v3
  nat start   [dir] [flags]   Serve compiled output with persistent server runtime
  nat dev     [dir] [flags]   Start local dev server with auto-rebuild + live reload
  nat version                 Print compiler version and commit

Compile Flags:
  -o, --out <dir>             Output directory (default: <dir>/.vercel/output)
      --no-link               Disable whole-program compilation-unit chunk linker
  -v, --verbose               Print chunk linker and stage diagnostics

Start Flags:
  -p, --port <port>           HTTP port to bind (default: 3000)
      --rt <node|bun|deno>    Server function runtime (default: node)
```

Examples:

```bash
# Compile a Next.js 16 App Router project
nat compile ./my-app

# Serve locally with Node.js (default), Bun, or Deno
nat start ./my-app --port 3000
nat start ./my-app --port 3000 --rt bun
nat start ./my-app --port 3000 --rt deno

# Deploy prebuilt output directly to Vercel
cd my-app && vercel deploy --prebuilt --prod
```

---

## Compiler Pipeline

| Stage | Package | Responsibility |
|---|---|---|
| **01 · Understand** | `internal/understand` | `tsgo` AST parse, App Router scan, layout CSS discovery, RSC Server→Client boundary & named-export graph |
| **02 · Transform** | `internal/transform` | Hoisted `<template>`, fixed-sibling anchor elimination, static loop unrolling, `$T` state-tree lowering, `'use server'` RPC extraction |
| **03 · Construct** | `internal/construct` | Strict `tsgo` semantic type checking, named-export `_isl_*.js` stubs, `@native-next/runtime` & `@native-next/react-compat` staging |
| **04 · Bundle** | `internal/bundle` | `esbuild` client chunks, `react-server` RSC functions, API & middleware bundles, compile-time raw HTML SSG, Vercel `config.json` |
| **05 · Link** | `internal/link` | Whole-program compilation-unit LTO chunk coalescing (zero singleton duplication) + `<link rel="modulepreload">` extraction |

For the full design deep-dive, see [ARCHITECTURE_WHITEPAPER.md](ARCHITECTURE_WHITEPAPER.md).

---

## Repository Structure

```text
.
├── cmd/nat/                    # CLI entrypoint (`compile`, `start`, `dev`, `version`)
├── internal/
│   ├── understand/             # Stage 1: tsgo AST, App Router scanner, RSC boundary graph
│   ├── transform/              # Stage 2: AOT JSX-to-template compiler, $T lowering, CSS modules
│   ├── construct/              # Stage 3: Strict tsgo checker, runtime/compat/shims staging
│   ├── bundle/                 # Stage 4: esbuild bundling, SSG, Vercel Build Output API v3
│   ├── link/                   # Stage 5: Whole-program compilation-unit chunk linker (LTO)
│   ├── build/                  # End-to-end pipeline orchestration & adapter wiring
│   └── dev/                    # Local server (`nat start` / `nat dev`) with Node/Bun/Deno worker
├── modules/                    # Standalone stage binaries (understand, transform, construct, bundle)
├── pkg/adapter/                # Typed stage boundary interfaces
├── scripts/                    # setup_tsgo.{sh,ps1}, tsshim.go.tmpl, comprehensive-benchmark.mjs
├── website/                    # Marketing, docs, support matrix & benchmarks site (Next.js 16)
├── examples/                   # Small test apps (basic-app, real-app, stress-app)
├── .github/workflows/          # Manual-approval release workflow with automatic semver
└── ARHAMKHNZ_BENCHMARK.md      # Comprehensive 10-route + 5-flow benchmark report
```

---

## Releases & Automatic Versioning

Releases are automated via [.github/workflows/release.yml](.github/workflows/release.yml):
- Every push to `main` automatically computes the next semantic version from Conventional Commits since the last `v*` tag (`BREAKING CHANGE` / `!:` → major, `feat:` → minor, otherwise → patch) and queues the `release` job.
- To require a manual button click (**Approve and deploy**) before publishing, configure a `release` environment in **GitHub Settings → Environments** with **Required reviewers** enabled.
- You can also trigger a release anytime from **Actions → Release → Run workflow** with `auto`, `patch`, `minor`, `major`, or a custom version.

---

## Running Tests & Benchmarks

```bash
# Run all Go unit & integration tests
go test ./cmd/... ./internal/...

# Run the comprehensive Next.js 16 vs nat benchmark suite
node scripts/comprehensive-benchmark.mjs
```
