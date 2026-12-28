# @scraping-everything/client

TypeScript client for [Scraping Everything](https://github.com/piyush-gambhir/scraping-everything), a program
that reads web pages and returns clean content. You run that program yourself. The client has no
dependencies and needs Node.js 22 or newer.

```ts
import { ScrapeClient } from "@scraping-everything/client";

const client = new ScrapeClient({ baseUrl: "http://127.0.0.1:8080" });
const page = await client.scrape({ url: "https://example.com" });

if (page.ok) console.log(page.markdown);
else console.log(page.error.code, page.error.message);
```

It can also `map`, `crawl`, `batch` and `extract`, over HTTP or by calling an AWS Lambda function directly.
See the [full guide](https://github.com/piyush-gambhir/scraping-everything/blob/main/docs/typescript.md).

The package is not on npm yet. The guide says how to build it.

MIT license.
