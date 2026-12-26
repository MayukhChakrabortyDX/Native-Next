"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const REPO_URL = "https://github.com/MayukhChakrabortyDX/Native-Next";
const DOWNLOAD_URL = `${REPO_URL}/releases/latest`;

const NAV_LINKS = [
  { href: "/docs", label: "Docs" },
  { href: "/benchmarks", label: "Benchmarks" },
  { href: "/support", label: "Support" },
];

export function Navbar() {
  const pathname = usePathname();

  return (
    <header className="sticky top-0 z-50 border-b border-[#e4e4e7]/70 bg-[#fafafa]/75 backdrop-blur-md">
      <div className="mx-auto flex h-16 max-w-5xl items-center justify-between px-6">
        <Link
          href="/"
          className="flex items-center gap-2.5 text-[15px] font-semibold tracking-[-0.025em] text-[#09090b]"
        >
          <img
            src="/icon.png"
            alt="Native Next logo"
            width={26}
            height={26}
            className="h-[26px] w-[26px] rounded-[7px] object-contain"
          />
          <span>Native Next</span>
          <span className="rounded-full border border-[#e4e4e7] bg-white/80 px-2 py-0.5 font-mono text-[11px] font-medium text-[#71717a]">
            nat
          </span>
        </Link>

        <nav className="flex items-center gap-6" aria-label="Primary">
          {NAV_LINKS.map((item) => {
            const active = pathname.startsWith(item.href);
            return (
              <Link
                key={item.href}
                href={item.href}
                className={`text-[13.5px] transition-colors ${
                  active
                    ? "font-semibold text-[#09090b]"
                    : "font-medium text-[#71717a] hover:text-[#09090b]"
                }`}
              >
                {item.label}
              </Link>
            );
          })}

          <div className="h-4 w-px bg-[#e4e4e7]" aria-hidden="true" />

          <a
            href={REPO_URL}
            target="_blank"
            rel="noreferrer"
            aria-label="GitHub repository"
            title="View on GitHub"
            className="inline-flex h-8 w-8 items-center justify-center rounded-full text-[#71717a] transition-colors hover:bg-[#09090b]/5 hover:text-[#09090b]"
          >
            <svg viewBox="0 0 24 24" fill="currentColor" className="h-4 w-4" aria-hidden="true">
              <path
                fillRule="evenodd"
                clipRule="evenodd"
                d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"
              />
            </svg>
          </a>

          <a
            href={DOWNLOAD_URL}
            target="_blank"
            rel="noreferrer"
            className="inline-flex h-9 items-center gap-1.5 rounded-full bg-[#09090b] px-4 text-xs font-medium text-[#fafafa] transition-colors hover:bg-[#27272a]"
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-3.5 w-3.5" aria-hidden="true">
              <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
              <polyline points="7 10 12 15 17 10" />
              <line x1="12" y1="15" x2="12" y2="3" />
            </svg>
            <span>Download</span>
          </a>
        </nav>
      </div>
    </header>
  );
}
