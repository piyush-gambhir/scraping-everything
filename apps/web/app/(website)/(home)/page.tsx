import { ArrowUpRight } from "lucide-react";
import type { Viewport } from "next";
import Link from "next/link";
import type { ReactNode } from "react";

import { BatchJob } from "@/components/batch-job";
import { BrandIcon } from "@/components/brand-icon";
import { CommandLine } from "@/components/command-line";
import { DotField } from "@/components/dot-field";
import { ExtractDemo } from "@/components/extract-demo";
import { SetupCard } from "@/components/setup-card";
import { SiteFooter } from "@/components/site-footer";
import { SiteHeader } from "@/components/site-header";
import { StepTiles } from "@/components/step-tiles";
import { PROVIDERS, SELECTION } from "@/lib/providers";
import { INSTALL, REQUEST, RESPONSE } from "@/lib/setup";
import { fieldColor } from "@/lib/theme-color";

/** The page opens on the hero, so the browser's bar starts in its colour. */
export const viewport: Viewport = {
  colorScheme: "dark",
  themeColor: fieldColor,
};

const moreLink = "text-link inline-flex min-h-11 items-center";

const steps: {
  title: string;
  body: string;
  command: string;
  output?: string;
}[] = [
  {
    title: "Get the code",
    body: "The API is a FastAPI service in apps/api, with Redis for the batch queue.",
    command: INSTALL,
  },
  {
    title: "Add a model key",
    body: "Open .env and put in a key for at least one provider.",
    command: "OPENAI_API_KEY=your_openai_api_key_here",
  },
  {
    title: "Start it",
    body: "This needs Docker. The API then listens on port 8000.",
    command: "make up",
  },
  {
    title: "Extract something",
    body: "A field marked as not required may be missing without failing the check.",
    command: REQUEST,
    output: RESPONSE,
  },
];

export default function HomePage() {
  return (
    <>
      <SiteHeader overField />
      <main className="grid flex-1 gap-20 pb-20 sm:gap-28 sm:pb-28">
        <section className="hero">
          <div className="wrap flex flex-col items-center pt-5 text-center sm:pt-8">
            <h1 className="display">Turn web pages into clean JSON</h1>
            <p className="mt-4 mb-6 max-w-[46rem] text-[1.0625rem] leading-normal text-balance sm:mt-5 sm:mb-7 sm:text-xl">
              Open-source web scraping. Choose the fields you need and get
              checked records from one URL or a whole batch.
            </p>
            <SetupCard />
          </div>
          <DotField />
        </section>

        <section id="demo" className="wrap">
          <h2 className="title">Point at a value. See the field it fills.</h2>
          <p className="mt-3 mb-8 text-lg text-soft">
            Three sample pages, each with its own schema.
          </p>
          <ExtractDemo />
        </section>

        <section id="how-it-works" className="wrap">
          <h2 className="title">Describe the fields once</h2>
          <p className="mt-3 mb-8 max-w-[46rem] text-lg text-soft">
            The same schema works on every page that contains that information,
            even when the layouts differ. There are no CSS selectors to
            maintain.
          </p>
          <StepTiles />
          <p className="mt-5">
            <Link href="/docs/schemas" className={moreLink}>
              Types and rules for fields
            </Link>
          </p>
        </section>

        <section id="batches" className="wrap">
          <h2 className="title">Send a list, collect a file</h2>
          <p className="mt-3 mb-8 max-w-[46rem] text-lg text-soft">
            Batch jobs run in the background. Follow the progress, get a signed
            webhook when the job is done, then download the results.
          </p>
          <BatchJob />
          <p className="mt-5 flex flex-wrap gap-x-7">
            <Link href="/docs/batch-jobs" className={moreLink}>
              Batch job guide
            </Link>
            <Link href="/docs/webhooks" className={moreLink}>
              Webhooks
            </Link>
          </p>
        </section>

        <section id="providers" className="wrap">
          <h2 className="title">Bring your own model keys</h2>
          <p className="mt-3 mb-8 max-w-[46rem] text-lg text-soft">
            Add keys for one provider or all six. Choose one for each request,
            or let the service find the cheapest that is healthy.
          </p>
          <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {PROVIDERS.map(({ id, name, env }) => (
              <li key={id}>
                <Link
                  href="/docs/providers"
                  className="group flex h-full items-center gap-4 rounded-xl bg-raised p-4 hover:bg-tint"
                >
                  <span className="grid size-12 shrink-0 place-items-center rounded-xl bg-white">
                    <BrandIcon name={id} size={28} />
                  </span>
                  <span className="min-w-0 flex-1">
                    <strong className="block text-lg leading-snug font-semibold">
                      {name}
                    </strong>
                    {env.map((key) => (
                      <code
                        key={key}
                        className="block font-mono text-xs leading-relaxed text-soft"
                      >
                        {key}
                      </code>
                    ))}
                  </span>
                  <ArrowUpRight
                    aria-hidden="true"
                    className="size-4 text-soft group-hover:text-accent-ink"
                  />
                </Link>
              </li>
            ))}
          </ul>
          <ol className="mt-10 grid gap-x-8 gap-y-7 sm:grid-cols-2 lg:grid-cols-4">
            {SELECTION.map(({ title, description }) => (
              <li key={title}>
                <h3 className="text-lg font-semibold tracking-[-0.015em]">
                  {title}
                </h3>
                <p className="mt-1 leading-relaxed text-soft">{description}</p>
              </li>
            ))}
          </ol>
        </section>

        <Section
          id="self-host"
          title="Run it on your own server"
          intro={
            <>
              It follows robots.txt unless you turn that off, and limits
              requests per client. Read the{" "}
              <Link href="/docs/self-hosting" className="text-link">
                self-hosting guide
              </Link>{" "}
              before other people can reach it.
            </>
          }
        >
          <ol className="grid gap-8">
            {steps.map(({ title, body, command, output }, index) => (
              <li key={title} className="grid grid-cols-[3rem_minmax(0,1fr)]">
                <span
                  aria-hidden="true"
                  className="grid size-8 place-items-center rounded-full bg-accent text-[0.9375rem] font-semibold text-on-accent"
                >
                  {index + 1}
                </span>
                <div>
                  <h3 className="text-lg leading-8 font-semibold">{title}</h3>
                  <p className="mt-1 mb-3 leading-relaxed text-soft">{body}</p>
                  <CommandLine command={command} />
                  {output ? (
                    <pre
                      tabIndex={0}
                      aria-label="Response"
                      className="terminal mt-2 overflow-x-auto rounded-xl bg-raised px-4 py-3.5"
                    >
                      {output}
                    </pre>
                  ) : null}
                </div>
              </li>
            ))}
          </ol>
        </Section>
      </main>
      <SiteFooter />
    </>
  );
}

function Section({
  id,
  title,
  intro,
  children,
}: {
  id: string;
  title: string;
  intro: ReactNode;
  children: ReactNode;
}) {
  return (
    <section
      id={id}
      className="wrap grid gap-x-16 gap-y-7 lg:grid-cols-[22rem_minmax(0,1fr)]"
    >
      <div className="lg:sticky lg:top-24 lg:self-start">
        <h2 className="title">{title}</h2>
        <p className="mt-3 max-w-[34rem] leading-relaxed text-soft">{intro}</p>
      </div>
      <div className="min-w-0">{children}</div>
    </section>
  );
}
