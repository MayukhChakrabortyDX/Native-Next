import type { Metadata } from "next";
import { DM_Sans, JetBrains_Mono } from "next/font/google";
import { Navbar } from "@/components/geist/Navbar";
import { Footer } from "@/components/geist/Footer";
import { CustomScrollbar } from "@/components/geist/CustomScrollbar";
import "./globals.css";

const dmSans = DM_Sans({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-dm-sans",
});

const jetbrainsMono = JetBrains_Mono({
  subsets: ["latin"],
  weight: ["400", "500", "600"],
  variable: "--font-jetbrains-mono",
});

export const metadata: Metadata = {
  title: "Native Next — Compile Next.js to pure HTML, CSS & JS",
  description:
    "Author in Next.js 16 and React 19. Compile ahead-of-time to hoisted <template> elements, Bitmask AOT signals, and Vercel Build Output API v3 with zero Virtual DOM.",
  icons: {
    icon: "/icon.png",
    shortcut: "/icon.png",
    apple: "/icon.png",
  },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${dmSans.variable} ${jetbrainsMono.variable}`}>
      <body className="relative min-h-screen bg-[#fafafa] text-[#09090b] antialiased">
        <div className="bliss-site-ambient" aria-hidden="true">
          <div className="bliss-site-ambient__violet" />
          <div className="bliss-site-ambient__blue" />
          <div className="bliss-site-ambient__amber" />
        </div>
        <div className="relative z-10 flex min-h-screen flex-col">
          <Navbar />
          <main className="flex-1">{children}</main>
          <Footer />
        </div>
        <CustomScrollbar />
      </body>
    </html>
  );
}
