"use client";

import { useState } from "react";

type Status = "supported" | "compat" | "unsupported";

export interface SupportRow {
  category: "React 19" | "Next.js 16" | "Build";
  feature: string;
  status: Status;
  notes: string;
}

const ROWS: SupportRow[] = [
  { category: "React 19", feature: "useState / lazy initializer", status: "supported", notes: "AOT numeric slot $.v[i]." },
  { category: "React 19", feature: "useEffect / explicit deps", status: "supported", notes: "AOT $e($, [...]) with sync cleanup." },
  { category: "React 19", feature: "Arrow & const components", status: "supported", notes: "Lowered to hoisted <template>." },
  { category: "React 19", feature: "Static .map() unrolling", status: "supported", notes: "Inlined into <template> HTML at build time." },
  { category: "React 19", feature: "Suspense + use(promise)", status: "compat", notes: "Streamed RSC promises via window.__nn.resolve." },
  { category: "React 19", feature: "Context, createPortal, useId", status: "compat", notes: "Per-owner WeakMap subs, reusable portals, stable IDs." },
  { category: "React 19", feature: "Radix UI, @atomity/ui, motion", status: "compat", notes: "__nnCompatCall bridge + 4-phase reconciliation." },
  { category: "React 19", feature: "Class Component & ErrorBoundary", status: "compat", notes: "Lifecycle methods, static contextType, setState, getDerivedStateFromError." },
  { category: "React 19", feature: "useFormStatus & useTransition", status: "compat", notes: "Pending state tracking." },
  { category: "React 19", feature: "React ≤18 deprecated APIs", status: "unsupported", notes: "Excluded by strict version lock." },
  { category: "React 19", feature: "Private Fiber internals", status: "unsupported", notes: "No Fiber reconciler." },

  { category: "Next.js 16", feature: "App Router conventions", status: "supported", notes: "page, layout, template, loading, error, not-found, forbidden, unauthorized." },
  { category: "Next.js 16", feature: "RSC / Client island splitting", status: "supported", notes: "Server code stays in functions/_rsc/*." },
  { category: "Next.js 16", feature: "Route handlers (api/**/route.ts)", status: "supported", notes: "Specificity-sorted with async ctx.params." },
  { category: "Next.js 16", feature: "proxy.ts / middleware.ts", status: "supported", notes: "config.matcher, cookie mutations, header overrides." },
  { category: "Next.js 16", feature: "Parallel (@slot) & intercepting", status: "supported", notes: "default.tsx fallback; (.) / (..) / (...) soft nav." },
  { category: "Next.js 16", feature: "cookies() & headers()", status: "supported", notes: "AsyncLocalStorage + multi-value Set-Cookie." },
  { category: "Next.js 16", feature: "Streaming & SSE", status: "supported", notes: "Unbuffered ReadableStream via Node / Bun / Deno worker." },
  { category: "Next.js 16", feature: "\"use cache\", cacheLife, cacheTag", status: "supported", notes: "TTL profiles + revalidateTag / updateTag." },
  { category: "Next.js 16", feature: "generateMetadata / StaticParams", status: "supported", notes: "Dynamic head tags & static param prerender." },
  { category: "Next.js 16", feature: "next/font/local & static images", status: "supported", notes: "esbuild file loader, hashing, preloads." },
  { category: "Next.js 16", feature: "Pages Router (pages/)", status: "unsupported", notes: "App Router only." },
  { category: "Next.js 16", feature: "--rt flag on ncc start", status: "supported", notes: "Select server runtime: node (default), bun, or deno." },

  { category: "Build", feature: "Vercel Build Output API v3", status: "supported", notes: "static/, functions/, config.json." },
  { category: "Build", feature: "Whole-program chunk linker (LTO)", status: "supported", notes: "Route-reachability micro-chunk coalescing + modulepreload hints." },
  { category: "Build", feature: "Strict tsgo verification", status: "supported", notes: "Fails on TS2304 / TS2349 / TS2451." },
  { category: "Build", feature: "Official parsers only", status: "supported", notes: "tsgo, esbuild, tdewolff/css, jsonc, godotenv." },
];

const STATUS_LABEL: Record<Status, { text: string; cls: string }> = {
  supported: { text: "Native", cls: "text-[#50e3c2]" },
  compat: { text: "Compat", cls: "text-[#f5a623]" },
  unsupported: { text: "No", cls: "text-[#ff6166]" },
};

export function SupportMatrix() {
  const [category, setCategory] = useState<"All" | SupportRow["category"]>("All");

  const filtered = category === "All" ? ROWS : ROWS.filter((r) => r.category === category);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-5 border-b border-[#1c1c1c] pb-2 text-xs">
        {(["All", "React 19", "Next.js 16", "Build"] as const).map((cat) => (
          <button
            key={cat}
            type="button"
            onClick={() => setCategory(cat)}
            className={`pb-2 -mb-[9px] border-b transition-colors ${
              category === cat
                ? "border-[#3b62e8] text-white font-medium"
                : "border-transparent text-[#666] hover:text-[#ccc]"
            }`}
          >
            {cat}
          </button>
        ))}
      </div>

      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs">
          <thead>
            <tr className="border-b border-[#1c1c1c] text-[#666]">
              <th className="py-2.5 pr-4 font-normal">Feature</th>
              <th className="py-2.5 pr-4 font-normal">Area</th>
              <th className="py-2.5 pr-4 font-normal">Support</th>
              <th className="py-2.5 font-normal">Notes</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#141414]">
            {filtered.map((row) => {
              const s = STATUS_LABEL[row.status];
              return (
                <tr key={`${row.category}-${row.feature}`}>
                  <td className="py-2.5 pr-4 font-medium text-[#ededed]">{row.feature}</td>
                  <td className="py-2.5 pr-4 font-mono text-[#666]">{row.category}</td>
                  <td className={`py-2.5 pr-4 font-mono ${s.cls}`}>{s.text}</td>
                  <td className="py-2.5 text-[#888]">{row.notes}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
