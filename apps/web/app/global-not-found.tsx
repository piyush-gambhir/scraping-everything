import type { Metadata, Viewport } from "next";

import { NotFoundPage } from "@/components/not-found-page";
import { WebsiteDocument } from "@/components/website-document";
import { metadata as shared } from "@/lib/metadata";
import { themeColor } from "@/lib/theme-color";

export const metadata: Metadata = {
  ...shared,
  title: "Page not found | scraping-everything",
};

export const viewport: Viewport = {
  colorScheme: "dark",
  themeColor: themeColor.dark,
};

export default function GlobalNotFound() {
  return (
    <WebsiteDocument>
      <NotFoundPage />
    </WebsiteDocument>
  );
}
