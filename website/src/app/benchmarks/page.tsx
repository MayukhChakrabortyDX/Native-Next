import type { Metadata } from "next";
import { CopyCommand } from "@/components/geist/CopyCommand";

export const metadata: Metadata = {
  title: "Benchmarks — Native Next",
  description:
    "Reproducible 3-way React 19 All-20-Primitives Gauntlet (Classic React 19 vs. React Compiler vs. Native Next) plus Chrome CDP build & runtime benchmarks across 4 open-source Next.js 16 apps.",
};

interface GauntletPhase {
  phase: string;
  classic: string;
  compiler: string;
  ncc: string;
  vsClassic: string;
  vsCompiler: string;
  worse?: boolean;
}

const GAUNTLET_PHASES: GauntletPhase[] = [
  {
    phase: "0. Initial Mount (~420 components)",
    classic: "8.16 ms",
    compiler: "8.50 ms",
    ncc: "6.82 ms",
    vsClassic: "1.20×",
    vsCompiler: "1.25×",
  },
  {
    phase: "1. Store + Telemetry Storm (500×)",
    classic: "193.54 ms",
    compiler: "82.21 ms",
    ncc: "22.10 ms",
    vsClassic: "8.76×",
    vsCompiler: "3.72×",
  },
  {
    phase: "2. Grid / Reducer / Imperative (150×)",
    classic: "67.62 ms",
    compiler: "54.10 ms",
    ncc: "33.56 ms",
    vsClassic: "2.01×",
    vsCompiler: "1.61×",
  },
  {
    phase: "3. Context + Insertion Cascade (150×)",
    classic: "43.36 ms",
    compiler: "17.51 ms",
    ncc: "6.04 ms",
    vsClassic: "7.18×",
    vsCompiler: "2.90×",
  },
  {
    phase: "4. Deferred + Transition + Optimistic (60×)",
    classic: "18.37 ms",
    compiler: "3.63 ms",
    ncc: "1.17 ms",
    vsClassic: "15.70×",
    vsCompiler: "3.10×",
  },
  {
    phase: "5. Form Actions + use(Ctx | Promise)",
    classic: "8.08 ms",
    compiler: "6.76 ms",
    ncc: "2.37 ms",
    vsClassic: "3.41×",
    vsCompiler: "2.85×",
  },
  {
    phase: "5B. R19.2 Activity / Hooks / EarlyRet / DOM",
    classic: "4.41 ms",
    compiler: "4.15 ms",
    ncc: "1.78 ms",
    vsClassic: "2.48×",
    vsCompiler: "2.33×",
  },
  {
    phase: "6. Full Unmount & Cleanup Audit",
    classic: "1.08 ms",
    compiler: "0.92 ms",
    ncc: "0.99 ms",
    vsClassic: "1.09×",
    vsCompiler: "0.93×",
    worse: true,
  },
];

interface GauntletMemRow {
  metric: string;
  classic: string;
  compiler: string;
  ncc: string;
  vsCompiler: string;
}

const GAUNTLET_MEMORY: GauntletMemRow[] = [
  { metric: "Baseline Heap (pre-mount, forced GC)", classic: "0.95 MB", compiler: "0.96 MB", ncc: "0.59 MB", vsCompiler: "1.63× lower" },
  { metric: "Mounted Retained Heap (forced GC)", classic: "1.77 MB", compiler: "1.83 MB", ncc: "1.30 MB", vsCompiler: "1.41× lower" },
  { metric: "Peak Working Heap (under stress)", classic: "8.65 MB", compiler: "7.31 MB", ncc: "2.60 MB", vsCompiler: "2.81× lower" },
  { metric: "Post-Unmount Retained Heap (forced GC)", classic: "2.26 MB", compiler: "2.09 MB", ncc: "1.16 MB", vsCompiler: "1.80× lower" },
  { metric: "Post-Unmount Leak Delta (vs baseline)", classic: "+1.31 MB", compiler: "+1.13 MB", ncc: "+0.57 MB", vsCompiler: "1.98× lower" },
  { metric: "Client JS Bundle (raw / gzip)", classic: "230.70 / 71.86 KB", compiler: "238.83 / 74.88 KB", ncc: "110.90 / 32.87 KB", vsCompiler: "-56.1% gz" },
];

