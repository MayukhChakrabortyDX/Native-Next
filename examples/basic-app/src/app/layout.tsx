import type { Metadata } from "next";
import Link from "next/link";
import "./globals.css";

export const metadata: Metadata = {
  title: "Native Next 2027 — Basic App",
  description: "Next.js 16 App Router compiled to framework-less primitives",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="shell">
      <nav className="nav">
        <Link href="/">Home</Link>
        <Link href="/about">About</Link>
        <Link href="/blog/hello-2027">Blog</Link>
      </nav>
      <main className="main">{children}</main>
    </div>
  );
}
