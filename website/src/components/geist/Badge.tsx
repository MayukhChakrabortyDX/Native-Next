import type { ReactNode } from "react";

type BadgeVariant = "default" | "success" | "warning" | "error" | "blue" | "orange";

const STYLES: Record<BadgeVariant, string> = {
  default: "bg-[#f4f4f5] text-[#52525b] border-[#e4e4e7]",
  success: "bg-[#10b981]/10 text-[#047857] border-[#10b981]/25",
  warning: "bg-[#f59e0b]/10 text-[#b45309] border-[#f59e0b]/25",
  error: "bg-[#f43f5e]/10 text-[#e11d48] border-[#f43f5e]/25",
  blue: "bg-[#8b5cf6]/10 text-[#7c3aed] border-[#8b5cf6]/25",
  orange: "bg-[#f59e0b]/10 text-[#b45309] border-[#f59e0b]/25",
};

export function Badge({
  children,
  variant = "default",
  className = "",
}: {
  children: ReactNode;
  variant?: BadgeVariant;
  className?: string;
}) {
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-mono text-[11px] font-medium tracking-tight ${STYLES[variant]} ${className}`}
    >
      {children}
    </span>
  );
}
