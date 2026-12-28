import {
  BookOpen,
  Boxes,
  Braces,
  FileJson,
  ListChecks,
  Server,
  Settings,
  SlidersHorizontal,
  Webhook,
  Zap,
} from "lucide-react";
import type { Viewport } from "next";
import type { ReactNode } from "react";
import { DocsLayout } from "fumadocs-ui/layouts/docs";
import { source } from "@/lib/source";
import { DocsProvider } from "@/components/provider";
import { baseOptions } from "@/lib/layout.shared";
import { themeColor } from "@/lib/theme-color";

export const viewport: Viewport = {
  colorScheme: "light dark",
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: themeColor.light },
    { media: "(prefers-color-scheme: dark)", color: themeColor.dark },
  ],
};

const pageIcons = new Map([
  ["api-reference", Braces],
  ["batch-jobs", ListChecks],
  ["configuration", Settings],
  ["index", BookOpen],
  ["page-options", SlidersHorizontal],
  ["providers", Boxes],
  ["quickstart", Zap],
  ["schemas", FileJson],
  ["self-hosting", Server],
  ["webhooks", Webhook],
]);
export default function Layout({ children }: { children: ReactNode }) {
  const tree = source.getPageTree();
  const childrenWithIcons = tree.children.map((item) => {
    if (item.type !== "page" || item.icon) return item;
    const slug = item.url.split("/").filter(Boolean).at(-1);
    const Icon = pageIcons.get(slug === "docs" ? "index" : (slug ?? ""));
    return Icon
      ? {
          ...item,
          icon: <Icon aria-hidden="true" className="size-4 shrink-0" />,
        }
      : item;
  });
  return (
    <DocsProvider>
      <DocsLayout
        tree={{ ...tree, children: childrenWithIcons }}
        {...baseOptions()}
      >
        {children}
      </DocsLayout>
    </DocsProvider>
  );
}
