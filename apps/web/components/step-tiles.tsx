import { Check, X } from "lucide-react";
import Image from "next/image";
import type { CSSProperties, ReactNode } from "react";

import { Scene } from "@/components/scene";
import { asset } from "@/lib/asset";
import { cn } from "@/lib/utils";

const delay = (ms: number) => ({ "--delay": `${ms}ms` }) as CSSProperties;

const FIELDS = [
  ["title", "Product name", "string"],
  ["price", "Current price", "float"],
  ["rating", "Average rating", "float"],
  ["currency", "Three-letter code", "string"],
];

const CHECKS: [label: string, passed: boolean][] = [
  ["title is text", true],
  ["price is above 0", true],
  ["rating is 5 or less", true],
  ["currency is missing", false],
];

const TILES: {
  title: string;
  detail: string;
  fill: string;
  art: ReactNode;
}[] = [
  {
    title: "Open the page",
    detail:
      "A real browser loads it, so content added by JavaScript is there. It can scroll, follow pagination and close pop-ups.",
    fill: "bg-field",
    art: (
      <>
        <div className="overflow-hidden rounded-xl bg-white text-[#14171c]">
          <p className="bg-[#e6e9e7] px-4 py-2.5 font-mono text-xs">
            shop.example/seating
          </p>
          <div className="grid grid-cols-3 gap-2.5 p-3">
            {["50% 40%", "20% 70%", "80% 20%"].map((position, index) => (
              <Image
                key={position}
                src={asset("/stool.jpg")}
                alt=""
                width={160}
                height={180}
                style={{ objectPosition: position, ...delay(index * 140) }}
                className="scene-rise aspect-[4/5] rounded-md object-cover"
              />
            ))}
          </div>
        </div>
        <p className="scene-dismiss absolute right-5 bottom-5 flex items-center gap-6 rounded-lg bg-page py-2.5 pr-3 pl-4 text-sm font-medium">
          Accept cookies?
          <X className="size-4" />
        </p>
      </>
    ),
  },
  {
    title: "Read the fields",
    detail:
      "The page is compressed first, so fewer tokens go to the model. Then the model fills in the fields you described.",
    fill: "bg-highlight",
    art: (
      <dl className="rounded-xl bg-page py-2">
        {FIELDS.map(([name, description, type], index) => (
          <div
            key={name}
            className="flex items-center justify-between gap-3 px-4 py-2"
          >
            <dt>
              <span className="block font-mono text-sm font-medium">
                {name}
              </span>
              <span className="text-sm text-soft">{description}</span>
            </dt>
            <dd
              className="scene-pop rounded-md bg-accent px-2 py-0.5 font-mono text-xs font-medium text-on-accent"
              style={delay(300 + index * 300)}
            >
              {type}
            </dd>
          </div>
        ))}
      </dl>
    ),
  },
  {
    title: "Check the result",
    detail:
      "Types, required fields, ranges and allowed values. Anything that fails is listed in validation_errors.",
    fill: "bg-accent",
    art: (
      <ul className="grid gap-2">
        {CHECKS.map(([label, passed], index) => (
          <li
            key={label}
            className="flex items-center justify-between gap-3 rounded-xl bg-page px-4 py-3 font-medium"
          >
            {label}
            <span
              className={cn(
                "scene-pop grid size-7 place-items-center rounded-full text-on-accent",
                passed ? "bg-accent" : "bg-stop",
              )}
              style={delay(300 + index * 300)}
            >
              {passed ? <Check className="size-4" /> : <X className="size-4" />}
            </span>
          </li>
        ))}
      </ul>
    ),
  },
];

export function StepTiles() {
  return (
    <ol className="grid gap-x-3 gap-y-10 md:grid-cols-3">
      {TILES.map(({ title, detail, fill, art }) => (
        <li key={title}>
          <Scene
            className={cn(
              "relative flex min-h-[20rem] flex-col justify-center rounded-3xl p-5 lg:p-7",
              fill,
            )}
          >
            {art}
          </Scene>
          <h3 className="mt-5 text-xl font-semibold tracking-[-0.015em]">
            {title}
          </h3>
          <p className="mt-1.5 leading-relaxed text-soft md:pr-4">{detail}</p>
        </li>
      ))}
    </ol>
  );
}
