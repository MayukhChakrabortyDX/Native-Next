"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const NAV_LINKS = [
  { href: "/docs", label: "Docs" },
  { href: "/benchmarks", label: "Benchmarks" },
  { href: "/support", label: "Support" },
];

export function Navbar() {
  const pathname = usePathname();

  return (
    <header className="sticky top-0 z-50 border-b border-[#1c1c1c] bg-black/90 backdrop-blur-sm">
      <div className="mx-auto flex h-14 max-w-4xl items-center justify-between px-6">
        <Link href="/" className="flex items-center gap-2.5 text-sm font-medium tracking-tight text-white">
          <img
            src="/icon.png"
            alt="Native Next logo"
            width={22}
            height={22}
            className="h-[22px] w-[22px] rounded-[5px] object-contain"
          />
          <span>Native Next</span>
          <span className="font-mono text-xs font-normal text-[#666]">ncc</span>
        </Link>

        <nav className="flex items-center gap-6" aria-label="Primary">
          {NAV_LINKS.map((item) => {
            const active = pathname.startsWith(item.href);
            return (
              <Link
                key={item.href}
                href={item.href}
                className={`text-sm transition-colors ${
                  active ? "text-[#6b8eff]" : "text-[#888] hover:text-white"
                }`}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>
      </div>
    </header>
  );
}
