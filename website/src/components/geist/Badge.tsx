import type { ReactNode } from "react";

type BadgeVariant = "default" | "success" | "warning" | "error" | "blue" | "orange";

const STYLES: Record<BadgeVariant, string> = {
  default: "bg-white/[0.04] text-[#a1a1a1] border-[#2e2e2e]",
  success: "bg-[#50e3c2]/10 text-[#50e3c2] border-[#50e3c2]/25",
  warning: "bg-[#f5a623]/10 text-[#f5a623] border-[#f5a623]/25",
  error: "bg-[#ee0000]/10 text-[#ff6166] border-[#ee0000]/25",
  blue: "bg-[#3b62e8]/10 text-[#6b8eff] border-[#3b62e8]/30",
  orange: "bg-[#ff5e1a]/10 text-[#ff7a3d] border-[#ff5e1a]/30",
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
      className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium tracking-tight ${STYLES[variant]} ${className}`}
    >
      {children}
    </span>
  );
}
