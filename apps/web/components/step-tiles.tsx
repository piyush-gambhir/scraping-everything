import Image from "next/image";
import { Check, X } from "lucide-react";
import type { ReactNode } from "react";
import { asset } from "@/lib/asset";

const TILES: { title: string; detail: string; art: ReactNode }[] = [
  {
    title: "Open the page",
    detail:
      "A real browser loads it, so content added by JavaScript is there. It can scroll, follow pagination and close pop-ups.",
    art: (
      <>
        <div className="tile-card absolute inset-x-[10%] top-[14%] overflow-hidden">
          <p className="border-b px-4 py-2.5 font-mono text-xs text-muted-foreground">
            shop.example/seating
          </p>
          <div className="grid grid-cols-3 gap-2.5 p-3">
            {["50% 40%", "20% 70%", "80% 20%"].map((position) => (
              <Image
                key={position}
                src={asset("/stool.jpg")}
                alt=""
                width={160}
                height={180}
                style={{ objectPosition: position }}
                className="aspect-[4/5] rounded object-cover"
              />
            ))}
          </div>
        </div>
        <p className="tile-card absolute right-[6%] bottom-[14%] flex items-center gap-6 py-2.5 pr-3 pl-4 text-sm">
          Accept cookies?
          <X className="size-4 text-muted-foreground" />
        </p>
      </>
    ),
  },
  {
    title: "Read the fields",
    detail:
      "The page is compressed first, so fewer tokens go to the model. Then the model fills in your fields.",
    art: (
      <dl className="tile-card absolute inset-x-[12%] top-[16%] divide-y text-sm">
        {[
          ["title", "string", "Product name"],
          ["price", "float", "Current price"],
          ["rating", "float", "Average rating"],
          ["in_stock", "boolean", "Can be ordered"],
        ].map(([name, type, description]) => (
          <div key={name} className="flex justify-between gap-3 px-4 py-3">
            <dt>
              <span className="font-mono text-[0.8125rem]">{name}</span>
              <span className="ml-2 text-muted-foreground max-lg:hidden">
                {description}
              </span>
            </dt>
            <dd className="text-brand">{type}</dd>
          </div>
        ))}
      </dl>
    ),
  },
  {
    title: "Check the result",
    detail:
      "Types, required fields, ranges and allowed values. Anything that fails is listed in validation_errors.",
    art: (
      <ul className="tile-card absolute inset-x-[12%] top-[16%] divide-y text-sm">
        {[
          ["title is text", true],
          ["price is above 0", true],
          ["rating is 5 or less", true],
          ["currency is missing", false],
        ].map(([label, passed]) => (
          <li
            key={String(label)}
            className="flex items-center justify-between gap-3 px-4 py-3"
          >
            {label}
            {passed ? (
              <Check className="size-4 text-brand" />
            ) : (
              <X className="size-4 text-destructive" />
            )}
          </li>
        ))}
      </ul>
    ),
  },
];

export function StepTiles() {
  return (
    <ol className="mt-12 grid gap-x-6 gap-y-10 md:grid-cols-3">
      {TILES.map((tile) => (
        <li key={tile.title}>
          <div className="tile" aria-hidden>
            {tile.art}
          </div>
          <h3 className="display-3 mt-5">{tile.title}</h3>
          <p className="mt-1 text-[0.9375rem] leading-relaxed text-muted-foreground">
            {tile.detail}
          </p>
        </li>
      ))}
    </ol>
  );
}