interface BuildRow {
  repo: string;
  url: string;
  sha: string;
  stack: string;
  files: number;
  nextBuild: string;
  nccBuild: string;
  speedup: string;
  nextJS: string;
  nccJS: string;
  jsDelta: string;
  jsWorse?: boolean;
  note?: string;
}

const BUILD_ROWS: BuildRow[] = [
  {
    repo: "arhamkhnz/next-shadcn-admin-dashboard",
    url: "https://github.com/arhamkhnz/next-shadcn-admin-dashboard",
    sha: "fe2ab2e",
    stack: "Next 16.5.3 · React 19.3.1",
    files: 358,
    nextBuild: "56.52s",
    nccBuild: "3.88s",
    speedup: "14.6×",
    nextJS: "4,260.9 / 1,326.1 KB",
    nccJS: "3,126.9 / 872.4 KB",
    jsDelta: "-26.6% (-34.2% gz)",
    note: "Warm build: 4.18s vs 12.56s (3.0×). 38/38 concrete routes + 5/5 interactive E2E flows pass.",
  },
  {
    repo: "TailAdmin/free-nextjs-admin-dashboard",
    url: "https://github.com/TailAdmin/free-nextjs-admin-dashboard",
    sha: "8075866",
    stack: "Next 16.4.6 · React 19.3.1",
    files: 430,
    nextBuild: "28.72s",
    nccBuild: "1.92s",
    speedup: "15.0×",
    nextJS: "2,934.0 / 888.3 KB",
    nccJS: "2,948.0 / 890 KB*",
    jsDelta: "+0.5%",
    jsWorse: true,
    note: "Latest recompile with react-server condition; prior batch run was 2.98s / 3,444.3 KB.",
  },
  {
    repo: "Kiranism/next-shadcn-dashboard-starter",
    url: "https://github.com/Kiranism/next-shadcn-dashboard-starter",
    sha: "52ff8c1",
    stack: "Next 16.4.6 · React 19.3.0",
    files: 328,
    nextBuild: "37.72s",
    nccBuild: "17.73s",
    speedup: "2.1×",
    nextJS: "3,742.7 / 1,142.0 KB",
    nccJS: "2,598.2 / 777.8 KB",
    jsDelta: "-30.6% (-31.9% gz)",
  },
  {
    repo: "aurorascharff/next16-commerce",
    url: "https://github.com/aurorascharff/next16-commerce",
    sha: "cb8a061",
    stack: "Next 16.5.0-canary.3 · React 19.2.6",
    files: 89,
    nextBuild: "FAIL (20.67s)",
    nccBuild: "2.60s",
    speedup: "—",
    nextJS: "—",
    nccJS: "335.8 / 120.6 KB",
    jsDelta: "—",
    note: "next build fails prerendering /cart without a live PostgreSQL database.",
  },
];

interface PerfMetric {
  metric: string;
  next: string;
  ncc: string;
  delta: string;
  worse?: boolean;
}

