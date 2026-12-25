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
  { category: "React 19", feature: "useState / useReducer / useSyncExternalStore", status: "supported", notes: "Zero-VDOM Bitmask AOT with Object.is revert bailouts & destructured per-field tracking." },
  { category: "React 19", feature: "useEffect / useLayoutEffect / useInsertionEffect", status: "supported", notes: "Bitmask-coalesced passive, sync pre-paint ($flSync), and pre-DOM-mutation phases." },
  { category: "React 19", feature: "useMemo / useCallback / useEffectEvent", status: "supported", notes: "Phase 1.5 cached bitMemo, 0-bit static fast paths, live non-reactive event reads." },
  { category: "React 19", feature: "useContext / useRef / useImperativeHandle", status: "supported", notes: "Direct cell subscriptions ($cx), React 19 ref-as-prop & callback ref cleanups ($ref)." },
  { category: "React 19", feature: "useTransition / useDeferredValue / useOptimistic", status: "supported", notes: "Async ref-counted transitions ($trEnter/$trExit), 2-arg initialValue, auto-revert." },
  { category: "React 19", feature: "useActionState / useFormStatus / useId / useDebugValue", status: "supported", notes: "FIFO form action queues, shared $formCtx, monotonic $id(), 0-byte stripped debug." },
  { category: "React 19", feature: "Arrow & const components + static .map()", status: "supported", notes: "Lowered to hoisted lazy <template> with keyed in-place reconciliation." },
  { category: "React 19", feature: "Suspense + use(Context | Promise)", status: "compat", notes: "Streamed RSC promises, conditional use(Context), and async ErrorBoundary propagation." },
  { category: "React 19", feature: "Radix UI, @atomity/ui, motion, createPortal", status: "compat", notes: "__nnCompatCall bridge + 4-phase in-place morphing & reusable portals." },
  { category: "React 19", feature: "Class Component & ErrorBoundary", status: "compat", notes: "Lifecycle methods, static contextType, setState, getDerivedStateFromError." },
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
