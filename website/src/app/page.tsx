import Link from "next/link";
import { CopyCommand } from "@/components/geist/CopyCommand";
import { CodeShowcase } from "@/components/geist/CodeShowcase";

const REPO_URL = "https://github.com/MayukhChakrabortyDX/Native-Next";
const DOWNLOAD_URL = `${REPO_URL}/releases/latest`;

const PIPELINE = [
  ["01", "Understand", "internal/understand", "tsgo AST, App Router scan, RSC boundary graph"],
  ["02", "Transform", "internal/transform", "Hoisted <template>, loop unrolling, $T lowering"],
  ["03", "Construct", "internal/construct", "Strict tsgo type check, _islands.js, route wrappers"],
  ["04", "Bundle", "internal/bundle", "esbuild chunks, assets, _rsc/*, _api/*, config.json"],
  ["05", "Link", "internal/link", "Whole-program chunk LTO, modulepreload hints"],
];

const PARSERS = [
  ["tsgo", "TS/TSX/JS AST and strict semantic checking"],
  ["esbuild", "Bundling, code splitting, fonts, static images"],
  ["tdewolff/parse/v2/css", "CSS and CSS Modules"],
  ["tidwall/jsonc", "tsconfig.json"],
  ["godotenv", ".env* and NEXT_PUBLIC_* defines"],
];

