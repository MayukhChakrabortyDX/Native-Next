import type { Metadata } from "next";
import { HighlightCode } from "@/components/geist/HighlightCode";

export const metadata: Metadata = {
  title: "Docs — Native Next",
  description: "Quickstart, CLI reference, Flat State Tree ($T) primitives, and deployment.",
};

const PRIMITIVES = [
  ["$f(initVals?)", "Allocate numeric state frame in $T."],
  ["$g(frame, idx)", "Tracked O(1) read of frame.v[idx]."],
  ["$s(frame, idx, v)", "O(1) slot write with targeted subscriber notify."],
  ["$w(frame, fn)", "Auto-tracked DOM text, attribute, or branch watcher."],
  ["$e(frame, slots, fn)", "Explicit-dependency useEffect subscription."],
  ["$d(frame)", "Synchronous disposal: unsubscribes, cleans up, deletes $T[id]."],
];

export default function DocsPage() {
  return (
    <div className="mx-auto max-w-4xl px-6 py-16">
      <div className="max-w-2xl space-y-12">
        <header>
          <h1 className="text-2xl font-semibold tracking-tight text-white">Documentation</h1>
          <p className="mt-2 text-sm text-[#888]">
            Reference for compiling, serving, and deploying React 19 + Next.js 16 App Router projects with{" "}
            <code className="font-mono text-[#ededed]">ncc</code>.
          </p>
        </header>

        <section id="quickstart" className="space-y-3">
          <h2 className="text-sm font-medium text-white">Quickstart</h2>
          <pre className="overflow-x-auto rounded-md border border-[#1f1f1f] bg-[#080808] p-4 font-mono text-xs leading-relaxed text-[#d8d8dc]">
            <HighlightCode
              lang="sh"
              code={`go build -o ncc.exe ./cmd/ncc
ncc compile ./my-app -o fast_build
ncc start fast_build -p 3000`}
            />
          </pre>
        </section>

        <section id="cli" className="space-y-3">
          <h2 className="text-sm font-medium text-white">CLI</h2>
          <div className="overflow-x-auto border-y border-[#1c1c1c]">
            <table className="w-full text-left text-xs">
              <tbody className="divide-y divide-[#1c1c1c]">
                <tr>
                  <td className="py-3 pr-4 font-mono text-white">ncc compile [dir]</td>
                  <td className="py-3 pr-4 font-mono text-[#6b8eff]">-o, --out &lt;dir&gt;</td>
                  <td className="py-3 text-[#888]">Emit Vercel Build Output API v3.</td>
                </tr>
                <tr>
                  <td className="py-3 pr-4 font-mono text-white">ncc start [dir]</td>
                  <td className="py-3 pr-4 font-mono text-[#6b8eff]">-p, --port &lt;n&gt;</td>
                  <td className="py-3 text-[#888]">Serve static output + persistent Node.js worker.</td>
                </tr>
                <tr>
                  <td className="py-3 pr-4 font-mono text-white">ncc dev [dir] [port]</td>
                  <td className="py-3 pr-4 font-mono text-[#666]">3000</td>
                  <td className="py-3 text-[#888]">Watch, rebuild, SSE live reload.</td>
                </tr>
                <tr>
                  <td className="py-3 pr-4 font-mono text-white">ncc version</td>
                  <td className="py-3 pr-4 font-mono text-[#666]">-v, --version</td>
                  <td className="py-3 text-[#888]">Print version.</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <section id="state-tree" className="space-y-3">
          <h2 className="text-sm font-medium text-white">Flat State Tree ($T)</h2>
          <div className="divide-y divide-[#1c1c1c] border-y border-[#1c1c1c]">
            {PRIMITIVES.map(([fn, desc]) => (
              <div key={fn} className="flex flex-col gap-1 py-2.5 text-xs sm:flex-row sm:gap-6">
                <code className="w-40 shrink-0 font-mono text-[#6b8eff]">{fn}</code>
                <span className="text-[#888]">{desc}</span>
              </div>
            ))}
          </div>
        </section>

        <section id="boundary" className="space-y-2">
          <h2 className="text-sm font-medium text-white">AOT vs. Compat boundary</h2>
          <p className="text-xs leading-relaxed text-[#888]">
            Pure components are tagged <code className="font-mono text-[#ccc]">__nnNative = true</code> and run
            directly on <code className="font-mono text-[#ccc]">$T</code>. Components using custom hooks,{" "}
            <code className="font-mono text-[#ccc]">useContext</code>,{" "}
            <code className="font-mono text-[#ccc]">use(promise)</code>, early returns, or pre-compiled npm
            packages run through <code className="font-mono text-[#ccc]">@native-next/react-compat</code> with
            in-place DOM reconciliation.
          </p>
        </section>

        <section id="deploy" className="space-y-3">
          <h2 className="text-sm font-medium text-white">Deploy</h2>
          <pre className="overflow-x-auto rounded-md border border-[#1f1f1f] bg-[#080808] p-4 font-mono text-xs text-[#d8d8dc]">
            <HighlightCode
              lang="sh"
              code={`ncc compile -o .vercel/output\nvercel deploy --prebuilt`}
            />
          </pre>
        </section>
      </div>
    </div>
  );
}
