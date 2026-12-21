import Link from "next/link";
import { CopyCommand } from "@/components/geist/CopyCommand";
import { CodeShowcase } from "@/components/geist/CodeShowcase";

const PIPELINE = [
  ["01", "Understand", "internal/understand", "tsgo AST, App Router scan, RSC boundary graph"],
  ["02", "Transform", "internal/transform", "Hoisted <template>, loop unrolling, $T lowering"],
  ["03", "Construct", "internal/construct", "Strict tsgo type check, _islands.js, route wrappers"],
  ["04", "Bundle", "internal/bundle", "esbuild chunks, assets, _rsc/*, _api/*, config.json"],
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
          <Link
            href="/docs"
            className="inline-flex h-10 items-center rounded-md bg-[#3b62e8] px-4 text-xs font-medium text-white transition-colors hover:bg-[#4d72f0]"
          >
            Docs
          </Link>
          <Link
            href="/support"
            className="inline-flex h-10 items-center px-2 text-xs text-[#888] transition-colors hover:text-white"
          >
            Support matrix →
          </Link>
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
            ["8.8×", "Faster build", "4.20s vs 37.17s"],
            ["6.2×", "Faster V8 script", "37.4 ms vs 230.4 ms"],
            ["2.3×", "Less JS heap", "10.39 MB vs 24.16 MB"],
            ["-34.2%", "Gzipped JS", "873.7 KB vs 1,328.3 KB"],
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
