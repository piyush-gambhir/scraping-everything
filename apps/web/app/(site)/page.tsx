import { ServerCodeBlock } from "fumadocs-ui/components/codeblock.rsc";
import Link from "next/link";

import { BatchJob } from "@/components/batch-job";
import { CodeTabs } from "@/components/code-tabs";
import { ExtractDemo } from "@/components/extract-demo";
import { Rise } from "@/components/rise";
import { StepTiles } from "@/components/step-tiles";
import { PROVIDERS, SELECTION } from "@/lib/providers";
import { site } from "@/lib/site";

const REQUEST = `curl "$API_URL/api/v1/platform/extract" \\
  -H "Content-Type: application/json" \\
  -d '{
    "urls": ["https://shop.example/seating/ash-counter-stool"],
    "schema": {
      "name": "product",
      "description": "A product page",
      "fields": [
        { "name": "title", "type": "string", "description": "Product name" },
        { "name": "price", "type": "float", "description": "Current price" },
        {
          "name": "rating",
          "type": "float",
          "description": "Average rating",
          "required": false
        }
      ]
    }
  }'`;

const RESPONSE = `{
  "url": "https://shop.example/seating/ash-counter-stool",
  "status": "completed",
  "data": {
    "title": "Ash counter stool, 65 cm",
    "price": 140.0,
    "rating": 4.7
  },
  "provider_used": "openai",
  "tokens_used": 1284,
  "cost_estimate": 0.0002,
  "processing_time": 3.1,
  "validation_errors": []
}`;

const COMPOSE = `git clone ${site.repository}.git
cd scraping-everything/apps/api
cp .env.example .env   # add at least one provider key
make up`;

const EXPORTS = [
  ["results", "JSON, with cost and errors for each URL"],
  ["results.csv", "One row per URL"],
  ["results.ndjson", "One result per line"],
  ["results.xml", "An XML document"],
  ["results.zip", "JSON, NDJSON and CSV together"],
];

export default function HomePage() {
  return (
    <>
      <section className="sky">
        <div className="site-container pt-16 pb-20 sm:pt-24 sm:pb-28">
          <div className="grid gap-x-16 gap-y-6 lg:grid-cols-[minmax(0,1.9fr)_minmax(0,1fr)] lg:items-end">
            <h1 className="display-1">
              <Rise>Turn any web page into clean JSON</Rise>
            </h1>
            <div>
              <p className="lead">
                Name the fields you want. An LLM finds them on the page, and the
                result is checked against your schema.
              </p>
              <div className="mt-6 flex flex-wrap gap-3">
                <Link href="/scraping" className="btn btn-primary">
                  Build a request
                </Link>
                <Link href="/docs/quickstart" className="btn btn-secondary">
                  Read the quickstart
                </Link>
              </div>
            </div>
          </div>
          <div className="hero-stage mt-14 sm:mt-20">
            <ExtractDemo />
          </div>
        </div>
      </section>

      <section id="how-it-works">
        <div className="site-container site-section">
          <div className="max-w-3xl">
            <h2 className="display-2">Describe the data, not the page</h2>
            <p className="lead mt-4">
              The same schema works on every page that contains that
              information, even when the layouts differ. There are no CSS
              selectors to maintain.
            </p>
          </div>
          <StepTiles />
          <div className="mt-14">
            <CodeTabs
              tabs={[
                {
                  label: "Request",
                  content: <ServerCodeBlock lang="bash" code={REQUEST} />,
                },
                {
                  label: "Response",
                  content: <ServerCodeBlock lang="json" code={RESPONSE} />,
                },
              ]}
            />
          </div>
        </div>
      </section>

      <section id="batches" className="band dark">
        <div className="site-container site-section grid items-start gap-12 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)] lg:gap-20">
          <BatchJob />
          <div className="max-lg:order-first">
            <h2 className="display-2">Send a list, collect a file</h2>
            <p className="lead mt-4">
              Batch jobs run in the background. Follow the progress, get a
              signed webhook when the job is done, then download the results.
            </p>
            <dl className="mt-7 text-sm">
              {EXPORTS.map(([file, detail]) => (
                <div
                  key={file}
                  className="grid grid-cols-[8.5rem_1fr] gap-4 border-t py-3"
                >
                  <dt className="font-mono text-[0.8125rem]">{file}</dt>
                  <dd className="text-muted-foreground">{detail}</dd>
                </div>
              ))}
            </dl>
            <Link
              href="/docs/batch-jobs"
              className="text-link mt-5 inline-block"
            >
              Batch job guide
            </Link>
          </div>
        </div>
      </section>

      <section id="providers">
        <div className="site-container site-section">
          <div className="max-w-3xl">
            <h2 className="display-2">Bring your own model keys</h2>
            <p className="lead mt-4">
              Add keys for one provider or all six. Choose a provider for each
              request, or let the service find the cheapest one that is healthy.
            </p>
          </div>
          <ul className="mt-14 grid border-t sm:grid-cols-2 sm:gap-x-10">
            {PROVIDERS.map((provider) => (
              <li
                key={provider.id}
                className="border-b py-5 text-[clamp(1.75rem,3.6vw,3rem)] leading-tight font-semibold tracking-[-0.045em] sm:py-7"
              >
                {provider.name}
              </li>
            ))}
          </ul>
          <dl className="mt-14 grid gap-8 sm:grid-cols-2 lg:grid-cols-4">
            {SELECTION.map((step) => (
              <div key={step.title}>
                <dt className="display-3">{step.title}</dt>
                <dd className="mt-1 text-[0.9375rem] leading-relaxed text-muted-foreground">
                  {step.description}
                </dd>
              </div>
            ))}
          </dl>
        </div>
      </section>

      <section id="self-host">
        <div className="site-container site-section grid items-start gap-12 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)] lg:gap-20">
          <div>
            <h2 className="display-2">Run it on your own server</h2>
            <p className="lead mt-4">
              A FastAPI service with Redis for the job queue. It follows
              robots.txt unless you turn that off, and limits requests per
              client.
            </p>
            <Link
              href="/docs/self-hosting"
              className="text-link mt-6 inline-block"
            >
              Self-hosting guide
            </Link>
          </div>
          <div className="landing-code min-w-0 overflow-hidden rounded-xl border bg-surface-2">
            <ServerCodeBlock lang="bash" code={COMPOSE} />
          </div>
        </div>
      </section>
    </>
  );
}
