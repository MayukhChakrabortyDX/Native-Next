import type { Metadata } from "next";
import Link from "next/link";
import "./globals.css";

export const metadata: Metadata = {
  title: "Native Next 2027 — Pulse Dashboard",
  description: "Real Next.js 16.5.3 App Router app compiled by ncc to zero-runtime primitives",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        <div className="shell">
          <header className="topbar">
            <div className="topbar-inner">
              <span className="brand">Pulse Dashboard</span>
              <nav className="nav">
                <Link href="/">Dashboard</Link>
                <Link href="/about">Architecture</Link>
                <Link href="/blog/native-next-2027">Release Notes</Link>
              </nav>
            </div>
          </header>
          <main className="main">{children}</main>
          <footer className="footer">
            Built with Next.js 16.5.3 App Router — Compiled side-by-side with Next.js and ncc
          </footer>
        </div>
      </body>
    </html>
  );
}
