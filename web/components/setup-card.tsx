"use client";

import { ArrowDown, ArrowRight } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { CopyButton } from "@/components/copy-button";
import { INSTALL } from "@/lib/setup";
import { site } from "@/lib/site";

const tabs = ["In your browser", "On your server"];
const panel =
  "flex min-w-0 flex-col gap-x-6 gap-y-3 [grid-area:1/1] sm:flex-row sm:items-center";
const allSteps =
  "inline-flex h-11 items-center gap-1.5 text-[0.9375rem] font-medium text-soft hover:text-ink";

/** The two ways to start. Both hold their space, so the page never jumps. */
export function SetupCard() {
  const [active, setActive] = useState(0);

  return (
    <div className="w-full max-w-[46rem] rounded-2xl bg-page p-2 text-left text-ink">
      <div role="group" aria-label="Ways to start" className="flex gap-1">
        {tabs.map((title, index) => (
          <button
            key={title}
            type="button"
            aria-pressed={index === active}
            onClick={() => setActive(index)}
            className="h-11 flex-1 rounded-lg px-4 text-[0.9375rem] font-medium text-soft hover:text-ink aria-pressed:bg-accent aria-pressed:text-on-accent sm:flex-none"
          >
            {title}
          </button>
        ))}
        <a
          href="#self-host"
          className={`${allSteps} ml-auto px-4 max-sm:hidden`}
        >
          All the steps <ArrowDown className="size-4" />
        </a>
      </div>

      <div className="grid px-3 pt-3 pb-2 sm:px-4 sm:pb-3">
        <div className={`${panel} ${active === 0 ? "appear" : "invisible"}`}>
          <div className="min-w-0 flex-1">
            <p className="text-sm text-soft">
              Pick a page and your fields. You get a finished API call.
            </p>
            <p className="mt-2 flex flex-wrap gap-1.5 font-mono text-sm">
              {["title", "price", "rating", "+ your own"].map((field) => (
                <span key={field} className="rounded-md bg-raised px-2 py-1">
                  {field}
                </span>
              ))}
            </p>
          </div>
          <Link
            href={site.action.href}
            className="my-auto flex h-12 w-48 shrink-0 items-center justify-center gap-2.5 rounded-lg bg-ink font-semibold whitespace-nowrap text-page hover:bg-highlight hover:text-on-accent"
          >
            {site.action.label} <ArrowRight className="size-4" />
          </Link>
        </div>

        <div className={`${panel} ${active === 1 ? "appear" : "invisible"}`}>
          <div className="min-w-0 flex-1">
            <p className="text-sm text-soft">
              Get the code, then add a model key and start it.
            </p>
            <code className="mt-1.5 block font-mono text-[0.8125rem] leading-relaxed [overflow-wrap:anywhere]">
              {INSTALL}
            </code>
          </div>
          <div className="mt-auto sm:my-auto">
            <CopyButton wide text={INSTALL} label="Copy command" />
          </div>
        </div>
      </div>
    </div>
  );
}
