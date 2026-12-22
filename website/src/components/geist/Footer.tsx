import Link from "next/link";

const REPO_URL = "https://github.com/MayukhChakrabortyDX/Native-Next";
const DOWNLOAD_URL = `${REPO_URL}/releases/latest`;

export function Footer() {
  return (
    <footer className="border-t border-[#1c1c1c]">
      <div className="mx-auto flex max-w-4xl flex-wrap items-center justify-between gap-4 px-6 py-8 text-xs text-[#666]">
        <div className="flex items-center gap-2">
          <img
            src="/icon.png"
            alt="Native Next logo"
            width={16}
            height={16}
            className="h-4 w-4 rounded-[4px] object-contain"
          />
          <span className="font-mono">ncc · React 19 / Next.js 16</span>
          <span className="text-[#444]">·</span>
          <span className="text-[#888]">by Bliss</span>
        </div>
        <div className="flex items-center gap-5">
          <Link href="/docs" className="hover:text-[#ededed]">
            Docs
          </Link>
          <Link href="/benchmarks" className="hover:text-[#ededed]">
            Benchmarks
          </Link>
          <Link href="/support" className="hover:text-[#ededed]">
            Support
          </Link>
          <a href={DOWNLOAD_URL} target="_blank" rel="noreferrer" className="hover:text-[#ededed]">
            Releases
          </a>
          <a
            href={REPO_URL}
            target="_blank"
            rel="noreferrer"
            aria-label="GitHub repository"
            className="inline-flex items-center gap-1.5 hover:text-[#ededed]"
          >
            <svg viewBox="0 0 24 24" fill="currentColor" className="h-3.5 w-3.5" aria-hidden="true">
              <path
                fillRule="evenodd"
                clipRule="evenodd"
                d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"
              />
            </svg>
            <span>GitHub</span>
          </a>
        </div>
      </div>
    </footer>
  );
}
