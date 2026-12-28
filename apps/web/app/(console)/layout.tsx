import { CopyFallback } from "@/components/docs/copy-fallback";
import { RootProvider } from "fumadocs-ui/provider/next";
import type { Viewport } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import type { ReactNode } from "react";

import SearchDialog from "@/components/lazy-search-dialog";

import "./globals.css";
import "./design.css";

const geist = Geist({
  subsets: ["latin"],
  variable: "--font-geist",
});
const geistMono = Geist_Mono({
  subsets: ["latin"],
  variable: "--font-geist-mono",
});

export { metadata } from "@/lib/metadata";

export const viewport: Viewport = {
  colorScheme: "light",
  themeColor: "#fbfaf8",
};

/** The dashboard and sign-in pages. The website and docs have a root layout of their own. */
export default function ConsoleLayout({ children }: { children: ReactNode }) {
  return (
    <html
      lang="en"
      suppressHydrationWarning
      className={`light ${geist.variable} ${geistMono.variable} font-sans antialiased`}
    >
      <body className="flex min-h-svh flex-col">
        <RootProvider
          search={{ SearchDialog }}
          theme={{ forcedTheme: "light" }}
        >
          {children}
        </RootProvider>
        <CopyFallback />
      </body>
    </html>
  );
}
