import type { Metadata } from "next";
import { CopyCommand } from "@/components/geist/CopyCommand";
import { HighlightCode } from "@/components/geist/HighlightCode";

export const metadata: Metadata = {
  title: "Docs — Native Next",
  description: "Quickstart, CLI reference, Bitmask AOT runtime primitives, and deployment.",
};

const PRIMITIVES = [
  ["$q(fn) / $fl()", "Flat-array microtask flush queue for Bitmask AOT state & DOM commits."],
  ["$ql(fn)", "Global Phase 2.5 layout-effect queue (runs after all DOM writes across components)."],
  ["$qp(fn)", "FIFO passive-effect queue for coalesced useEffect flushes."],
  ["$cx(ctx, onChange)", "Direct context cell subscription with O(1) teardown."],
  ["$ses(sub, snap, cb)", "Zero-VDOM useSyncExternalStore subscription with Object.is bailout."],
  ["$unmount / $dispose", "Single-pass teardown with compile-time __nnLeaf pruning."],
];

export default function DocsPage() {
  return (
    <div className="mx-auto max-w-5xl px-6 py-16">
      <div className="max-w-3xl space-y-12">
        <header>
          <span className="bliss-eyebrow bliss-eyebrow--violet mb-3">Documentation</span>
          <h1 className="text-3xl font-semibold tracking-[-0.04em] text-[#09090b] sm:text-4xl">
            Documentation
          </h1>
          <p className="mt-3 text-[15px] leading-relaxed text-[#71717a]">
            Reference for compiling, serving, and deploying React 19 + Next.js 16 App Router projects with{" "}
            <code className="rounded-md border border-[#e4e4e7] bg-[#f4f4f5] px-1.5 py-0.5 font-mono text-xs text-[#09090b]">
              nat
            </code>
            .
          </p>
        </header>

        <section id="install" className="space-y-4">
          <h2 className="text-base font-semibold tracking-[-0.02em] text-[#09090b]">Installation</h2>
          <p className="text-xs leading-relaxed text-[#52525b]">
            Install the <code className="font-mono text-[#09090b]">nat</code> CLI globally via npm (ships prebuilt
            native binaries for Linux, macOS, and Windows on <code className="font-mono text-[#09090b]">x64</code> &amp;{" "}
            <code className="font-mono text-[#09090b]">arm64</code> with zero <code className="font-mono text-[#09090b]">postinstall</code> scripts):
          </p>
          <div className="flex flex-wrap items-center gap-3">
            <CopyCommand command="npm i -g @blissorg/native-next" />
            <a
              href="https://github.com/MayukhChakrabortyDX/Native-Next/releases/latest"
              target="_blank"
              rel="noreferrer"
              className="inline-flex h-11 items-center rounded-full border border-[#e4e4e7] bg-white px-4 text-xs font-medium text-[#09090b] shadow-[0_1px_2px_rgba(0,0,0,0.04)] transition-colors hover:border-[#d4d4d8] hover:bg-[#f4f4f5]"
            >
              Or download binary from GitHub Releases →
            </a>
          </div>
        </section>

        <section id="quickstart" className="space-y-3">
          <h2 className="text-base font-semibold tracking-[-0.02em] text-[#09090b]">Quickstart</h2>
          <div className="bliss-code-window">
            <pre className="overflow-x-auto p-5 font-mono text-xs leading-relaxed text-[#e4e4e7]">
              <HighlightCode
                lang="sh"
                code={`# 1. Install globally via npm, pnpm, or bun
npm i -g @blissorg/native-next
nat --version

# 2. Compile & serve your Next.js 16 App Router project
nat compile ./my-app
nat start ./my-app -p 3000 --rt node   # or --rt bun | --rt deno

# Optional: build from source instead (requires Go 1.27+)
bash scripts/setup_tsgo.sh             # Windows: ./scripts/setup_tsgo.ps1
go build -o nat ./cmd/nat`}
              />
            </pre>
          </div>
        </section>

        <section id="cli" className="space-y-3">
          <h2 className="text-base font-semibold tracking-[-0.02em] text-[#09090b]">CLI</h2>
          <div className="overflow-x-auto rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_2px_rgba(0,0,0,0.04)]">
            <table className="w-full text-left text-xs">
              <tbody className="divide-y divide-[#f0f0f1]">
                <tr className="hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3.5 font-mono font-medium text-[#09090b]">nat compile [dir]</td>
                  <td className="px-4 py-3.5 font-mono text-[#7c3aed]">-o, --no-link, -v</td>
                  <td className="px-4 py-3.5 text-[#52525b]">Emit Vercel Build Output API v3 + linked ESM chunks.</td>
                </tr>
                <tr className="hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3.5 font-mono font-medium text-[#09090b]">nat start [dir]</td>
                  <td className="px-4 py-3.5 font-mono text-[#7c3aed]">-p &lt;n&gt;, --rt &lt;node|bun|deno&gt;</td>
                  <td className="px-4 py-3.5 text-[#52525b]">Serve static output + persistent server worker (default: node).</td>
                </tr>
                <tr className="hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3.5 font-mono font-medium text-[#09090b]">nat dev [dir]</td>
                  <td className="px-4 py-3.5 font-mono text-[#71717a]">-p, --port &lt;n&gt;</td>
                  <td className="px-4 py-3.5 text-[#52525b]">Watch, rebuild, SSE live reload.</td>
                </tr>
                <tr className="hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3.5 font-mono font-medium text-[#09090b]">nat version</td>
                  <td className="px-4 py-3.5 font-mono text-[#71717a]">-v, --version</td>
                  <td className="px-4 py-3.5 text-[#52525b]">Print version.</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <section id="runtime" className="space-y-3">
          <h2 className="text-base font-semibold tracking-[-0.02em] text-[#09090b]">Bitmask AOT Runtime Primitives</h2>
          <div className="overflow-hidden rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_2px_rgba(0,0,0,0.04)]">
            <div className="divide-y divide-[#f0f0f1]">
              {PRIMITIVES.map(([fn, desc]) => (
                <div key={fn} className="flex flex-col gap-1 px-4 py-3 text-xs sm:flex-row sm:gap-6">
                  <code className="w-44 shrink-0 font-mono font-medium text-[#7c3aed]">{fn}</code>
                  <span className="text-[#52525b]">{desc}</span>
                </div>
              ))}
            </div>
          </div>
        </section>

        <section id="boundary" className="bliss-card space-y-2 p-6">
          <h2 className="text-base font-semibold tracking-[-0.02em] text-[#09090b]">AOT vs. Compat boundary</h2>
          <p className="text-xs leading-relaxed text-[#52525b]">
            Pure components (including all 19 hooks, inlined custom hooks, early returns, and AST-proven{" "}
            <code className="font-mono text-[#09090b]">use(Context)</code>) are tagged{" "}
            <code className="font-mono text-[#09090b]">__nnNative = true</code> and execute directly on Bitmask AOT with
            zero Virtual DOM. Components using <code className="font-mono text-[#09090b]">use(Promise)</code>,{" "}
            <code className="font-mono text-[#09090b]">&lt;Suspense&gt;</code>,{" "}
            <code className="font-mono text-[#09090b]">&lt;Activity&gt;</code>, class components, or pre-compiled npm
            packages run through <code className="font-mono text-[#09090b]">@native-next/react-compat</code> with
            in-place DOM reconciliation.
          </p>
        </section>

        <section id="deploy" className="space-y-3">
          <h2 className="text-base font-semibold tracking-[-0.02em] text-[#09090b]">Deploy</h2>
          <div className="bliss-code-window">
            <pre className="overflow-x-auto p-5 font-mono text-xs text-[#e4e4e7]">
              <HighlightCode
                lang="sh"
                code={`nat compile -o .vercel/output\nvercel deploy --prebuilt`}
              />
            </pre>
          </div>
        </section>
      </div>
    </div>
  );
}
