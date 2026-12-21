import type { Metadata } from "next";
import { SupportMatrix } from "@/components/geist/SupportMatrix";

export const metadata: Metadata = {
  title: "Support — Native Next",
  description: "What is supported natively, via the compat layer, and what is out of scope.",
};

export default function SupportPage() {
  return (
    <div className="mx-auto max-w-4xl px-6 py-16">
      <header className="mb-10 max-w-2xl">
        <h1 className="text-2xl font-semibold tracking-tight text-white">Support matrix</h1>
        <p className="mt-2 text-sm text-[#888]">
          React 19 and Next.js 16 App Router only. Behavioral parity using native browser and HTTP primitives.
        </p>
      </header>

      <SupportMatrix />

      <section className="mt-12 border-t border-[#1c1c1c] pt-8">
        <h2 className="mb-3 text-sm font-medium text-white">Out of scope</h2>
        <ul className="space-y-1.5 text-xs text-[#888]">
          <li>• Legacy Pages Router (<code className="font-mono text-[#ccc]">pages/</code>, <code className="font-mono text-[#ccc]">getServerSideProps</code>).</li>
          <li>• React ≤18 deprecated APIs (<code className="font-mono text-[#ccc]">findDOMNode</code>, <code className="font-mono text-[#ccc]">UNSAFE_*</code>, <code className="font-mono text-[#ccc]">ReactDOM.render</code>, <code className="font-mono text-[#ccc]">prop-types</code>).</li>
          <li>• Private React Fiber dispatcher internals.</li>
          <li>• Deep silent <code className="font-mono text-[#ccc]">Proxy</code> reactivity over arbitrary objects.</li>
        </ul>
      </section>
    </div>
  );
}
