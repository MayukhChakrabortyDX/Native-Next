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
      className="group inline-flex h-11 items-center gap-3 rounded-full border border-[#e4e4e7] bg-white px-4 font-mono text-xs text-[#09090b] shadow-[0_1px_2px_rgba(0,0,0,0.04)] transition-all hover:border-[#d4d4d8] hover:bg-[#f4f4f5]"
      aria-label={`Copy command ${command}`}
    >
      <Terminal className="h-3.5 w-3.5 text-[#71717a]" />
      <span className="text-[#a1a1aa]">$</span>
      <span>{command}</span>
      {copied ? (
        <Check className="ml-1 h-3.5 w-3.5 text-[#047857]" />
      ) : (
        <Copy className="ml-1 h-3.5 w-3.5 text-[#a1a1aa] transition-colors group-hover:text-[#09090b]" />
      )}
    </button>
  );
}