const ARHAMKHNZ_PERF: PerfMetric[] = [
  { metric: "Route JS Decoded", next: "1,927.9 KB (27 reqs)", ncc: "1,099.3 KB (32 reqs)", delta: "-43.0%" },
  { metric: "V8 Script Exec Time (/default)", next: "263.7 ms", ncc: "161.1 ms", delta: "-38.9% (1.64× faster)" },
  { metric: "V8 Script Total (10 routes)", next: "1,446.0 ms", ncc: "597.7 ms", delta: "-58.7% (2.42× faster)" },
  { metric: "JS Heap Used (/default)", next: "21.80 MB", ncc: "17.01 MB", delta: "-22.0%" },
  { metric: "JS Heap Avg (10 routes)", next: "13.46 MB", ncc: "8.65 MB", delta: "-35.7% (10/10 wins)" },
  { metric: "FCP (/default)", next: "120.0 ms", ncc: "76.0 ms", delta: "-36.7%" },
  { metric: "FCP Avg (10 routes)", next: "125.6 ms", ncc: "83.2 ms", delta: "-33.8% (1.51× faster)" },
  { metric: "HTTP Server Throughput (/default)", next: "93 req/s (14.4 ms p50)", ncc: "1,364 req/s (1.2 ms p50)", delta: "14.7× faster" },
  { metric: "Live DOM Nodes (elements / comments)", next: "1,188 (942 / 31)", ncc: "1,282 (948 / 116)", delta: "+7.9% (0 comments on /)" },
  { metric: "Soft Navigation (/default → /crm)", next: "92.9 ms", ncc: "1.2 ms", delta: "77× faster" },
  { metric: "Layout + Style Time (/default)", next: "102.4 ms", ncc: "238.9 ms", delta: "+133%", worse: true },
  { metric: "Sidebar Toggle Latency", next: "54.3 ms", ncc: "166.6 ms", delta: "+207%", worse: true },
  { metric: "Console / Network Errors (10 routes)", next: "0", ncc: "0", delta: "Exact 1:1 parity" },
];

const RUNTIME_STATUS = [
  {
    repo: "arhamkhnz/next-shadcn-admin-dashboard",
    route: "All 38 concrete routes + 5 interactive flows",
    status: "100% E2E parity",
    detail:
      "38/38 routes pass with 0 console errors (including Recharts v3, TanStack Table, FullCalendar, Radix UI, Zustand). 5/5 interactive flows pass (theme cycle, sidebar toggle, search dialog, table filter, soft nav).",
  },
  {
    repo: "TailAdmin/free-nextjs-admin-dashboard",
    route: "/en",
    status: "Partial hydration",
    detail:
      "next start renders full dashboard (84.5 ms script, 10.79 MB heap, 1,636 DOM). ncc start returns HTTP 200 RSC SSR HTML (2.3 ms TTFB, 36 ms FCP, 0 errors) but client hydration stops at DOM=53 inside ThemeProvider/TooltipProvider.",
  },
  {
    repo: "Kiranism/next-shadcn-dashboard-starter",
    route: "/dashboard/overview",
    status: "Env-gated (both)",
    detail: "Both next start and ncc start return an error page (DOM=19) without Clerk API keys in .env.",
  },
  {
    repo: "aurorascharff/next16-commerce",
    route: "/",
    status: "DB-gated (both)",
    detail: "Both next build/start and ncc start require a live PostgreSQL DATABASE_URL in .env.",
  },
];

const BEHIND_BASELINE = [
  [
    "Layout + Style recalc time",
    "238.9 ms vs Next.js's 102.4 ms on /dashboard/default, driven by Recharts v3 getBoundingClientRect/getTotalLength measurements during compat hydration.",
  ],
  [
    "Sidebar toggle re-morph latency",
    "166.6 ms vs Next.js's 54.3 ms when toggling SidebarProvider, which re-morphs the outer <nn-slot> wrapper subtree.",
  ],
  [
    "Null-component compat comment anchors",
    "116 comment nodes on /dashboard/default vs Next.js's 31 (down -87% from 856; 0 on / and /auth/v1/login). ~80 of the 116 are closed Radix Presence/Portal components returning null.",
  ],
  [
    "TailAdmin client hydration",
    "SSR HTML succeeds (HTTP 200 via react-server + turbopack.resolveAlias), but client hydration inside ThemeProvider/TooltipProvider is incomplete (DOM=53 vs 1,636).",
  ],
  [
    "Google Fonts self-hosting",
    "next/font/google currently links external fonts.googleapis.com CSS instead of self-hosting .woff2 files at compile time.",
  ],
];

