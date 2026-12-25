const repository = "https://github.com/piyush-gambhir/scraping-everything";

export const site = {
  url: process.env.NEXT_PUBLIC_APP_URL ?? "http://localhost:3000",
  name: "scraping-everything",
  repository,
  footnote: "LLM web scraping that you run yourself. In development.",
  action: { label: "Build a request", href: "/scraping" },
  nav: [
    { label: "How it works", href: "/#how-it-works" },
    { label: "Batches", href: "/#batches" },
    { label: "Providers", href: "/#providers" },
    { label: "Docs", href: "/docs" },
  ],
  footer: [
    { label: "Dashboard", href: "/scraping" },
    { label: "Quickstart", href: "/docs/quickstart" },
    { label: "API reference", href: "/docs/api-reference" },
    { label: "Self-hosting", href: "/docs/self-hosting" },
    { label: "GitHub", href: repository },
  ],
};
