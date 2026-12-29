# TypeScript client

Call the engine from TypeScript, with a type for every result.

The client has no dependencies. It runs on Node.js 22 or newer, and on other platforms with `fetch`.

## Install it

The package is not on npm yet. Build it from the repository, then add the folder to your project:

```bash
git clone https://github.com/piyush-gambhir/scraping-everything.git
cd scraping-everything
pnpm install
pnpm --filter @scraping-everything/client build
```

```bash
npm install ../scraping-everything/clients/typescript
```

## Read a page

Start the engine with `scrape serve`, then:

```ts
import { ScrapeClient } from "@scraping-everything/client";

const client = new ScrapeClient({
  baseUrl: "http://127.0.0.1:8080",
  token: process.env.SCRAPE_TOKEN,
});

const page = await client.scrape({
  url: "https://example.com",
  formats: ["markdown", "links"],
});

if (page.ok) {
  console.log(page.markdown, page.links);
} else {
  console.log(page.error.code, page.error.message);
}
```

After the check on `ok`, TypeScript knows that `markdown` and `links` are there, because you asked for them.

## See if it changed

Keep `content_hash`, and send it back as `if_hash`:

```ts
const again = await client.scrape({ url: "https://example.com", if_hash: page.content_hash });

if (again.ok && again.unchanged) console.log("Nothing new");
else if (!again.content_hash) console.log("Try again later: this read cannot be compared");
else if (again.ok) console.log(again.markdown);
```

`etag` and `last_modified` work the same way. Use those options on scrape and extract. The engine refuses `If-None-Match` and `If-Modified-Since` in `headers`. Only requests with one of the three can come back unchanged, so other code does not have to check. [What the hash covers](results.md#see-if-a-page-changed).

## Read many pages

`crawl` and `batch` give you each page as soon as it is done:

```ts
const pages = client.crawl({ url: "https://example.com", limit: 20 });

for await (const page of pages) {
  if (page.ok) console.log(page.final_url);
}

console.log(pages.summary);
```

```ts
const urls = ["https://example.com", "https://example.org"];

for await (const page of client.batch({ urls })) {
  console.log(urls[page.index], page.ok);
}
```

Leaving the loop with `break` stops the request, and the engine stops its work.

`map` lists addresses without reading the pages:

```ts
const site = await client.map({ url: "https://example.com", limit: 100 });
```

## Get JSON by schema

```ts
type Product = { title: string; price: number };

const answer = await client.extract<Product>({
  url: "https://shop.example/stool",
  schema: {
    type: "object",
    properties: { title: { type: "string" }, price: { type: "number" } },
    required: ["title", "price"],
  },
});

if (answer.valid) console.log(answer.data.title);
else console.log(answer.error ?? answer.problems);
```

The type is your own promise. The engine checks the schema, not the TypeScript type.

## Errors

A page that could not be read is a result with `ok: false`. These are thrown:

| Error | When |
| --- | --- |
| `ApiError` | The engine refused the request. See `status`, `code` and `retryAfterMs` |
| `ConnectionError` | The engine could not be reached, or the connection broke |
| `TimeoutError` | The client's own time ran out |
| `ProtocolError` | The answer was not complete, or not JSON |

All of them extend `ScrapeClientError`.

## Time, stopping and trying again

Each method takes a second argument:

```ts
const page = await client.scrape(
  { url: "https://example.com", timeout_ms: 20_000 },
  { signal: AbortSignal.timeout(60_000), maxRetries: 0 },
);
```

- `signal` stops the call. It then fails with your signal's own reason.
- `timeout` is how long the client waits for each try, in milliseconds. For `crawl` and `batch` it is the longest wait for a complete line. Partial chunks do not restart it. Time spent processing a page is excluded. `0` turns it off, but `fetch` in Node.js still gives up after 5 minutes of silence.
- `maxRetries` is how often to try again after a 429 or a failed connection. The default is 2. If the engine asks for a wait of more than 30 seconds, the error is thrown instead.

`extract` never tries again unless you set `maxRetries` on that call, because each call costs money.

A repeated or invalid batch index, missing pages, a wrong summary count or data after the crawl summary raises `ProtocolError`. A stream is not started again after its first page, so you never get a page twice.

## Call AWS Lambda directly

Give the client a `transport` in place of an address. The package does not depend on the AWS SDK, so add `@aws-sdk/client-lambda` yourself:

```ts
import { InvokeCommand, LambdaClient } from "@aws-sdk/client-lambda";
import { ScrapeClient } from "@scraping-everything/client";

const lambda = new LambdaClient({});

const client = new ScrapeClient({
  async transport({ path, body, signal }) {
    const answer = await lambda.send(
      new InvokeCommand({
        FunctionName: "scrape",
        Payload: JSON.stringify({ path, body }),
      }),
      { abortSignal: signal },
    );
    const text = new TextDecoder().decode(answer.Payload);
    if (answer.FunctionError) throw new Error(text);
    return JSON.parse(text);
  },
});
```

Lambda sends one answer, not a stream. `crawl` and `batch` work the same way in your code, but all the pages arrive at the end.
