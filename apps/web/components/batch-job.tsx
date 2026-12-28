"use client";

import { Check, RotateCcw } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { cn } from "@/lib/utils";

const TOTAL = 120;
const ROWS = [
  { path: "/seating/ash-counter-stool", at: 0, tokens: "1,284" },
  { path: "/seating/folding-chair", at: 24, tokens: "1,102" },
  { path: "/tables/oak-side-table", at: 48, tokens: "1,391" },
  { path: "/lighting/paper-pendant", at: 71, failed: "price: required" },
  { path: "/storage/wall-shelf", at: 96, tokens: "1,167" },
];
const FILES = [
  ["results", "JSON, with cost and errors for each URL"],
  ["results.csv", "One row per URL"],
  ["results.ndjson", "One result per line"],
  ["results.xml", "An XML document"],
  ["results.zip", "JSON, NDJSON and CSV together"],
];

/** A sample batch of 120 pages. It fills up once while on screen, then its files are ready. */
export function BatchJob() {
  const [done, setDone] = useState(TOTAL);
  const root = useRef<HTMLDivElement>(null);
  const finished = done === TOTAL;

  useEffect(() => {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (!entry.isIntersecting) return;
        observer.disconnect();
        setDone(0);
      },
      { threshold: 0.4 },
    );
    if (root.current) observer.observe(root.current);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (finished) return;
    const timer = setTimeout(() => setDone(done + 1), 45);
    return () => clearTimeout(timer);
  }, [done, finished]);

  return (
    <div
      ref={root}
      className="grid gap-2 rounded-3xl bg-tint p-2 sm:gap-3 sm:p-3 lg:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]"
    >
      <div className="min-w-0 rounded-xl bg-page p-4 sm:p-6">
        <div className="flex h-11 items-center justify-between gap-4">
          <h3 className="text-lg font-semibold">Furniture catalogue</h3>
          <button
            type="button"
            aria-label="Run the sample batch again"
            disabled={!finished}
            onClick={() => setDone(0)}
            className={cn(
              "-mr-2 grid size-11 place-items-center rounded-lg text-soft hover:bg-raised hover:text-ink motion-reduce:hidden",
              !finished && "invisible",
            )}
          >
            <RotateCcw className="size-4" />
          </button>
        </div>
        <p className="mt-2 text-5xl font-semibold tracking-[-0.045em] tabular-nums sm:text-6xl">
          {done}
          <span className="text-soft"> / {TOTAL}</span>
        </p>
        <div className="mt-5 h-3 overflow-hidden rounded-full bg-raised">
          <div
            className="h-full rounded-full bg-accent"
            style={{ width: `${(done / TOTAL) * 100}%` }}
          />
        </div>
        <ul className="mt-5 grid grid-cols-[minmax(0,1fr)] gap-1.5">
          {ROWS.map(({ path, at, tokens, failed }) => {
            const ready = done > at;
            return (
              <li
                key={path}
                className="flex items-center justify-between gap-4 rounded-lg bg-raised px-3 py-2.5 text-sm"
              >
                <span className="truncate font-mono text-[0.8125rem]">
                  {path}
                </span>
                <span
                  className={cn(
                    "shrink-0",
                    ready && failed ? "text-stop" : "text-soft",
                  )}
                >
                  {!ready
                    ? "Waiting"
                    : failed
                      ? `Failed, ${failed}`
                      : `${tokens} tokens`}
                </span>
              </li>
            );
          })}
        </ul>
      </div>

      <ul className="grid min-w-0 gap-2">
        {FILES.map(([file, detail], index) => (
          <li
            key={file}
            className={cn(
              "flex items-center justify-between gap-4 rounded-xl px-5 py-3 transition-colors duration-300",
              finished ? "bg-accent text-on-accent" : "bg-page",
            )}
            style={{ transitionDelay: finished ? `${index * 70}ms` : "0ms" }}
          >
            <span className="min-w-0">
              <span className="block font-mono font-medium">{file}</span>
              <span
                className={cn(
                  "text-[0.9375rem] leading-snug",
                  !finished && "text-soft",
                )}
              >
                {detail}
              </span>
            </span>
            <Check
              aria-hidden="true"
              className={cn("size-5 shrink-0", !finished && "invisible")}
            />
          </li>
        ))}
      </ul>
    </div>
  );
}
