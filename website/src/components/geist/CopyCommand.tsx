"use client";

import { useState } from "react";
import { Check, Copy, Terminal } from "lucide-react";

export function CopyCommand({ command }: { command: string }) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(command);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      // ignore clipboard errors in restricted contexts
    }
  };

  return (
    <button
      type="button"
      onClick={handleCopy}
      className="group inline-flex h-10 items-center gap-3 rounded-md border border-[#2e2e2e] bg-[#0a0a0a] px-4 font-mono text-xs text-[#ededed] transition-colors hover:border-[#555]"
      aria-label={`Copy command ${command}`}
    >
      <Terminal className="h-3.5 w-3.5 text-[#888]" />
      <span className="text-[#888]">$</span>
      <span>{command}</span>
      {copied ? (
        <Check className="ml-1 h-3.5 w-3.5 text-[#50e3c2]" />
      ) : (
        <Copy className="ml-1 h-3.5 w-3.5 text-[#666] transition-colors group-hover:text-white" />
      )}
    </button>
  );
}
