import type { Metadata } from "next";
import { CopyCommand } from "@/components/geist/CopyCommand";

export const metadata: Metadata = {
  title: "Benchmarks — Native Next",
  description:
    "Reproducible build and Chrome CDP client-side runtime benchmarks comparing next build / next start vs. ncc compile / ncc start across 4 open-source Next.js 16 + React 19 apps.",
};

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
    files: 360,
    nextBuild: "37.17s",
    nccBuild: "4.20s",
    speedup: "8.8×",
    nextJS: "4,260.9 / 1,328.3 KB",
    nccJS: "3,087.1 / 873.7 KB",
    jsDelta: "-27.5% (-34.2% gz)",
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
  { metric: "Route JS Decoded", next: "1,381.3 KB (25 reqs)", ncc: "1,074.5 KB (67 reqs)", delta: "-22.2%" },
  { metric: "V8 Script Exec Time", next: "230.4 ms", ncc: "37.4 ms", delta: "-83.8% (6.2× faster)" },
  { metric: "JS Heap Used", next: "24.16 MB", ncc: "10.39 MB", delta: "-57.0% (2.3× less)" },
  { metric: "TTFB", next: "18.4 ms", ncc: "2.8 ms", delta: "-84.8%" },
  { metric: "FCP", next: "152.0 ms", ncc: "80.0 ms", delta: "-47.4%" },
  { metric: "LCP", next: "152.0 ms", ncc: "124.0 ms", delta: "-18.4%" },
  { metric: "DOMContentLoaded / Load", next: "147.7 / 399.4 ms", ncc: "21.3 / 21.3 ms", delta: "-94.7%" },
  { metric: "Layout + Style Time", next: "88.7 ms", ncc: "121.8 ms", delta: "+37.3%", worse: true },
  { metric: "CDP DOM Nodes (live + detached)", next: "1,669", ncc: "5,766 (1,815 live)", delta: "+245%", worse: true },
  { metric: "Console Errors", next: "0", ncc: "0", delta: "0" },
];

const RUNTIME_STATUS = [
  {
    repo: "arhamkhnz/next-shadcn-admin-dashboard",
    route: "/dashboard/default",
    status: "Full head-to-head",
    detail: "0 console errors, 67/67 interactive nodes, sidebar & theme toggles working, full TanStack table.",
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
    "HTTP JS request fan-out",
    "arhamkhnz loads 67 JS chunks on /dashboard/default vs Next.js's 25 chunks due to fine-grained esbuild island splitting.",
  ],
  [
    "Layout + Style recalc time",
    "121.8 ms vs Next.js's 88.7 ms (+37.3%) on /dashboard/default, driven by compat hydration morphing and 718 empty comment anchors.",
  ],
  [
    "Detached & comment DOM nodes",
    "5,766 CDP nodes (1,815 live including 718 compat comment anchors + ~3,950 detached) vs Next.js's 1,669.",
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
        Standardised, reproducible comparison of <code className="font-mono text-[#ededed]">next build</code> /{" "}
        <code className="font-mono text-[#ededed]">next start</code> vs.{" "}
        <code className="font-mono text-[#ededed]">ncc compile</code> /{" "}
        <code className="font-mono text-[#ededed]">ncc start</code> across 4 real open-source Next.js 16 + React 19
        repositories — including areas where <code className="font-mono text-[#ededed]">ncc</code> is currently behind
        baseline.
      </p>

      {/* 1. Build & Static Bundle */}
      <section className="mt-12 border-t border-[#1c1c1c] pt-10">
        <h2 className="mb-1 text-sm font-medium text-white">1. Cold compilation &amp; static JS output</h2>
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

      {/* 2. Client-side Chrome CDP runtime */}
      <section className="mt-12 border-t border-[#1c1c1c] pt-10">
        <h2 className="mb-1 text-sm font-medium text-white">
          2. Client-side runtime — arhamkhnz/next-shadcn-admin-dashboard (<code className="font-mono text-[#aaa]">/dashboard/default</code>)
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

      {/* 3. Where we are currently behind baseline */}
      <section className="mt-12 border-t border-[#1c1c1c] pt-10">
        <h2 className="mb-4 text-sm font-medium text-white">3. Where we are currently behind baseline</h2>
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
              <CopyCommand command="go build -o ncc.exe ./cmd/ncc" />
              <CopyCommand command="node scripts/benchmark.mjs --setup" />
              <CopyCommand command="node scripts/perf-benchmark.mjs" />
            </div>
            <p className="mt-3 text-[11px] leading-relaxed text-[#666]">
              All cloned test repositories live in the gitignored <code className="font-mono">tests/</code> directory.
              Raw outputs are written to <code className="font-mono">BENCHMARKS.md</code>,{" "}
              <code className="font-mono">benchmarks.json</code>, <code className="font-mono">PERF_BENCHMARKS.md</code>
              , and <code className="font-mono">perf-benchmarks.json</code>.
            </p>
          </div>
        </div>
      </section>
    </div>
  );
}
