import type { Metadata } from "next";
import { SupportMatrix } from "@/components/geist/SupportMatrix";

export const metadata: Metadata = {
  title: "Support — Native Next",
  description: "What is supported natively, via the compat layer, and what is out of scope.",
};

export default function SupportPage() {
  return (
    <div className="mx-auto max-w-5xl px-6 py-16">
      <header className="mb-10 max-w-2xl">
        <span className="bliss-eyebrow bliss-eyebrow--blue mb-3">Compatibility</span>
        <h1 className="text-3xl font-semibold tracking-[-0.04em] text-[#09090b] sm:text-4xl">
          Support matrix
        </h1>
        <p className="mt-3 text-[15px] leading-relaxed text-[#71717a]">
          React 19 and Next.js 16 App Router only. Behavioral parity using native browser and HTTP primitives.
        </p>
      </header>

      <SupportMatrix />

      <section className="bliss-card mt-12 p-6">
        <h2 className="mb-3 text-base font-semibold tracking-[-0.02em] text-[#09090b]">Out of scope</h2>
        <ul className="space-y-2 text-xs text-[#52525b]">
          <li>
            • Legacy Pages Router (<code className="font-mono text-[#09090b]">pages/</code>,{" "}
            <code className="font-mono text-[#09090b]">getServerSideProps</code>).
          </li>
          <li>
            • React ≤18 deprecated APIs (<code className="font-mono text-[#09090b]">findDOMNode</code>,{" "}
            <code className="font-mono text-[#09090b]">UNSAFE_*</code>,{" "}
            <code className="font-mono text-[#09090b]">ReactDOM.render</code>,{" "}
            <code className="font-mono text-[#09090b]">prop-types</code>).
          </li>
          <li>• Private React Fiber dispatcher internals.</li>
          <li>
            • Deep silent <code className="font-mono text-[#09090b]">Proxy</code> reactivity over arbitrary objects.
          </li>
        </ul>
      </section>
    </div>
  );
}
