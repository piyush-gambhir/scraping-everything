"use client";

import { useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";

type CmdItem = { label: string; href: string };

const ITEMS: CmdItem[] = [
  { label: "Scraping", href: "/scraping" },
  { label: "Schemas", href: "/schemas" },
  { label: "Providers", href: "/providers" },
  { label: "Jobs", href: "/jobs" },
  { label: "Batches", href: "/batches" },
  { label: "Webhooks", href: "/webhooks" },
  { label: "Status", href: "/status" },
  { label: "Billing", href: "/billing" },
  { label: "Audit Log", href: "/audit" },
  { label: "Docs", href: "/docs" },
  { label: "Settings", href: "/settings" },
  { label: "Login", href: "/login" },
  { label: "Sign Up", href: "/signup" },
];

export function CommandK() {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const router = useRouter();

  useEffect(() => {
    function onKeydown(e: KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setOpen((v) => !v);
      }
      if (e.key === "Escape") setOpen(false);
    }
    window.addEventListener("keydown", onKeydown);
    return () => window.removeEventListener("keydown", onKeydown);
  }, []);

  const results = useMemo(() => {
    const q = query.toLowerCase().trim();
    if (!q) return ITEMS;
    return ITEMS.filter((i) => i.label.toLowerCase().includes(q));
  }, [query]);

  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50" onClick={() => setOpen(false)}>
      <div className="absolute inset-0 bg-black/50" />
      <div
        className="absolute left-1/2 top-[15%] w-[90vw] max-w-xl -translate-x-1/2 rounded-xl border border-neutral-800 bg-neutral-950 p-4 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <input
          autoFocus
          placeholder="Search pages…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="mb-3 w-full rounded-md border border-neutral-800 bg-neutral-900 px-3 py-2 text-sm text-white outline-none placeholder:text-neutral-500 focus-visible:border-ring focus-visible:ring-ring/50 focus-visible:ring-[3px]"
        />
        <ul className="max-h-64 overflow-auto text-sm">
          {results.map((i) => (
            <li key={i.href}>
              <button
                type="button"
                className="w-full text-left rounded-md px-3 py-2 text-neutral-300 hover:text-white hover:bg-neutral-900"
                onClick={() => {
                  setOpen(false);
                  router.push(i.href);
                }}
              >
                {i.label}
              </button>
            </li>
          ))}
        </ul>
        <div className="mt-3 text-[10px] text-neutral-500">
          Press Esc to close • Cmd/Ctrl+K to toggle
        </div>
      </div>
    </div>
  );
}
