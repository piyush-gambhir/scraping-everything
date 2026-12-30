# Read many pages

List a site, follow its links, or send a list of addresses.

| You have | Use |
| --- | --- |
| A site, and want to know its pages | [Map](#list-a-site) |
| A site, and want to read its pages | [Crawl](#follow-the-links) |
| A list of addresses | [Batch](#send-a-list) |

## List a site

`/v1/map` finds addresses in `robots.txt`, the sitemaps and the home page. It does not read the pages.

```bash
curl http://127.0.0.1:8080/v1/map \
  -H "Content-Type: application/json" \
  -d '{ "url": "https://example.com", "limit": 100 }'
```

| Field | Meaning |
| --- | --- |
| `url` | The site |
| `limit` | The most addresses to return, up to 50000. Default 1000 |
| `search` | Only addresses that contain all these words |
| `include_subdomains` | Also list subdomains, such as `blog.example.com` |

The addresses are in `urls`. `truncated` is true if there were more than the limit.

## Follow the links

`/v1/crawl` starts at one page and follows links on the same site.

```bash
curl -N http://127.0.0.1:8080/v1/crawl \
  -H "Content-Type: application/json" \
  -d '{ "url": "https://example.com", "limit": 20, "max_depth": 2 }'
```

You can send every [scrape option](scrape.md), and these:

| Field | Meaning |
| --- | --- |
| `limit` | The most pages to read, up to 10000. Default 50 |
| `max_depth` | How many links away from the first page to go. Default 3. Zero reads just the first page |
| `include` | A list of patterns. Only follow addresses that match one |
| `exclude` | A list of patterns. Do not follow addresses that match one |
| `include_subdomains` | Also follow links to subdomains |
| `include_pdfs` | Also read PDF files. Default `false` |

In a pattern, `*` stands for anything. `/blog/*` matches every address that starts with `/blog/`. A pattern that starts with `http` is compared with the whole address.

Pages are read nearest first, in parallel at each depth. Each page has a `depth`: how many links away from the first page it is. Links to files, such as images and archives, are not followed. PDFs are read if you ask for them.

**What it costs.** Many sites have the same [empty place](how-a-page-is-read.md#what-auto-costs) on every page, so a crawl can open a browser for each. That takes seconds a page instead of parts of one. If a browser brings nothing for three pages of a host in a row, the crawl opens no more for that reason. If it does bring something, it goes on, because you would miss it otherwise. Send `"fill_gaps": false` for a quick crawl. The same goes for a batch.

If you send `headers`, only pages with the same scheme, host and port as the first page get them. A subdomain does not, and neither does the `https` version of a site that you started with `http`.

A site can ask for time between reads, with `Crawl-delay` in its `robots.txt` or with `Retry-After`. The crawl keeps to that. If the site wants more than 30 seconds, the pages that are left come back as `rate_limited`.

A crawl or a batch reads at most half of `SCRAPE_CONCURRENCY` pages at once, and all together at most three quarters, so that others can read too. If nobody else uses your server, [set it](configuration.md) twice as high.

## Send a list

`/v1/batch` reads up to 1000 addresses with the same options.

```bash
curl -N http://127.0.0.1:8080/v1/batch \
  -H "Content-Type: application/json" \
  -d '{ "urls": ["https://example.com", "https://example.org"] }'
```

If you send `headers`, every address in the list gets them. Do not mix sites when a header holds a login.

Pages come back in the order they finish. Each has an `index`, which is its place in your list, starting at 0.

## Read the stream

Crawl and batch answer with one JSON [result](results.md) per line, as soon as each page is done. This format is called NDJSON. A crawl ends with one more line, `{"summary": {...}}`, that has the totals. If that line is missing, the crawl did not finish.

- One failed page does not stop the rest. Its line has `"ok": false`.
- If you close the connection, the work stops.
- Keep reading. If your program is slow to take the lines, reading waits for it, but other callers do not. If your program does not take a line for 30 seconds, the stream ends.
- Nothing is stored. Save each line as it arrives.

The [TypeScript client](typescript.md#read-many-pages) reads the stream for you.
