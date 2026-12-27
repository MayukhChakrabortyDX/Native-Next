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
  nat: string;
  vsClassic: string;
  vsCompiler: string;
  worse?: boolean;
}

const GAUNTLET_PHASES: GauntletPhase[] = [
  {
    phase: "0. Initial Mount (~420 components)",
    classic: "6.13 ms",
    compiler: "6.51 ms",
    nat: "5.63 ms",
    vsClassic: "1.09×",
    vsCompiler: "1.16×",
  },
  {
    phase: "1. Store + Telemetry Storm (500×)",
    classic: "153.10 ms",
    compiler: "58.91 ms",
    nat: "18.77 ms",
    vsClassic: "8.16×",
    vsCompiler: "3.14×",
  },
  {
    phase: "2. Grid / Reducer / Imperative (150×)",
    classic: "49.27 ms",
    compiler: "38.84 ms",
    nat: "25.90 ms",
    vsClassic: "1.90×",
    vsCompiler: "1.50×",
  },
  {
    phase: "3. Context + Insertion Cascade (150×)",
    classic: "37.87 ms",
    compiler: "12.38 ms",
    nat: "4.89 ms",
    vsClassic: "7.74×",
    vsCompiler: "2.53×",
  },
  {
    phase: "4. Deferred + Transition + Optimistic (60×)",
    classic: "14.82 ms",
    compiler: "2.80 ms",
    nat: "0.87 ms",
    vsClassic: "17.03×",
    vsCompiler: "3.22×",
  },
  {
    phase: "5. Form Actions + use(Ctx | Promise)",
    classic: "5.95 ms",
    compiler: "4.71 ms",
    nat: "1.84 ms",
    vsClassic: "3.23×",
    vsCompiler: "2.56×",
  },
  {
    phase: "5B. R19.2 Activity / Hooks / EarlyRet / DOM",
    classic: "3.12 ms",
    compiler: "2.61 ms",
    nat: "1.22 ms",
    vsClassic: "2.56×",
    vsCompiler: "2.14×",
  },
  {
    phase: "6. Full Unmount & Cleanup Audit",
    classic: "0.58 ms",
    compiler: "0.60 ms",
    nat: "0.71 ms",
    vsClassic: "0.82×",
    vsCompiler: "0.85×",
    worse: true,
  },
];

interface GauntletMemRow {
  metric: string;
  classic: string;
  compiler: string;
  nat: string;
  vsCompiler: string;
}

const GAUNTLET_MEMORY: GauntletMemRow[] = [
  { metric: "Baseline Heap (pre-mount, forced GC)", classic: "0.95 MB", compiler: "0.96 MB", nat: "0.60 MB", vsCompiler: "1.60× lower" },
  { metric: "Mounted Retained Heap (forced GC)", classic: "1.78 MB", compiler: "1.83 MB", nat: "1.30 MB", vsCompiler: "1.41× lower" },
  { metric: "Peak Working Heap (under stress)", classic: "8.66 MB", compiler: "10.79 MB", nat: "2.64 MB", vsCompiler: "4.09× lower" },
  { metric: "Post-Unmount Retained Heap (forced GC)", classic: "2.26 MB", compiler: "2.09 MB", nat: "1.18 MB", vsCompiler: "1.77× lower" },
  { metric: "Post-Unmount Leak Delta (vs baseline)", classic: "+1.31 MB", compiler: "+1.13 MB", nat: "+0.58 MB", vsCompiler: "1.95× lower" },
  { metric: "Client JS Bundle (raw / gzip)", classic: "230.70 / 71.86 KB", compiler: "238.83 / 74.88 KB", nat: "120.18 / 35.76 KB", vsCompiler: "-52.2% gz" },
];

interface RealWorldPhase {
  phase: string;
  classic: string;
  compiler: string;
  oldNat: string;
  newNat: string;
  vsClassic: string;
  vsOld: string;
}

