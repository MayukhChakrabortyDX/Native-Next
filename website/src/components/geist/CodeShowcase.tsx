"use client";

import { useState } from "react";
import { HighlightCode } from "./HighlightCode";

const SOURCE_CODE = `import { useState, useEffect } from "react";

export function Counter({ step = 1 }: { step?: number }) {
  const [count, setCount] = useState(0);

  useEffect(() => {
    document.title = String(count);
  }, [count]);

  return (
    <button onClick={() => setCount((c) => c + step)}>
      Count: {count}
    </button>
  );
}`;

const COMPILED_CODE = `import { $q, $qp } from "@native-next/runtime";

const _tmpl$0 = () => {
  const t = document.createElement("template");
  t.innerHTML = "<button></button>";
  return t.content.firstChild!.cloneNode(true);
};

export function Counter($p: Record<string, any> = {}, $h?: Element | null) {
  let _d = 0, _es = 0, count = 0, count_n = 0;
  const setCount = (v: any) => {
    count_n = typeof v === "function" ? v(count_n) : v;
    if (!_d) $q(_fl);
    _d |= 1;
  };
  const _el$1: any = $h instanceof Node ? $h : _tmpl$0();
  _el$1.textContent = \`Count: \${count}\`;
  _el$1.$$click = () => setCount((c: number) => c + ($p.step ?? 1));
  _el$1.__nnLeaf = 1;

  const _ef$0 = () => { document.title = String(count); };
  const _fls = () => { if (_d < 0 || !_es) return; _es = 0; _ef$0(); };
  const _fl = () => {
    if (_d <= 0) return; _d = 0;
    if (Object.is(count, count_n)) return;
    count = count_n;
    _el$1.textContent = \`Count: \${count}\`;
    if (!_es) $qp(_fls); _es |= 1;
  };
  _el$1.__nnDispose = () => { _d = -1; };
  $qp(_ef$0);
  return _el$1;
}
(Counter as any).__nnNative = true;`;

export function CodeShowcase() {
  const [tab, setTab] = useState<"source" | "compiled">("compiled");

  return (
    <div className="bliss-code-window">
      <div className="flex items-center justify-between border-b border-[#27272a] bg-[#111113] px-4 py-3">
        <div className="flex items-center gap-3">
          <div className="flex items-center gap-1.5" aria-hidden="true">
            <span className="h-2.5 w-2.5 rounded-full bg-[#f87171]" />
            <span className="h-2.5 w-2.5 rounded-full bg-[#fbbf24]" />
            <span className="h-2.5 w-2.5 rounded-full bg-[#34d399]" />
          </div>
          <span className="font-mono text-xs text-[#a1a1aa]">
            {tab === "source" ? "Counter.tsx" : "Counter.compiled.ts"}
          </span>
        </div>
        <div className="flex items-center gap-1.5 rounded-full border border-[#27272a] bg-[#09090b] p-0.5 text-xs">
          <button
            type="button"
            onClick={() => setTab("source")}
            className={`rounded-full px-3 py-1 font-medium transition-colors ${
              tab === "source"
                ? "bg-[#27272a] text-[#fafafa]"
                : "text-[#a1a1aa] hover:text-[#fafafa]"
            }`}
          >
            Input
          </button>
          <button
            type="button"
            onClick={() => setTab("compiled")}
            className={`rounded-full px-3 py-1 font-medium transition-colors ${
              tab === "compiled"
                ? "bg-[#8b5cf6]/25 text-[#c4b5fd]"
                : "text-[#a1a1aa] hover:text-[#fafafa]"
            }`}
          >
            Output (Bitmask AOT)
          </button>
        </div>
      </div>

      <pre className="overflow-x-auto p-6 font-mono text-[12.5px] leading-[1.75] text-[#e4e4e7]">
        <HighlightCode code={tab === "source" ? SOURCE_CODE : COMPILED_CODE} lang="ts" />
      </pre>
    </div>
  );
}
