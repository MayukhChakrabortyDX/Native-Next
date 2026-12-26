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
  { category: "React 19", feature: "useEffect / useLayoutEffect / useInsertionEffect", status: "supported", notes: "Bitmask-coalesced passive, global Phase 2.5 layout ($ql), and pre-DOM-mutation phases." },
  { category: "React 19", feature: "useMemo / useCallback / useEffectEvent", status: "supported", notes: "Phase 1.5 cached bitMemo, 0-bit static fast paths, live non-reactive event reads." },
  { category: "React 19", feature: "useContext / useRef / useImperativeHandle", status: "supported", notes: "Direct cell subscriptions ($cx), React 19 ref-as-prop & callback ref cleanups ($ref)." },
  { category: "React 19", feature: "useTransition / useDeferredValue / useOptimistic", status: "supported", notes: "Async ref-counted transitions ($trEnter/$trExit), 2-arg initialValue, auto-revert." },
  { category: "React 19", feature: "useActionState / useFormStatus / useId / useDebugValue", status: "supported", notes: "FIFO form action queues, shared $formCtx, monotonic $id(), 0-byte stripped debug." },
  { category: "React 19", feature: "Custom Hooks, Early Returns & use(Context)", status: "supported", notes: "4-pass hygienic custom hook inlining, emitRootConditional, AST-proven use(Context)." },
  { category: "React 19", feature: "Head Hoisting, Preloading & Custom Elements", status: "supported", notes: "Ref-counted <head> hoisting, 6 preload APIs, direct custom element properties/events." },
  { category: "React 19", feature: "<Activity>, <ViewTransition>, <Profiler>, cache()", status: "compat", notes: "React 19.1/19.2 state/DOM preservation, AsyncLocalStorage cache(), ViewTransition." },
  { category: "React 19", feature: "Suspense + use(Promise) + ErrorBoundary", status: "compat", notes: "Streamed RSC promises, async ErrorBoundary bubbling, complete Class lifecycles." },
  { category: "React 19", feature: "Radix UI, @atomity/ui, motion, createPortal", status: "compat", notes: "__nnCompatCall bridge + 4-phase in-place morphing & reusable portals." },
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
  { category: "Next.js 16", feature: "--rt flag on nat start", status: "supported", notes: "Select server runtime: node (default), bun, or deno." },

  { category: "Build", feature: "Vercel Build Output API v3", status: "supported", notes: "static/, functions/, config.json." },
  { category: "Build", feature: "Whole-program chunk linker (LTO)", status: "supported", notes: "Route-reachability micro-chunk coalescing + modulepreload hints." },
  { category: "Build", feature: "Strict tsgo verification", status: "supported", notes: "Fails on TS2304 / TS2349 / TS2451." },
  { category: "Build", feature: "Official parsers only", status: "supported", notes: "tsgo, esbuild, tdewolff/css, jsonc, godotenv." },
];

const STATUS_LABEL: Record<Status, { text: string; cls: string }> = {
  supported: { text: "Native", cls: "bg-[#10b981]/10 text-[#047857]" },
  compat: { text: "Compat", cls: "bg-[#f59e0b]/12 text-[#b45309]" },
  unsupported: { text: "No", cls: "bg-[#f43f5e]/10 text-[#e11d48]" },
};

export function SupportMatrix() {
  const [category, setCategory] = useState<"All" | SupportRow["category"]>("All");

  const filtered = category === "All" ? ROWS : ROWS.filter((r) => r.category === category);

  return (
    <div className="space-y-5">
      <div className="inline-flex flex-wrap items-center gap-1.5 rounded-full border border-[#e4e4e7] bg-white p-1 text-xs shadow-[0_1px_2px_rgba(0,0,0,0.04)]">
        {(["All", "React 19", "Next.js 16", "Build"] as const).map((cat) => (
          <button
            key={cat}
            type="button"
            onClick={() => setCategory(cat)}
            className={`rounded-full px-3.5 py-1.5 font-medium transition-colors ${
              category === cat
                ? "bg-[#09090b] text-[#fafafa]"
                : "text-[#71717a] hover:text-[#09090b]"
            }`}
          >
            {cat}
          </button>
        ))}
      </div>

      <div className="overflow-x-auto rounded-2xl border border-[#e4e4e7] bg-white shadow-[0_1px_3px_rgba(0,0,0,0.03)]">
        <table className="w-full text-left text-[13px]">
          <thead>
            <tr className="border-b border-[#e4e4e7] bg-[#f4f4f5] font-mono text-[11px] uppercase tracking-[0.09em] text-[#09090b]">
              <th className="px-4 py-3 font-semibold">Feature</th>
              <th className="px-4 py-3 font-semibold">Area</th>
              <th className="px-4 py-3 font-semibold">Support</th>
              <th className="px-4 py-3 font-semibold">Notes</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#f0f0f1]">
            {filtered.map((row) => {
              const s = STATUS_LABEL[row.status];
              return (
                <tr key={`${row.category}-${row.feature}`} className="transition-colors hover:bg-[#09090b]/[0.015]">
                  <td className="px-4 py-3 font-medium text-[#09090b]">{row.feature}</td>
                  <td className="px-4 py-3 font-mono text-xs text-[#71717a]">{row.category}</td>
                  <td className="px-4 py-3">
                    <span className={`inline-flex rounded-full px-2.5 py-0.5 font-mono text-[11px] font-medium ${s.cls}`}>
                      {s.text}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-xs text-[#52525b]">{row.notes}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
