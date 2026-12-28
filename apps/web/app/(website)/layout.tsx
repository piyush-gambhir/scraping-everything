import type { Viewport } from "next";
import type { ReactNode } from "react";

import { WebsiteDocument } from "@/components/website-document";
import { themeColor } from "@/lib/theme-color";

export { metadata } from "@/lib/metadata";

export const viewport: Viewport = {
  colorScheme: "dark",
  themeColor: themeColor.dark,
};

export default function WebsiteLayout({ children }: { children: ReactNode }) {
  return <WebsiteDocument>{children}</WebsiteDocument>;
}
