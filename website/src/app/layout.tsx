import type { Metadata } from "next";
import { DM_Sans } from "next/font/google";
import { GeistMono } from "geist/font/mono";
import { Navbar } from "@/components/geist/Navbar";
import { Footer } from "@/components/geist/Footer";
import { CustomScrollbar } from "@/components/geist/CustomScrollbar";
import "./globals.css";

const dmSans = DM_Sans({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-dm-sans",
});

export const metadata: Metadata = {
  title: "Native Next — Compile Next.js to pure HTML, CSS & JS",
  description:
    "Author in Next.js 16 and React 19. Compile ahead-of-time to hoisted <template> elements, a Flat State Tree ($T), and Vercel Build Output API v3 with zero Virtual DOM.",
  icons: {
    icon: "/icon.png",
    shortcut: "/icon.png",
    apple: "/icon.png",
  },
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${dmSans.variable} ${GeistMono.variable} dark`}>
      <body className="min-h-screen bg-black text-[#ededed] antialiased">
        <Navbar />
        <main>{children}</main>
        <Footer />
        <CustomScrollbar />
      </body>
    </html>
  );
}
