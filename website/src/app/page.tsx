import Link from "next/link";
import { CopyCommand } from "@/components/geist/CopyCommand";
import { CodeShowcase } from "@/components/geist/CodeShowcase";

const REPO_URL = "https://github.com/MayukhChakrabortyDX/Native-Next";
const DOWNLOAD_URL = `${REPO_URL}/releases/latest`;

const PIPELINE = [
  ["01", "Understand", "internal/understand", "tsgo AST, App Router scan, RSC boundary graph"],
  ["02", "Transform", "internal/transform", "Tier 0 SVG folding, Tier 1 Bitmask AOT, Tier 1.5 wrapper inlining, Tier 2 $blk"],
  ["03", "Construct", "internal/construct", "Strict tsgo type check, _islands.js, route wrappers"],
  ["04", "Bundle", "internal/bundle", "esbuild chunks, assets, _rsc/*, _api/*, RFC 9842 headers"],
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
    <div className="mx-auto max-w-5xl px-6">
      {/* Hero */}
      <section className="py-20 sm:py-28">
        <div className="mb-5">
          <span className="bliss-eyebrow bliss-eyebrow--violet">
            React 19 · Next.js 16 · Zero VDOM
          </span>
        </div>
        <h1 className="max-w-3xl text-4xl font-semibold tracking-[-0.04em] text-[#09090b] sm:text-5xl sm:leading-[1.06]">
          Compile Next.js to pure HTML, CSS &amp; JS. Zero React overhead.
        </h1>
        <p className="mt-5 max-w-xl text-[16px] leading-relaxed text-[#71717a]">
          <code className="rounded-md border border-[#e4e4e7] bg-[#f4f4f5] px-1.5 py-0.5 font-mono text-[13.5px] text-[#09090b]">
            nat
          </code>{" "}
          lowers App Router apps into hoisted{" "}
          <code className="rounded-md border border-[#e4e4e7] bg-[#f4f4f5] px-1.5 py-0.5 font-mono text-[13.5px] text-[#09090b]">
            &lt;template&gt;
          </code>{" "}
          elements, zero-allocation Bitmask AOT signals, and Vercel Build Output API v3.
        </p>

        <div className="mt-9 flex flex-wrap items-center gap-3">
          <a
            href={DOWNLOAD_URL}
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-11 items-center gap-2 rounded-full bg-[#09090b] px-5 text-xs font-medium text-[#fafafa] transition-colors hover:bg-[#27272a]"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-3.5 w-3.5" aria-hidden="true">
              <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
              <polyline points="7 10 12 15 17 10" />
              <line x1="12" y1="15" x2="12" y2="3" />
            </svg>
            <span>Download nat</span>
          </a>
          <CopyCommand command="npm i -g @blissorg/native-next" />
          <Link
            href="/docs"
            className="inline-flex h-11 items-center rounded-full border border-[#e4e4e7] bg-white px-5 text-xs font-medium text-[#09090b] shadow-[0_1px_2px_rgba(0,0,0,0.04)] transition-colors hover:border-[#d4d4d8] hover:bg-[#f4f4f5]"
          >
            Read Docs
          </Link>
          <a
            href={REPO_URL}
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-11 items-center gap-1.5 px-3 text-xs font-medium text-[#71717a] transition-colors hover:text-[#09090b]"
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

      {/* Benchmarks highlight */}
      <section className="border-t border-[#e4e4e7] py-16">
        <div className="mb-6 flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <span className="bliss-eyebrow bliss-eyebrow--emerald mb-3">Benchmarks</span>
            <h2 className="text-xl font-semibold tracking-[-0.03em] text-[#09090b]">
              React 19 All-20-Primitives Gauntlet (3-Way)
            </h2>
            <p className="mt-1 text-xs text-[#71717a]">
              All 19 React 19 hooks + <code className="font-mono text-[#27272a]">use()</code> + React 19.2 features · ~420 live components · 8/8 exact parity vs. Classic React 19 &amp; React Compiler
            </p>
          </div>
          <Link
            href="/benchmarks#react19-gauntlet"
            className="text-xs font-medium text-[#7c3aed] transition-colors hover:text-[#09090b]"
          >
            Full gauntlet breakdown &amp; replicate →
          </Link>
        </div>

        <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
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

        {/* 4-Way Real-World Stress highlight */}
        <div className="mb-5 mt-12 flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <h3 className="text-base font-semibold tracking-[-0.02em] text-[#09090b]">
              4-Way Unbiased Real-World Stress (Tier 0 + 1 + 1.5 + 2)
            </h3>
            <p className="mt-0.5 text-xs text-[#71717a]">
              Keyed data table (edit/swap/rotate/sort), forms + early returns, mixed cards + stateful holes, deferred search · 6/6 exact parity
            </p>
          </div>
          <Link
            href="/benchmarks#realworld-stress"
            className="text-xs font-medium text-[#7c3aed] transition-colors hover:text-[#09090b]"
          >
            Full 4-way breakdown →
          </Link>
        </div>

        <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
          {[
            ["3.78×", "vs Classic React 19", "30.23 ms vs 114.41 ms"],
            ["3.16×", "vs React Compiler", "30.23 ms vs 95.39 ms"],
            ["11.71×", "vs Old nat v0.4.0", "30.23 ms vs 353.87 ms"],
            ["0 leaks", "Blink DOM & Heap", "2.11 MB peak · -64.4% gz"],
          ].map(([stat, label, detail]) => (
            <div key={label} className="bliss-card p-5">
              <div className="font-mono text-2xl font-semibold tracking-tight text-[#09090b]">{stat}</div>
              <div className="mt-1.5 text-xs font-medium text-[#27272a]">{label}</div>
              <div className="mt-0.5 font-mono text-[11px] text-[#71717a]">{detail}</div>
            </div>
          ))}
        </div>

        {/* Open-source repo highlight */}
        <div className="mb-5 mt-12 flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <h3 className="text-base font-semibold tracking-[-0.02em] text-[#09090b]">
              Open-Source Production Dashboard
            </h3>
            <p className="mt-0.5 text-xs text-[#71717a]">
              <a
                href="https://github.com/arhamkhnz/next-shadcn-admin-dashboard"
                target="_blank"
                rel="noreferrer"
                className="font-mono text-[#27272a] underline decoration-[#d4d4d8] underline-offset-4 hover:text-[#09090b]"
              >
                arhamkhnz/next-shadcn-admin-dashboard
              </a>{" "}
              · 358 TS/TSX files · 39 routes · 614 AOT templates · 663 wrappers inlined
            </p>
          </div>
          <Link
            href="/benchmarks"
            className="text-xs font-medium text-[#7c3aed] transition-colors hover:text-[#09090b]"
          >
            All 4 repos &amp; methodology →
          </Link>
        </div>

        <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
          {[
            ["14.8×", "Faster cold build", "3.83s vs 56.52s"],
            ["2.42×", "Faster V8 script", "597.7 ms vs 1,446.0 ms"],
            ["-35.7%", "Less JS heap", "8.65 MB vs 13.46 MB"],
            ["-34.2%", "Gzipped JS", "872.4 KB vs 1,326.1 KB"],
          ].map(([stat, label, detail]) => (
            <div key={label} className="bliss-card p-5">
              <div className="font-mono text-2xl font-semibold tracking-tight text-[#09090b]">{stat}</div>
              <div className="mt-1.5 text-xs font-medium text-[#27272a]">{label}</div>
              <div className="mt-0.5 font-mono text-[11px] text-[#71717a]">{detail}</div>
            </div>
          ))}
        </div>
      </section>

      {/* Pipeline */}
      <section className="border-t border-[#e4e4e7] py-16">
        <span className="bliss-eyebrow bliss-eyebrow--blue mb-3">Architecture</span>
        <h2 className="mb-6 text-xl font-semibold tracking-[-0.03em] text-[#09090b]">
          5-Stage Compiler Pipeline
        </h2>
        <div className="overflow-hidden rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_2px_rgba(0,0,0,0.04)]">
          <div className="divide-y divide-[#f0f0f1]">
            {PIPELINE.map(([num, name, pkg, detail]) => (
              <div
                key={num}
                className="grid grid-cols-1 gap-1 px-5 py-4 text-xs transition-colors hover:bg-[#09090b]/[0.015] sm:grid-cols-[44px_120px_180px_1fr] sm:items-center sm:gap-4"
              >
                <span className="font-mono font-semibold text-[#7c3aed]">{num}</span>
                <span className="font-semibold text-[#09090b]">{name}</span>
                <code className="font-mono text-[#71717a]">{pkg}</code>
                <span className="text-[#52525b]">{detail}</span>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Design constraints */}
      <section className="border-t border-[#e4e4e7] py-16">
        <div className="grid grid-cols-1 gap-6 sm:grid-cols-2">
          <div className="bliss-card p-6">
            <h2 className="mb-4 text-base font-semibold tracking-[-0.02em] text-[#09090b]">Key mechanics</h2>
            <ul className="space-y-3 text-xs leading-relaxed text-[#52525b]">
              <li>
                <span className="font-semibold text-[#09090b]">Multi-Tier AOT (0 / 1 / 1.5 / 2)</span> —{" "}
                <code className="font-mono text-[#27272a]">lucide-react</code> icons fold to inline{" "}
                <code className="font-mono text-[#27272a]">&lt;svg&gt;</code>, hooks compile to 32-bit Bitmask AOT,
                stateless wrappers inline under size budgets, and Compat-bailed subtrees lower to{" "}
                <code className="font-mono text-[#27272a]">$blk</code> blocks with LIS list reconciliation.
              </li>
              <li>
                <span className="font-semibold text-[#09090b]">True RSC split</span> — Server Components stay in{" "}
                <code className="font-mono text-[#27272a]">functions/_rsc/*</code>; only Server→Client entries split.
              </li>
              <li>
                <span className="font-semibold text-[#09090b]">Compat boundary</span> — Third-party UI (Radix, motion, etc.)
                runs through <code className="font-mono text-[#27272a]">__nnCompatCall</code> with in-place morphing.
              </li>
              <li>
                <span className="font-semibold text-[#09090b]">Persistent worker</span> —{" "}
                <code className="font-mono text-[#27272a]">nat start</code> supports{" "}
                <code className="font-mono text-[#27272a]">cookies()</code>,{" "}
                <code className="font-mono text-[#27272a]">headers()</code>, and SSE on Node, Bun, or Deno.
              </li>
            </ul>
          </div>

          <div className="bliss-card p-6">
            <h2 className="mb-4 text-base font-semibold tracking-[-0.02em] text-[#09090b]">
              Official parsers only
            </h2>
            <ul className="space-y-2.5 text-xs">
              {PARSERS.map(([name, role]) => (
                <li key={name} className="flex flex-col border-b border-[#f0f0f1] pb-2 last:border-0 last:pb-0 sm:flex-row sm:justify-between sm:gap-4">
                  <code className="font-mono font-medium text-[#09090b]">{name}</code>
                  <span className="text-[#71717a]">{role}</span>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </section>
    </div>
  );
}
