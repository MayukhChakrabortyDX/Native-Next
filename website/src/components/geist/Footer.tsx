import Link from "next/link";

export function Footer() {
  return (
    <footer className="border-t border-[#1c1c1c]">
      <div className="mx-auto flex max-w-4xl items-center justify-between px-6 py-8 text-xs text-[#666]">
        <div className="flex items-center gap-2">
          <img
            src="/icon.png"
            alt="Native Next logo"
            width={16}
            height={16}
            className="h-4 w-4 rounded-[4px] object-contain"
          />
          <span className="font-mono">ncc v0.1.0 · React 19 / Next.js 16</span>
          <span className="text-[#444]">·</span>
          <span className="text-[#888]">by Bliss</span>
        </div>
        <div className="flex items-center gap-5">
          <Link href="/docs" className="hover:text-[#ededed]">
            Docs
          </Link>
          <Link href="/support" className="hover:text-[#ededed]">
            Support
          </Link>
        </div>
      </div>
    </footer>
  );
}
