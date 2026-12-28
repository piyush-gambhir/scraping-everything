import "@fontsource-variable/instrument-sans";
import "@fontsource-variable/jetbrains-mono";
import type { CSSProperties, ReactNode } from "react";

import { CopyFallback } from "@/components/docs/copy-fallback";
import { site } from "@/lib/site";

import "@/app/(website)/website.css";

/** The HTML shell of the website and docs. The 404 page needs it too, and has no layout. */
export function WebsiteDocument({ children }: { children: ReactNode }) {
  return (
    <html
      lang="en"
      // Every page arrives dark. Only the docs may switch, before the first paint.
      className="dark"
      style={
        {
          "--site-accent": site.accent,
          "--site-highlight": site.highlight,
        } as CSSProperties
      }
      suppressHydrationWarning
    >
      <body className="flex min-h-screen flex-col">
        {children}
        <CopyFallback />
      </body>
    </html>
  );
}