export default function BenchmarksPage() {
  return (
    <div className="mx-auto max-w-4xl px-6 py-16">
      <h1 className="text-2xl font-semibold tracking-tight text-white">Benchmarks</h1>
      <p className="mt-2 max-w-2xl text-sm text-[#888]">
        Standardised, reproducible benchmarks comparing{" "}
        <code className="font-mono text-[#ededed]">Classic React 19</code>,{" "}
        <code className="font-mono text-[#ededed]">React 19 + React Compiler</code>,{" "}
        <code className="font-mono text-[#ededed]">Next.js 16</code>, and{" "}
        <code className="font-mono text-[#ededed]">Native Next (ncc)</code> — including areas where{" "}
        <code className="font-mono text-[#ededed]">ncc</code> is currently behind baseline.
      </p>

      {/* 1. React 19 All-20-Primitives Adversarial Gauntlet */}
      <section id="react19-gauntlet" className="mt-12 border-t border-[#1c1c1c] pt-10">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <h2 className="text-sm font-medium text-white">
              1. React 19 All-20-Primitives Adversarial Gauntlet (3-Way)
            </h2>
            <p className="mt-1 text-xs text-[#666]">
              Identical un-memoized React 19 source (<code className="font-mono text-[#aaa]">benchmarks/react19-gauntlet/src/GauntletApp.tsx</code>, zero{" "}
              <code className="font-mono">React.memo</code>) exercising all 19 React 19 hooks +{" "}
              <code className="font-mono">use(Context | Promise)</code> + React 19.2{" "}
              <code className="font-mono">&lt;Activity&gt;</code>, custom hooks, early returns, form actions &amp; DOM hoisting across ~420 live components. Headless Chrome CDP, 1 warmup + median of 3 runs, <span className="text-emerald-400">8/8 exact 3-way parity</span>.
            </p>
          </div>
          <a
            href="https://github.com/MayukhChakrabortyDX/Native-Next/tree/main/benchmarks/react19-gauntlet"
            target="_blank"
            rel="noreferrer"
            className="text-xs text-[#6b8eff] hover:text-white"
          >
            View source &amp; runner →
          </a>
        </div>

        <div className="mt-5 grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-[#1c1c1c] bg-[#1c1c1c] sm:grid-cols-4">
          {[
            ["4.60×", "vs Classic React 19", "74.92 ms vs 344.82 ms"],
            ["2.38×", "vs React Compiler", "74.92 ms vs 178.47 ms"],
            ["2.81×", "Lower peak heap", "2.60 MB vs 7.31 MB RC"],
            ["-56.1%", "Smaller gzip JS", "32.87 KB vs 74.88 KB RC"],
          ].map(([stat, label, detail]) => (
            <div key={label} className="bg-black p-4">
              <div className="font-mono text-xl font-semibold tracking-tight text-white">{stat}</div>
              <div className="mt-1 text-xs text-[#aaa]">{label}</div>
              <div className="mt-0.5 font-mono text-[11px] text-[#666]">{detail}</div>
            </div>
          ))}
        </div>

        <div className="mt-5 overflow-x-auto rounded-lg border border-[#1c1c1c]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#1c1c1c] bg-[#0a0a0a] text-[#666]">
                <th className="px-3.5 py-2.5 font-medium">Stress Phase (V8 ScriptDuration)</th>
                <th className="px-3 py-2.5 text-right font-medium">Classic React 19</th>
                <th className="px-3 py-2.5 text-right font-medium">React Compiler</th>
                <th className="px-3 py-2.5 text-right font-medium">Native Next (ncc)</th>
                <th className="px-3 py-2.5 text-right font-medium">vs Classic</th>
                <th className="px-3 py-2.5 text-right font-medium">vs R-Comp</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#1c1c1c]">
              {GAUNTLET_PHASES.map((p) => (
                <tr key={p.phase}>
                  <td className="px-3.5 py-2.5 text-[#ededed]">{p.phase}</td>
                  <td className="px-3 py-2.5 text-right font-mono text-[#888]">{p.classic}</td>
                  <td className="px-3 py-2.5 text-right font-mono text-[#aaa]">{p.compiler}</td>
                  <td className="px-3 py-2.5 text-right font-mono text-white">{p.ncc}</td>
                  <td className={`px-3 py-2.5 text-right font-mono ${p.worse ? "text-amber-400" : "text-emerald-400"}`}>
                    {p.vsClassic}
                  </td>
                  <td className={`px-3 py-2.5 text-right font-mono ${p.worse ? "text-amber-400" : "text-[#6b8eff]"}`}>
                    {p.vsCompiler}
                  </td>
                </tr>
              ))}
              <tr className="bg-[#0a0a0a] font-medium">
                <td className="px-3.5 py-2.5 text-white">TOTAL V8 SCRIPT DURATION (8/8 Parity)</td>
                <td className="px-3 py-2.5 text-right font-mono text-[#888]">344.82 ms</td>
                <td className="px-3 py-2.5 text-right font-mono text-[#aaa]">178.47 ms</td>
                <td className="px-3 py-2.5 text-right font-mono text-white">74.92 ms</td>
                <td className="px-3 py-2.5 text-right font-mono text-emerald-400">4.60×</td>
                <td className="px-3 py-2.5 text-right font-mono text-[#6b8eff]">2.38×</td>
              </tr>
            </tbody>
          </table>
        </div>

        <h3 className="mb-3 mt-6 text-xs font-medium text-[#aaa]">
          Forced-GC Memory Profile &amp; Client Bundle (CDP <code className="font-mono">HeapProfiler.collectGarbage</code>)
        </h3>
        <div className="overflow-x-auto rounded-lg border border-[#1c1c1c]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#1c1c1c] bg-[#0a0a0a] text-[#666]">
                <th className="px-3.5 py-2.5 font-medium">Metric</th>
                <th className="px-3 py-2.5 text-right font-medium">Classic React 19</th>
                <th className="px-3 py-2.5 text-right font-medium">React Compiler</th>
                <th className="px-3 py-2.5 text-right font-medium">Native Next (ncc)</th>
                <th className="px-3 py-2.5 text-right font-medium">vs R-Comp</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#1c1c1c]">
              {GAUNTLET_MEMORY.map((m) => (
                <tr key={m.metric}>
                  <td className="px-3.5 py-2.5 text-[#ededed]">{m.metric}</td>
                  <td className="px-3 py-2.5 text-right font-mono text-[#888]">{m.classic}</td>
                  <td className="px-3 py-2.5 text-right font-mono text-[#aaa]">{m.compiler}</td>
                  <td className="px-3 py-2.5 text-right font-mono text-white">{m.ncc}</td>
                  <td className="px-3 py-2.5 text-right font-mono text-emerald-400">{m.vsCompiler}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* 2. Build & Static Bundle */}
      <section className="mt-12 border-t border-[#1c1c1c] pt-10">
        <h2 className="mb-1 text-sm font-medium text-white">2. Cold compilation &amp; static JS output (4 OSS Next.js 16 repos)</h2>
        <p className="mb-5 text-xs text-[#666]">
          Cold output dirs (<code className="font-mono">.next/</code> and <code className="font-mono">fast_build/</code>{" "}
          deleted before each run). JS measured recursively on static chunks (raw / gzip).
        </p>

        <div className="overflow-x-auto rounded-lg border border-[#1c1c1c]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#1c1c1c] bg-[#0a0a0a] text-[#666]">
                <th className="px-3.5 py-2.5 font-medium">Repository</th>
                <th className="px-3 py-2.5 text-right font-medium">Files</th>
                <th className="px-3 py-2.5 text-right font-medium">next build</th>
                <th className="px-3 py-2.5 text-right font-medium">ncc compile</th>
                <th className="px-3 py-2.5 text-right font-medium">Speedup</th>
                <th className="px-3 py-2.5 text-right font-medium">JS Delta</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#1c1c1c]">
              {BUILD_ROWS.map((r) => (
                <tr key={r.repo} className="align-top">
                  <td className="px-3.5 py-3">
                    <a
                      href={r.url}
                      target="_blank"
                      rel="noreferrer"
                      className="font-mono text-[#ededed] hover:text-[#6b8eff]"
                    >
                      {r.repo}
                    </a>
                    <div className="mt-0.5 text-[11px] text-[#666]">
                      {r.stack} · <code className="font-mono">{r.sha}</code>
                    </div>
                    <div className="mt-1 font-mono text-[11px] text-[#555]">
                      Next: {r.nextJS} · ncc: {r.nccJS}
                    </div>
                    {r.note && <div className="mt-1 text-[11px] text-[#777]">{r.note}</div>}
                  </td>
                  <td className="px-3 py-3 text-right font-mono text-[#888]">{r.files}</td>
                  <td className="px-3 py-3 text-right font-mono text-[#888]">{r.nextBuild}</td>
                  <td className="px-3 py-3 text-right font-mono text-white">{r.nccBuild}</td>
                  <td className="px-3 py-3 text-right font-mono text-[#6b8eff]">{r.speedup}</td>
                  <td
                    className={`px-3 py-3 text-right font-mono ${
                      r.jsWorse ? "text-amber-400" : r.jsDelta === "—" ? "text-[#666]" : "text-emerald-400"
                    }`}
                  >
                    {r.jsDelta}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* 3. Client-side Chrome CDP runtime */}
      <section className="mt-12 border-t border-[#1c1c1c] pt-10">
        <h2 className="mb-1 text-sm font-medium text-white">
          3. Client-side runtime — arhamkhnz/next-shadcn-admin-dashboard (<code className="font-mono text-[#aaa]">/dashboard/default</code>)
        </h2>
        <p className="mb-5 text-xs text-[#666]">
          Headless Chrome CDP, median of 3 cold-cache navigations (+ 1 discarded warmup), viewport{" "}
          <code className="font-mono">1280×800</code>.
        </p>

        <div className="overflow-x-auto rounded-lg border border-[#1c1c1c]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#1c1c1c] bg-[#0a0a0a] text-[#666]">
                <th className="px-3.5 py-2.5 font-medium">Metric</th>
                <th className="px-3.5 py-2.5 text-right font-medium">Next.js (next start)</th>
                <th className="px-3.5 py-2.5 text-right font-medium">Native Next (ncc start)</th>
                <th className="px-3.5 py-2.5 text-right font-medium">Delta</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#1c1c1c]">
              {ARHAMKHNZ_PERF.map((m) => (
                <tr key={m.metric}>
                  <td className="px-3.5 py-2.5 text-[#ededed]">{m.metric}</td>
                  <td className="px-3.5 py-2.5 text-right font-mono text-[#888]">{m.next}</td>
                  <td className="px-3.5 py-2.5 text-right font-mono text-white">{m.ncc}</td>
                  <td
                    className={`px-3.5 py-2.5 text-right font-mono ${
                      m.worse ? "text-amber-400" : m.delta === "0" ? "text-[#888]" : "text-emerald-400"
                    }`}
                  >
                    {m.delta}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        {/* Runtime status across all 4 repos */}
        <h3 className="mb-3 mt-8 text-xs font-medium text-[#aaa]">Runtime status across all 4 repos</h3>
        <div className="divide-y divide-[#1c1c1c] border-y border-[#1c1c1c]">
          {RUNTIME_STATUS.map((s) => (
            <div key={s.repo} className="grid grid-cols-1 gap-1 py-3 text-xs sm:grid-cols-[240px_120px_1fr] sm:gap-4">
              <div>
                <div className="font-mono text-[#ededed]">{s.repo.split("/")[1]}</div>
                <div className="font-mono text-[11px] text-[#666]">{s.route}</div>
              </div>
              <div className="font-mono text-[11px] text-[#6b8eff]">{s.status}</div>
              <div className="text-[#888]">{s.detail}</div>
            </div>
          ))}
        </div>
      </section>

      {/* 4. Where we are currently behind baseline */}
      <section className="mt-12 border-t border-[#1c1c1c] pt-10">
        <h2 className="mb-4 text-sm font-medium text-white">4. Where we are currently behind baseline</h2>
        <div className="divide-y divide-[#1c1c1c] border-y border-[#1c1c1c]">
          {BEHIND_BASELINE.map(([title, desc]) => (
            <div key={title} className="grid grid-cols-1 gap-1 py-3 text-xs sm:grid-cols-[210px_1fr] sm:gap-4">
              <span className="font-medium text-amber-400">{title}</span>
              <span className="text-[#888]">{desc}</span>
            </div>
          ))}
        </div>
      </section>

      {/* 4. Methodology & Replication */}
      <section className="mt-12 border-t border-[#1c1c1c] pt-10">
        <div className="grid grid-cols-1 gap-10 sm:grid-cols-2">
          <div>
            <h2 className="mb-3 text-sm font-medium text-white">Methodology</h2>
            <ul className="space-y-2 text-xs leading-relaxed text-[#888]">
              <li>
                <span className="text-[#ededed]">Hardware:</span> AMD Ryzen 7 7700 (16 cores), Windows 11 x64, Node{" "}
                <code className="font-mono text-[#ccc]">v22.17.0</code>, Go{" "}
                <code className="font-mono text-[#ccc]">1.27.4</code>.
              </li>
              <li>
                <span className="text-[#ededed]">Clean installs:</span> Repos with a tracked{" "}
                <code className="font-mono text-[#ccc]">package-lock.json</code> install via{" "}
                <code className="font-mono text-[#ccc]">npm ci --ignore-scripts</code> (zero dependency patches).
              </li>
              <li>
                <span className="text-[#ededed]">Cold builds:</span> <code className="font-mono text-[#ccc]">.next/</code>{" "}
                and <code className="font-mono text-[#ccc]">fast_build/</code> are deleted before every timed run with{" "}
                <code className="font-mono text-[#ccc]">NEXT_TELEMETRY_DISABLED=1</code>.
              </li>
              <li>
                <span className="text-[#ededed]">Client profiling:</span> Zero-dependency Chrome DevTools Protocol
                harness (<code className="font-mono text-[#ccc]">--headless=new</code>,{" "}
                <code className="font-mono text-[#ccc]">Network.setCacheDisabled(true)</code>, fresh tab per run, 1
                discarded warmup + median of N runs).
              </li>
            </ul>
          </div>

          <div>
            <h2 className="mb-3 text-sm font-medium text-white">How to replicate</h2>
            <div className="space-y-2.5">
              <CopyCommand command="go build -o ncc ./cmd/ncc" />
              <CopyCommand command="cd benchmarks/react19-gauntlet && npm install && npm run bench" />
              <CopyCommand command="node scripts/benchmark.mjs --setup && node scripts/perf-benchmark.mjs" />
            </div>
            <p className="mt-3 text-[11px] leading-relaxed text-[#666]">
              The React 19 All-20-Primitives Gauntlet lives directly in{" "}
              <code className="font-mono">benchmarks/react19-gauntlet/</code> and writes{" "}
              <code className="font-mono">results.json</code>. The 4 open-source Next.js repos clone into gitignored{" "}
              <code className="font-mono">tests/</code> and output <code className="font-mono">BENCHMARKS.md</code> &amp;{" "}
              <code className="font-mono">PERF_BENCHMARKS.md</code>.
            </p>
          </div>
        </div>
      </section>
    </div>
  );
}
