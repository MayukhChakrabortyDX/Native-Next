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

const COMPILED_CODE = `import { $d, $e, $f, $g, $s, $w } from "@native-next/runtime";

const _tmpl$0 = document.createElement("template");
_tmpl$0.innerHTML = "<button></button>";

export function Counter($p: Record<string, any> = {}, $h?: Element | null) {
  const $ = $f();
  $.v[0] = 0;
  const setCount = (_n: any) => $s($, 0, _n);

  const _el$1: any = $h instanceof Node ? $h : _tmpl$0.content.firstChild!.cloneNode(true);
  _el$1.__nnDispose = () => $d($);
  $w($, () => { _el$1.textContent = \`Count: \${$g($, 0) ?? ""}\`; });
  _el$1.$$click = () => setCount((c: number) => c + ($p.step ?? 1));

  queueMicrotask(() => {
    if (!$._disposed) {
      $e($, [0], () => {
        document.title = String($g($, 0));
      });
    }
  });
  return _el$1;
}
(Counter as any).__nnNative = true;`;

export function CodeShowcase() {
  const [tab, setTab] = useState<"source" | "compiled">("compiled");

  return (
    <div className="overflow-hidden rounded-md border border-[#1f1f1f] bg-[#080808]">
      <div className="flex items-center justify-between border-b border-[#1f1f1f] px-4 py-2">
        <span className="font-mono text-xs text-[#888]">
          {tab === "source" ? "Counter.tsx" : "Counter.compiled.ts"}
        </span>
        <div className="flex items-center gap-4 text-xs">
          <button
            type="button"
            onClick={() => setTab("source")}
            className={tab === "source" ? "text-white font-medium" : "text-[#666] hover:text-[#aaa]"}
          >
            Input
          </button>
          <button
            type="button"
            onClick={() => setTab("compiled")}
            className={tab === "compiled" ? "text-[#6b8eff] font-medium" : "text-[#666] hover:text-[#aaa]"}
          >
            Output ($T)
          </button>
        </div>
      </div>

      <pre className="overflow-x-auto p-5 font-mono text-[12.5px] leading-relaxed text-[#d8d8dc]">
        <HighlightCode code={tab === "source" ? SOURCE_CODE : COMPILED_CODE} lang="ts" />
      </pre>
    </div>
  );
}