const REALWORLD_PHASES: RealWorldPhase[] = [
  { phase: "0. Cold Mount (Mixed App)", classic: "10.30 ms", compiler: "10.98 ms", oldNat: "9.34 ms", newNat: "9.03 ms", vsClassic: "1.14×", vsOld: "1.03×" },
  { phase: "1. Table (Edit / Swap / Rotate / Sort)", classic: "51.94 ms", compiler: "51.00 ms", oldNat: "331.83 ms", newNat: "11.98 ms", vsClassic: "4.34×", vsOld: "27.70×" },
  { phase: "2. Form + Early Returns (220×)", classic: "5.05 ms", compiler: "5.04 ms", oldNat: "8.06 ms", newNat: "3.77 ms", vsClassic: "1.34×", vsOld: "2.14×" },
  { phase: "3. Mixed Cards + Stateful Holes", classic: "40.06 ms", compiler: "23.50 ms", oldNat: "3.05 ms", newNat: "3.32 ms", vsClassic: "12.07×", vsOld: "0.92×" },
  { phase: "4. Deferred Search + Pings (70×)", classic: "4.74 ms", compiler: "2.79 ms", oldNat: "0.46 ms", newNat: "0.63 ms", vsClassic: "7.52×", vsOld: "0.73×" },
  { phase: "5. Full Unmount & Cleanup", classic: "2.40 ms", compiler: "2.60 ms", oldNat: "0.74 ms", newNat: "0.85 ms", vsClassic: "2.82×", vsOld: "0.87×" },
];

const REALWORLD_MEMORY = [
  { metric: "TOTAL Layout + RecalcStyle", classic: "32.70 ms", compiler: "32.54 ms", oldNat: "32.29 ms", newNat: "20.36 ms", note: "1.61× faster" },
  { metric: "Peak Working Heap", classic: "4.62 MB", compiler: "4.94 MB", oldNat: "5.42 MB", newNat: "2.11 MB", note: "2.34× lower vs RC" },
  { metric: "Blink DOM Leak (Post − Base)", classic: "0", compiler: "0", oldNat: "+61", newNat: "0", note: "Zero leaks" },
  { metric: "Client JS (raw / gzip)", classic: "226.1 / 70.3 KB", compiler: "233.0 / 72.8 KB", oldNat: "68.3 / 22.1 KB", newNat: "77.8 / 25.9 KB", note: "-64.4% gz vs RC" },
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
    nccBuild: "3.83s",
    speedup: "14.8×",
    nextJS: "4,260.9 / 1,326.1 KB",
    nccJS: "3,126.9 / 872.4 KB",
    jsDelta: "-26.6% (-34.2% gz)",
    note: "614 AOT templates/blocks + 663 stateless wrappers inlined. 38/38 concrete routes + 5/5 interactive E2E flows pass.",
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
  nat: string;
  delta: string;
  worse?: boolean;
}

