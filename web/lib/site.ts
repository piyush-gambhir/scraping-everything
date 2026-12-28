import type { SearchLink } from "fumadocs-ui/contexts/search";

const repository = "https://github.com/piyush-gambhir/scraping-everything";

export const site = {
  url: process.env.NEXT_PUBLIC_APP_URL ?? "http://localhost:3000",
  name: "scraping-everything",
  title: "Scraping Everything",
  repository,
  accent: "oklch(0.76 0.14 162)",
  /** The one bright colour that plays against the accent. It must carry dark text. */
  highlight: "oklch(0.93 0.19 116)",
  footnote: "LLM web scraping that you run yourself. In development.",
  action: { label: "Build a request", href: "/scraping" },
  footer: [
    { label: "Dashboard", href: "/scraping" },
    { label: "Quickstart", href: "/docs/quickstart" },
    { label: "API reference", href: "/docs/api-reference" },
    { label: "Self-hosting", href: "/docs/self-hosting" },
    { label: "GitHub", href: repository },
  ],
  /** What the search box offers before anything is typed. */
  quickLinks: [
    ["Build a request", "/scraping"],
    ["Quickstart", "/docs/quickstart"],
    ["Batch jobs", "/docs/batch-jobs"],
    ["API reference", "/docs/api-reference"],
    ["Model providers", "/docs/providers"],
    ["Self-hosting", "/docs/self-hosting"],
  ] as SearchLink[],
};
