import { BrandIcon } from "@/components/brand-icon";
import {
  Globe,
  Layers,
  Braces,
  Boxes,
  ArrowRight,
  ArrowUpRight,
  Server,
  Plus,
} from "lucide-react";
import { HomeSearch, HomeNav, HomeMotion } from "./home-search";
import styles from "./home.module.css";
import { ServerCodeBlock } from "fumadocs-ui/components/codeblock.rsc";
import Link from "next/link";

import { BatchJob } from "@/components/batch-job";
import { CodeTabs } from "@/components/code-tabs";
import { ExtractDemo } from "@/components/extract-demo";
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
      <div data-homepage className={styles.landing}>
        <header className={styles.hero} id="home">
          <HomeMotion />
          <HomeNav>
            <Link className={styles.brand} href="#home">
              <Globe />
              Scraping Everything
            </Link>
            <Link href="#batches">Batches</Link>
            <Link href="#providers">Providers</Link>

            <Link href="/docs">Docs</Link>
            <Link href="/docs/self-hosting">Self-host</Link>
            <HomeSearch
              items={[
                {
                  title: "Scrape a web page",
                  keywords: "extract json url website scraper",
                  href: "/scraping",
                },
                { title: "Batch jobs", href: "/docs/batch-jobs" },
                { title: "API reference", href: "/docs/api-reference" },
                { title: "Quickstart", href: "/docs/quickstart" },
                { title: "Self-hosting", href: "/docs/self-hosting" },
                { title: "Model providers", href: "#providers" },
              ]}
            />
            <a href={site.repository} className={styles.demoLink}>
              <BrandIcon name="github" /> GitHub
            </a>
          </HomeNav>
          <div className={styles.mobileLinks}>
            <Link href="/docs/self-hosting">
              <Server size={17} />
              Self-host
            </Link>
            <a href={site.repository}>
              <BrandIcon name="github" /> GitHub
            </a>
          </div>
          <div className={styles.pitch}>
            <div>
              <h1>Open-source web scraping</h1>
              <p>
                Choose the fields you need, from product names to prices.
                Extract structured records from one URL or a whole batch of
                pages.
              </p>
            </div>
            <Link className={styles.pill} href="/scraping">
              Build a request <ArrowRight />
            </Link>
          </div>
          <div className={styles.art}>
            <a className={styles.pin} href="#demo">
              <strong>Product page</strong>See the JSON output
            </a>
          </div>
        </header>
        <div className={styles.grid}>
          <section className={styles.shortcuts} aria-label="Shortcuts">
            <span>Explore the extraction tools</span>
            <Link href="/scraping">
              <Globe />
              Scraper
            </Link>
            <Link href="/docs/batch-jobs">
              <Layers />
              Batches
            </Link>
            <Link href="/docs/api-reference">
              <Braces />
              API
            </Link>
            <Link href="#providers">
              <Boxes />
              Providers
            </Link>
          </section>
          <section className={styles.intro}>
            <h2>Start with one URL</h2>
            <p>
              Define your fields once, then use them across the pages you need.
            </p>
          </section>
          <div className={styles.cards}>
            <Link data-feature href="/scraping">
              <h3>
                Try one page
                <ArrowUpRight />
              </h3>
              <p>Test the fields you want on a single URL.</p>
            </Link>
            <Link data-feature href="/docs/batch-jobs">
              <h3>
                Process a batch
                <ArrowUpRight />
              </h3>
              <p>Apply the same instructions to a list of pages.</p>
            </Link>
            <Link data-feature href="/docs/api-reference">
              <h3>
                Use the API
                <ArrowUpRight />
              </h3>
              <p>
                Send requests from your application and read the JSON response.
              </p>
            </Link>
          </div>
        </div>
      </div>

      <section className={styles.showcase} id="demo">
        <div className={styles.caption}>
          <div>
            <small>Interactive demo</small>
            <h2>See a product page become JSON</h2>
          </div>
          <p>
            Choose a page and point at a field to find its value in the JSON
            response.
          </p>
        </div>
        <div className={styles.stage}>
          <ExtractDemo />
        </div>
      </section>

      <section id="how-it-works">
        <div className="site-container site-section">
          <div className="max-w-3xl">
            <h2 className="display-2">Define the fields to extract</h2>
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

      <section id="batches">
        <div className="site-container site-section grid items-start gap-12 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)] lg:gap-20">
          <BatchJob />
          <div className="max-lg:order-first">
            <h2 className="display-2">Send a list, collect a file</h2>
            <p className="lead mt-4">
              Batch jobs run in the background. Follow the progress, get a
              signed webhook when the job is done, then download the results.
            </p>
            <dl className="-mx-3 mt-7 text-sm">
              {EXPORTS.map(([file, detail]) => (
                <div
                  key={file}
                  className="grid grid-cols-[8.5rem_1fr] gap-4 rounded-lg px-3 py-3 odd:bg-surface-1"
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
          <ul className="mt-14 grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {PROVIDERS.map((provider) => (
              <li key={provider.id} className="rounded-2xl bg-surface-1">
                <Link href="/docs/providers" className="provider-card">
                  <BrandIcon name={provider.id} size={32} />
                  <ArrowUpRight size={17} aria-hidden />
                  <strong>{provider.name}</strong>
                  {provider.env.map((key) => (
                    <code key={key}>{key}</code>
                  ))}
                </Link>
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
          <div className="landing-code min-w-0 overflow-hidden rounded-2xl bg-surface-2">
            <ServerCodeBlock lang="bash" code={COMPOSE} />
          </div>
        </div>
      </section>
      <section id="faq" className={styles.faq}>
        <div>
          <small>FAQ</small>
          <h2>Common questions</h2>
        </div>
        <div>
          <details>
            <summary>
              Which formats can I export?
              <Plus />
            </summary>
            <p>
              Download results as JSON, CSV, NDJSON or XML. The ZIP export
              bundles JSON, NDJSON and CSV.
            </p>
          </details>
          <details>
            <summary>
              How do I choose the fields?
              <Plus />
            </summary>
            <p>
              Define a schema with a name, type and description for each field.
              Mark optional fields so a missing value won’t fail validation.
            </p>
          </details>
        </div>
      </section>
    </>
  );
}
