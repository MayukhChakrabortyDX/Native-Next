import Link from "next/link";

export const metadata = {
  title: "Native Next Stress App",
  description: "Full Next.js 16 App Router stress fixture",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        <nav>
          <Link href="/">Home</Link>
          <Link href="/pricing">Pricing</Link>
          <Link href="/docs/intro">Docs</Link>
        </nav>
        <main>{children}</main>
      </body>
    </html>
  );
}