export default function HomePage() {
  return (
    <div className="mx-auto max-w-4xl px-6">
      {/* Hero */}
      <section className="py-20 sm:py-24">
        <h1 className="max-w-2xl text-3xl font-semibold tracking-tight text-white sm:text-4xl sm:leading-[1.15]">
          Compile Next.js to pure HTML, CSS &amp; JS. Zero React overhead.
        </h1>
        <p className="mt-4 max-w-xl text-sm leading-relaxed text-[#888]">
          <code className="font-mono text-[#ededed]">ncc</code> lowers App Router apps into hoisted{" "}
          <code className="font-mono text-[#ededed]">&lt;template&gt;</code> elements, a Flat State Tree (
          <code className="font-mono text-[#ededed]">$T</code>), and Vercel Build Output API v3.
        </p>

        <div className="mt-8 flex flex-wrap items-center gap-3">
          <CopyCommand command="ncc compile -o .vercel/output" />
          <a
            href={DOWNLOAD_URL}
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-10 items-center gap-1.5 rounded-md bg-[#3b62e8] px-4 text-xs font-medium text-white transition-colors hover:bg-[#4d72f0]"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-3.5 w-3.5" aria-hidden="true">
              <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
              <polyline points="7 10 12 15 17 10" />
              <line x1="12" y1="15" x2="12" y2="3" />
            </svg>
            <span>Download</span>
          </a>
          <Link
            href="/docs"
            className="inline-flex h-10 items-center rounded-md border border-[#2a2a2a] bg-[#111] px-4 text-xs font-medium text-[#ededed] transition-colors hover:border-[#444] hover:text-white"
          >
            Docs
          </Link>
          <a
            href={REPO_URL}
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-10 items-center gap-1.5 px-2 text-xs text-[#888] transition-colors hover:text-white"
          >
            <svg viewBox="0 0 24 24" fill="currentColor" className="h-4 w-4" aria-hidden="true">
              <path
                fillRule="evenodd"
                clipRule="evenodd"
                d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"
              />
            </svg>
            <span>GitHub</span>
          </a>
        </div>
      </section>

      {/* Output example */}
      <section className="pb-20">
        <CodeShowcase />
      </section>

      {/* Open-source benchmark highlight */}
      <section className="border-t border-[#1c1c1c] py-16">
        <div className="mb-6 flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <h2 className="text-sm font-medium text-white">Benchmark highlight</h2>
            <p className="mt-1 text-xs text-[#666]">
              <a
                href="https://github.com/arhamkhnz/next-shadcn-admin-dashboard"
                target="_blank"
                rel="noreferrer"
                className="font-mono text-[#aaa] underline decoration-[#333] underline-offset-4 hover:text-white"
              >
                arhamkhnz/next-shadcn-admin-dashboard
              </a>{" "}
              · 360 TS/TSX files · Next 16.5.3 / React 19.3.1 ·{" "}
              <code className="font-mono text-[#888]">/dashboard/default</code>
            </p>
          </div>
          <Link
            href="/benchmarks"
            className="text-xs text-[#6b8eff] transition-colors hover:text-white"
          >
            All 4 repos &amp; methodology →
          </Link>
        </div>

        <div className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-[#1c1c1c] bg-[#1c1c1c] sm:grid-cols-4">
          {[
            ["14.6×", "Faster cold build", "3.88s vs 56.52s"],
            ["2.42×", "Faster V8 script", "597.7 ms vs 1,446.0 ms"],
            ["-35.7%", "Less JS heap", "8.65 MB vs 13.46 MB"],
            ["-34.2%", "Gzipped JS", "872.4 KB vs 1,326.1 KB"],
          ].map(([stat, label, detail]) => (
            <div key={label} className="bg-black p-4">
              <div className="font-mono text-xl font-semibold tracking-tight text-white">{stat}</div>
              <div className="mt-1 text-xs text-[#aaa]">{label}</div>
              <div className="mt-0.5 font-mono text-[11px] text-[#666]">{detail}</div>
            </div>
          ))}
        </div>

        {/* React 19 All-20-Primitives Gauntlet highlight */}
        <div className="mb-4 mt-10 flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <h3 className="text-xs font-medium text-white">React 19 All-20-Primitives Gauntlet (3-Way)</h3>
            <p className="mt-0.5 text-xs text-[#666]">
              All 19 React 19 hooks + <code className="font-mono text-[#888]">use()</code> + React 19.2 features · ~420 live components · 8/8 exact parity vs. Classic React 19 &amp; React Compiler
            </p>
          </div>
          <Link
            href="/benchmarks#react19-gauntlet"
            className="text-xs text-[#6b8eff] transition-colors hover:text-white"
          >
            Full gauntlet breakdown &amp; replicate →
          </Link>
        </div>

        <div className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-[#1c1c1c] bg-[#1c1c1c] sm:grid-cols-4">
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
      </section>

      {/* Pipeline */}
      <section className="border-t border-[#1c1c1c] py-16">
        <h2 className="mb-6 text-sm font-medium text-white">Pipeline</h2>
        <div className="divide-y divide-[#1c1c1c] border-y border-[#1c1c1c]">
          {PIPELINE.map(([num, name, pkg, detail]) => (
            <div
              key={num}
              className="grid grid-cols-1 gap-1 py-3.5 text-xs sm:grid-cols-[40px_110px_170px_1fr] sm:items-center sm:gap-4"
            >
              <span className="font-mono text-[#6b8eff]">{num}</span>
              <span className="font-medium text-[#ededed]">{name}</span>
              <code className="font-mono text-[#666]">{pkg}</code>
              <span className="text-[#888]">{detail}</span>
            </div>
          ))}
        </div>
      </section>

      {/* Design constraints */}
      <section className="border-t border-[#1c1c1c] py-16">
        <div className="grid grid-cols-1 gap-12 sm:grid-cols-2">
          <div>
            <h2 className="mb-4 text-sm font-medium text-white">Key mechanics</h2>
            <ul className="space-y-2.5 text-xs leading-relaxed text-[#888]">
              <li>
                <span className="text-[#ededed]">Flat State Tree ($T)</span> — State lives in numeric frames (
                <code className="font-mono text-[#ccc]">$.v[i]</code>), not hook closures or fiber lists.
              </li>
              <li>
                <span className="text-[#ededed]">True RSC split</span> — Server Components stay in{" "}
                <code className="font-mono text-[#ccc]">functions/_rsc/*</code>; only Server→Client entries split.
              </li>
              <li>
                <span className="text-[#ededed]">Compat boundary</span> — Third-party UI (Radix, motion, etc.)
                runs through <code className="font-mono text-[#ccc]">__nnCompatCall</code> with in-place morphing.
              </li>
              <li>
                <span className="text-[#ededed]">Persistent Node worker</span> —{" "}
                <code className="font-mono text-[#ccc]">ncc start</code> supports{" "}
                <code className="font-mono text-[#ccc]">cookies()</code>,{" "}
                <code className="font-mono text-[#ccc]">headers()</code>, and SSE without respawning Node.
              </li>
            </ul>
          </div>

          <div>
            <h2 className="mb-4 text-sm font-medium text-white">Parsers (no custom lexers)</h2>
            <ul className="space-y-2 text-xs">
              {PARSERS.map(([name, role]) => (
                <li key={name} className="flex flex-col sm:flex-row sm:justify-between sm:gap-4">
                  <code className="font-mono text-[#ededed]">{name}</code>
                  <span className="text-[#666]">{role}</span>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </section>
    </div>
  );
}