const ARHAMKHNZ_PERF: PerfMetric[] = [
  { metric: "Route JS Decoded", next: "1,927.9 KB (27 reqs)", nat: "1,099.3 KB (32 reqs)", delta: "-43.0%" },
  { metric: "V8 Script Exec Time (/default)", next: "263.7 ms", nat: "161.1 ms", delta: "-38.9% (1.64× faster)" },
  { metric: "V8 Script Total (10 routes)", next: "1,446.0 ms", nat: "597.7 ms", delta: "-58.7% (2.42× faster)" },
  { metric: "JS Heap Used (/default)", next: "21.80 MB", nat: "17.01 MB", delta: "-22.0%" },
  { metric: "JS Heap Avg (10 routes)", next: "13.46 MB", nat: "8.65 MB", delta: "-35.7% (10/10 wins)" },
  { metric: "FCP (/default)", next: "120.0 ms", nat: "76.0 ms", delta: "-36.7%" },
  { metric: "FCP Avg (10 routes)", next: "125.6 ms", nat: "83.2 ms", delta: "-33.8% (1.51× faster)" },
  { metric: "HTTP Server Throughput (/default)", next: "93 req/s (14.4 ms p50)", nat: "1,364 req/s (1.2 ms p50)", delta: "14.7× faster" },
  { metric: "Live DOM Nodes (elements / comments)", next: "1,188 (942 / 31)", nat: "1,282 (948 / 116)", delta: "+7.9% (0 comments on /)" },
  { metric: "Soft Navigation (/default → /crm)", next: "92.9 ms", nat: "1.2 ms", delta: "77× faster" },
  { metric: "Layout + Style Time (/default)", next: "102.4 ms", nat: "238.9 ms", delta: "+133%", worse: true },
  { metric: "Sidebar Toggle Latency", next: "54.3 ms", nat: "166.6 ms", delta: "+207%", worse: true },
  { metric: "Console / Network Errors (10 routes)", next: "0", nat: "0", delta: "Exact 1:1 parity" },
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
      "next start renders full dashboard (84.5 ms script, 10.79 MB heap, 1,636 DOM). nat start returns HTTP 200 RSC SSR HTML (2.3 ms TTFB, 36 ms FCP, 0 errors) but client hydration stops at DOM=53 inside ThemeProvider/TooltipProvider.",
  },
  {
    repo: "Kiranism/next-shadcn-dashboard-starter",
    route: "/dashboard/overview",
    status: "Env-gated (both)",
    detail: "Both next start and nat start return an error page (DOM=19) without Clerk API keys in .env.",
  },
  {
    repo: "aurorascharff/next16-commerce",
    route: "/",
    status: "DB-gated (both)",
    detail: "Both next build/start and nat start require a live PostgreSQL DATABASE_URL in .env.",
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
    <div className="mx-auto max-w-5xl px-6 py-16">
      <span className="bliss-eyebrow bliss-eyebrow--emerald mb-3">Verified Performance</span>
      <h1 className="text-3xl font-semibold tracking-[-0.04em] text-[#09090b] sm:text-4xl">
        Benchmarks
      </h1>
      <p className="mt-3 max-w-2xl text-[15px] leading-relaxed text-[#71717a]">
        Standardised, reproducible benchmarks comparing{" "}
        <code className="font-mono text-xs text-[#09090b]">Classic React 19</code>,{" "}
        <code className="font-mono text-xs text-[#09090b]">React 19 + React Compiler</code>,{" "}
        <code className="font-mono text-xs text-[#09090b]">Next.js 16</code>, and{" "}
        <code className="font-mono text-xs text-[#09090b]">Native Next (nat)</code> — including areas where{" "}
        <code className="font-mono text-xs text-[#09090b]">nat</code> is currently behind baseline.
      </p>

      {/* 1. React 19 All-20-Primitives Adversarial Gauntlet */}
      <section id="react19-gauntlet" className="mt-12 border-t border-[#e4e4e7] pt-10">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <h2 className="text-lg font-semibold tracking-[-0.025em] text-[#09090b]">
              1. React 19 All-20-Primitives Adversarial Gauntlet (3-Way)
            </h2>
            <p className="mt-1 text-xs leading-relaxed text-[#71717a]">
              Identical un-memoized React 19 source (<code className="font-mono text-[#27272a]">benchmarks/react19-gauntlet/src/GauntletApp.tsx</code>, zero{" "}
              <code className="font-mono">React.memo</code>) exercising all 19 React 19 hooks +{" "}
              <code className="font-mono">use(Context | Promise)</code> + React 19.2{" "}
              <code className="font-mono">&lt;Activity&gt;</code>, custom hooks, early returns, form actions &amp; DOM hoisting across ~420 live components. Headless Chrome CDP, 1 warmup + median of 3 runs, <span className="font-medium text-[#047857]">8/8 exact 3-way parity</span>.
            </p>
          </div>
          <a
            href="https://github.com/MayukhChakrabortyDX/Native-Next/tree/main/benchmarks/react19-gauntlet"
            target="_blank"
            rel="noreferrer"
            className="text-xs font-medium text-[#7c3aed] hover:text-[#09090b]"
          >
            View source &amp; runner →
          </a>
        </div>

        <div className="mt-6 grid grid-cols-2 gap-4 sm:grid-cols-4">
          {[
            ["4.51×", "vs Classic React 19", "59.87 ms vs 270.19 ms"],
            ["2.13×", "vs React Compiler", "59.87 ms vs 127.30 ms"],
            ["4.09×", "Lower peak heap", "2.64 MB vs 10.79 MB RC"],
            ["-52.2%", "Smaller gzip JS", "35.76 KB vs 74.88 KB RC"],
          ].map(([stat, label, detail]) => (
            <div key={label} className="bliss-card p-5">
              <div className="font-mono text-2xl font-semibold tracking-tight text-[#09090b]">{stat}</div>
              <div className="mt-1.5 text-xs font-medium text-[#27272a]">{label}</div>
              <div className="mt-0.5 font-mono text-[11px] text-[#71717a]">{detail}</div>
            </div>
          ))}
        </div>

        <div className="mt-6 overflow-x-auto rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_3px_rgba(0,0,0,0.03)]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#e4e4e7] bg-[#f4f4f5] font-mono text-[11px] uppercase tracking-[0.08em] text-[#09090b]">
                <th className="px-4 py-3 font-semibold">Stress Phase (V8 ScriptDuration)</th>
                <th className="px-4 py-3 text-right font-semibold">Classic React 19</th>
                <th className="px-4 py-3 text-right font-semibold">React Compiler</th>
                <th className="px-4 py-3 text-right font-semibold">Native Next (nat)</th>
                <th className="px-4 py-3 text-right font-semibold">vs Classic</th>
                <th className="px-4 py-3 text-right font-semibold">vs R-Comp</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#f0f0f1]">
              {GAUNTLET_PHASES.map((p) => (
                <tr key={p.phase} className="transition-colors hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3 font-medium text-[#09090b]">{p.phase}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#71717a]">{p.classic}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#52525b]">{p.compiler}</td>
                  <td className="px-4 py-3 text-right font-mono font-semibold text-[#09090b]">{p.nat}</td>
                  <td className={`px-4 py-3 text-right font-mono font-medium ${p.worse ? "text-[#b45309]" : "text-[#047857]"}`}>
                    {p.vsClassic}
                  </td>
                  <td className={`px-4 py-3 text-right font-mono font-medium ${p.worse ? "text-[#b45309]" : "text-[#7c3aed]"}`}>
                    {p.vsCompiler}
                  </td>
                </tr>
              ))}
              <tr className="bg-[#f4f4f5]/70 font-semibold">
                <td className="px-4 py-3 text-[#09090b]">TOTAL V8 SCRIPT DURATION (8/8 Parity)</td>
                <td className="px-4 py-3 text-right font-mono text-[#71717a]">270.19 ms</td>
                <td className="px-4 py-3 text-right font-mono text-[#52525b]">127.30 ms</td>
                <td className="px-4 py-3 text-right font-mono text-[#09090b]">59.87 ms</td>
                <td className="px-4 py-3 text-right font-mono text-[#047857]">4.51×</td>
                <td className="px-4 py-3 text-right font-mono text-[#7c3aed]">2.13×</td>
              </tr>
            </tbody>
          </table>
        </div>

        <h3 className="mb-3 mt-8 text-xs font-semibold uppercase tracking-[0.1em] text-[#71717a]">
          Forced-GC Memory Profile &amp; Client Bundle (CDP <code className="font-mono text-[#09090b]">HeapProfiler.collectGarbage</code>)
        </h3>
        <div className="overflow-x-auto rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_3px_rgba(0,0,0,0.03)]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#e4e4e7] bg-[#f4f4f5] font-mono text-[11px] uppercase tracking-[0.08em] text-[#09090b]">
                <th className="px-4 py-3 font-semibold">Metric</th>
                <th className="px-4 py-3 text-right font-semibold">Classic React 19</th>
                <th className="px-4 py-3 text-right font-semibold">React Compiler</th>
                <th className="px-4 py-3 text-right font-semibold">Native Next (nat)</th>
                <th className="px-4 py-3 text-right font-semibold">vs R-Comp</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#f0f0f1]">
              {GAUNTLET_MEMORY.map((m) => (
                <tr key={m.metric} className="transition-colors hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3 font-medium text-[#09090b]">{m.metric}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#71717a]">{m.classic}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#52525b]">{m.compiler}</td>
                  <td className="px-4 py-3 text-right font-mono font-semibold text-[#09090b]">{m.nat}</td>
                  <td className="px-4 py-3 text-right font-mono font-medium text-[#047857]">{m.vsCompiler}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* 2. 4-Way Unbiased Real-World Stress Benchmark */}
      <section id="realworld-stress" className="mt-14 border-t border-[#e4e4e7] pt-10">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <h2 className="text-lg font-semibold tracking-[-0.025em] text-[#09090b]">
              2. Unbiased Real-World Stress Benchmark (4-Way: Classic vs. R-Comp vs. Old nat vs. New nat)
            </h2>
            <p className="mt-1 text-xs leading-relaxed text-[#71717a]">
              Mixed application combining Compat-bailed third-party hook components (keyed data table with edit/swap/rotate/filter/sort), guarded forms + early returns, mixed HTML + stateful component holes, and deferred search. Interleaved Chrome 159 CDP runs (median of 3), <span className="font-medium text-[#047857]">6/6 exact 4-way parity</span>.
            </p>
          </div>
          <a
            href="https://github.com/MayukhChakrabortyDX/Native-Next/tree/main/benchmarks/realworld-stress"
            target="_blank"
            rel="noreferrer"
            className="text-xs font-medium text-[#7c3aed] hover:text-[#09090b]"
          >
            View source &amp; runner →
          </a>
        </div>

        <div className="mt-6 grid grid-cols-2 gap-4 sm:grid-cols-4">
          {[
            ["3.78×", "vs Classic React 19", "30.23 ms vs 114.41 ms"],
            ["3.16×", "vs React Compiler", "30.23 ms vs 95.39 ms"],
            ["11.71×", "vs Old nat v0.4.0", "30.23 ms vs 353.87 ms"],
            ["27.70×", "Faster keyed table", "11.98 ms vs 331.83 ms old"],
          ].map(([stat, label, detail]) => (
            <div key={label} className="bliss-card p-5">
              <div className="font-mono text-2xl font-semibold tracking-tight text-[#09090b]">{stat}</div>
              <div className="mt-1.5 text-xs font-medium text-[#27272a]">{label}</div>
              <div className="mt-0.5 font-mono text-[11px] text-[#71717a]">{detail}</div>
            </div>
          ))}
        </div>

        <div className="mt-6 overflow-x-auto rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_3px_rgba(0,0,0,0.03)]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#e4e4e7] bg-[#f4f4f5] font-mono text-[11px] uppercase tracking-[0.08em] text-[#09090b]">
                <th className="px-4 py-3 font-semibold">Stress Phase (V8 ScriptDuration)</th>
                <th className="px-4 py-3 text-right font-semibold">Classic</th>
                <th className="px-4 py-3 text-right font-semibold">R-Comp</th>
                <th className="px-4 py-3 text-right font-semibold">Old nat</th>
                <th className="px-4 py-3 text-right font-semibold">New nat</th>
                <th className="px-4 py-3 text-right font-semibold">vs Classic</th>
                <th className="px-4 py-3 text-right font-semibold">vs Old nat</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#f0f0f1]">
              {REALWORLD_PHASES.map((p) => (
                <tr key={p.phase} className="transition-colors hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3 font-medium text-[#09090b]">{p.phase}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#71717a]">{p.classic}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#52525b]">{p.compiler}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#71717a]">{p.oldNat}</td>
                  <td className="px-4 py-3 text-right font-mono font-semibold text-[#09090b]">{p.newNat}</td>
                  <td className="px-4 py-3 text-right font-mono font-medium text-[#047857]">{p.vsClassic}</td>
                  <td className="px-4 py-3 text-right font-mono font-medium text-[#7c3aed]">{p.vsOld}</td>
                </tr>
              ))}
              <tr className="bg-[#f4f4f5]/70 font-semibold">
                <td className="px-4 py-3 text-[#09090b]">TOTAL V8 SCRIPT DURATION (6/6 Parity)</td>
                <td className="px-4 py-3 text-right font-mono text-[#71717a]">114.41 ms</td>
                <td className="px-4 py-3 text-right font-mono text-[#52525b]">95.39 ms</td>
                <td className="px-4 py-3 text-right font-mono text-[#71717a]">353.87 ms</td>
                <td className="px-4 py-3 text-right font-mono text-[#09090b]">30.23 ms</td>
                <td className="px-4 py-3 text-right font-mono text-[#047857]">3.78×</td>
                <td className="px-4 py-3 text-right font-mono text-[#7c3aed]">11.71×</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div className="mt-5 overflow-x-auto rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_3px_rgba(0,0,0,0.03)]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#e4e4e7] bg-[#f4f4f5] font-mono text-[11px] uppercase tracking-[0.08em] text-[#09090b]">
                <th className="px-4 py-3 font-semibold">Layout, Memory, Blink DOM &amp; Bundle</th>
                <th className="px-4 py-3 text-right font-semibold">Classic</th>
                <th className="px-4 py-3 text-right font-semibold">R-Comp</th>
                <th className="px-4 py-3 text-right font-semibold">Old nat</th>
                <th className="px-4 py-3 text-right font-semibold">New nat</th>
                <th className="px-4 py-3 text-right font-semibold">Delta</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#f0f0f1]">
              {REALWORLD_MEMORY.map((m) => (
                <tr key={m.metric} className="transition-colors hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3 font-medium text-[#09090b]">{m.metric}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#71717a]">{m.classic}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#52525b]">{m.compiler}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#71717a]">{m.oldNat}</td>
                  <td className="px-4 py-3 text-right font-mono font-semibold text-[#09090b]">{m.newNat}</td>
                  <td className="px-4 py-3 text-right font-mono font-medium text-[#047857]">{m.note}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* 3. Build & Static Bundle */}
      <section className="mt-14 border-t border-[#e4e4e7] pt-10">
        <h2 className="mb-1 text-lg font-semibold tracking-[-0.025em] text-[#09090b]">
          3. Cold compilation &amp; static JS output (4 OSS Next.js 16 repos)
        </h2>
        <p className="mb-5 text-xs text-[#71717a]">
          Cold output dirs (<code className="font-mono text-[#27272a]">.next/</code> and{" "}
          <code className="font-mono text-[#27272a]">fast_build/</code> deleted before each run). JS measured recursively on static chunks (raw / gzip).
        </p>

        <div className="overflow-x-auto rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_3px_rgba(0,0,0,0.03)]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#e4e4e7] bg-[#f4f4f5] font-mono text-[11px] uppercase tracking-[0.08em] text-[#09090b]">
                <th className="px-4 py-3 font-semibold">Repository</th>
                <th className="px-4 py-3 text-right font-semibold">Files</th>
                <th className="px-4 py-3 text-right font-semibold">next build</th>
                <th className="px-4 py-3 text-right font-semibold">nat compile</th>
                <th className="px-4 py-3 text-right font-semibold">Speedup</th>
                <th className="px-4 py-3 text-right font-semibold">JS Delta</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#f0f0f1]">
              {BUILD_ROWS.map((r) => (
                <tr key={r.repo} className="align-top transition-colors hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3.5">
                    <a
                      href={r.url}
                      target="_blank"
                      rel="noreferrer"
                      className="font-mono font-medium text-[#09090b] hover:text-[#7c3aed]"
                    >
                      {r.repo}
                    </a>
                    <div className="mt-0.5 text-[11px] text-[#71717a]">
                      {r.stack} · <code className="font-mono">{r.sha}</code>
                    </div>
                    <div className="mt-1 font-mono text-[11px] text-[#a1a1aa]">
                      Next: {r.nextJS} · nat: {r.nccJS}
                    </div>
                    {r.note && <div className="mt-1 text-[11px] text-[#71717a]">{r.note}</div>}
                  </td>
                  <td className="px-4 py-3.5 text-right font-mono text-[#71717a]">{r.files}</td>
                  <td className="px-4 py-3.5 text-right font-mono text-[#71717a]">{r.nextBuild}</td>
                  <td className="px-4 py-3.5 text-right font-mono font-semibold text-[#09090b]">{r.nccBuild}</td>
                  <td className="px-4 py-3.5 text-right font-mono font-medium text-[#7c3aed]">{r.speedup}</td>
                  <td
                    className={`px-4 py-3.5 text-right font-mono font-medium ${
                      r.jsWorse ? "text-[#b45309]" : r.jsDelta === "—" ? "text-[#a1a1aa]" : "text-[#047857]"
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

      {/* 4. Client-side Chrome CDP runtime */}
      <section className="mt-14 border-t border-[#e4e4e7] pt-10">
        <h2 className="mb-1 text-lg font-semibold tracking-[-0.025em] text-[#09090b]">
          4. Client-side runtime — arhamkhnz/next-shadcn-admin-dashboard (<code className="font-mono text-sm text-[#52525b]">/dashboard/default</code>)
        </h2>
        <p className="mb-5 text-xs text-[#71717a]">
          Headless Chrome CDP, median of 3 cold-cache navigations (+ 1 discarded warmup), viewport{" "}
          <code className="font-mono text-[#27272a]">1280×800</code>.
        </p>

        <div className="overflow-x-auto rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_3px_rgba(0,0,0,0.03)]">
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr className="border-b border-[#e4e4e7] bg-[#f4f4f5] font-mono text-[11px] uppercase tracking-[0.08em] text-[#09090b]">
                <th className="px-4 py-3 font-semibold">Metric</th>
                <th className="px-4 py-3 text-right font-semibold">Next.js (next start)</th>
                <th className="px-4 py-3 text-right font-semibold">Native Next (nat start)</th>
                <th className="px-4 py-3 text-right font-semibold">Delta</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#f0f0f1]">
              {ARHAMKHNZ_PERF.map((m) => (
                <tr key={m.metric} className="transition-colors hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3 font-medium text-[#09090b]">{m.metric}</td>
                  <td className="px-4 py-3 text-right font-mono text-[#71717a]">{m.next}</td>
                  <td className="px-4 py-3 text-right font-mono font-semibold text-[#09090b]">{m.nat}</td>
                  <td
                    className={`px-4 py-3 text-right font-mono font-medium ${
                      m.worse ? "text-[#b45309]" : m.delta === "0" ? "text-[#71717a]" : "text-[#047857]"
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
        <h3 className="mb-3 mt-8 text-xs font-semibold uppercase tracking-[0.1em] text-[#71717a]">
          Runtime status across all 4 repos
        </h3>
        <div className="overflow-hidden rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_2px_rgba(0,0,0,0.04)]">
          <div className="divide-y divide-[#f0f0f1]">
            {RUNTIME_STATUS.map((s) => (
              <div key={s.repo} className="grid grid-cols-1 gap-1 px-5 py-3.5 text-xs sm:grid-cols-[240px_120px_1fr] sm:gap-4">
                <div>
                  <div className="font-mono font-medium text-[#09090b]">{s.repo.split("/")[1]}</div>
                  <div className="font-mono text-[11px] text-[#71717a]">{s.route}</div>
                </div>
                <div className="font-mono text-[11px] font-medium text-[#7c3aed]">{s.status}</div>
                <div className="text-[#52525b]">{s.detail}</div>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* 5. Where we are currently behind baseline */}
      <section className="mt-14 border-t border-[#e4e4e7] pt-10">
        <h2 className="mb-4 text-lg font-semibold tracking-[-0.025em] text-[#09090b]">
          5. Where we are currently behind baseline
        </h2>
        <div className="overflow-hidden rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_2px_rgba(0,0,0,0.04)]">
          <div className="divide-y divide-[#f0f0f1]">
            {BEHIND_BASELINE.map(([title, desc]) => (
              <div key={title} className="grid grid-cols-1 gap-1 px-5 py-3.5 text-xs sm:grid-cols-[220px_1fr] sm:gap-4">
                <span className="font-semibold text-[#b45309]">{title}</span>
                <span className="text-[#52525b]">{desc}</span>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* 5. Methodology & Replication */}
      <section className="mt-14 border-t border-[#e4e4e7] pt-10">
        <div className="grid grid-cols-1 gap-6 sm:grid-cols-2">
          <div className="bliss-card p-6">
            <h2 className="mb-3 text-base font-semibold tracking-[-0.02em] text-[#09090b]">Methodology</h2>
            <ul className="space-y-2.5 text-xs leading-relaxed text-[#52525b]">
              <li>
                <span className="font-semibold text-[#09090b]">Hardware:</span> AMD Ryzen 7 7700 (16 cores), Windows 11 x64, Node{" "}
                <code className="font-mono text-[#27272a]">v22.17.0</code>, Go{" "}
                <code className="font-mono text-[#27272a]">1.27.4</code>.
              </li>
              <li>
                <span className="font-semibold text-[#09090b]">Clean installs:</span> Repos with a tracked{" "}
                <code className="font-mono text-[#27272a]">package-lock.json</code> install via{" "}
                <code className="font-mono text-[#27272a]">npm ci --ignore-scripts</code> (zero dependency patches).
              </li>
              <li>
                <span className="font-semibold text-[#09090b]">Cold builds:</span>{" "}
                <code className="font-mono text-[#27272a]">.next/</code> and{" "}
                <code className="font-mono text-[#27272a]">fast_build/</code> are deleted before every timed run with{" "}
                <code className="font-mono text-[#27272a]">NEXT_TELEMETRY_DISABLED=1</code>.
              </li>
              <li>
                <span className="font-semibold text-[#09090b]">Client profiling:</span> Zero-dependency Chrome DevTools Protocol
                harness (<code className="font-mono text-[#27272a]">--headless=new</code>,{" "}
                <code className="font-mono text-[#27272a]">Network.setCacheDisabled(true)</code>, fresh tab per run, 1
                discarded warmup + median of N runs).
              </li>
            </ul>
          </div>

          <div className="bliss-card p-6">
            <h2 className="mb-3 text-base font-semibold tracking-[-0.02em] text-[#09090b]">How to replicate</h2>
            <div className="flex flex-col items-start gap-2.5">
              <CopyCommand command="go build -o nat ./cmd/nat" />
              <CopyCommand command="cd benchmarks/react19-gauntlet && npm install && npm run bench" />
              <CopyCommand command="cd benchmarks/realworld-stress && npm install && node run-benchmark.mjs" />
              <CopyCommand command="node scripts/benchmark.mjs --setup && node scripts/perf-benchmark.mjs" />
            </div>
            <p className="mt-4 text-[11px] leading-relaxed text-[#71717a]">
              The React 19 All-20-Primitives Gauntlet lives directly in{" "}
              <code className="font-mono text-[#27272a]">benchmarks/react19-gauntlet/</code> and writes{" "}
              <code className="font-mono text-[#27272a]">results.json</code>. The 4 open-source Next.js repos clone into gitignored{" "}
              <code className="font-mono text-[#27272a]">tests/</code> and output <code className="font-mono text-[#27272a]">BENCHMARKS.md</code> &amp;{" "}
              <code className="font-mono text-[#27272a]">PERF_BENCHMARKS.md</code>.
            </p>
          </div>
        </div>
      </section>
    </div>
  );
}
