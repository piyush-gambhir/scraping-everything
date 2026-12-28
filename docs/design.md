# Design

Scraping Everything reads web pages safely and returns clean content. One Go program is the command
line, HTTP API, MCP server and AWS Lambda function. It keeps no accounts, database or customer data:
each product runs its own pinned copy with its own proxy account and keys.

This file is the contract. The engine, TypeScript client and docs must agree with it.

## Languages

| Part | Language | Why |
| --- | --- | --- |
| Engine, CLI, API, MCP, Lambda | Go | One small static binary, cheap concurrency, and full control of every outgoing connection |
| Client library, website, docs | TypeScript | The products that call it are TypeScript |

## Layout

    cmd/scrape/            the program: fetch, extract, map, crawl, batch, serve, mcp, lambda, doctor
    scrape/                public Go package: Scraper, Request, Result, errors
    internal/netguard/     which addresses may be reached; guarded dialer
    internal/egress/       loopback proxy that every browser must use
    internal/fetch/        plain HTTP reads
    internal/browser/      DevTools driver; Blood Browser and Chromium launchers and pool
    internal/robots/ internal/sitemap/ internal/pace/
    internal/page/         HTML to content
    internal/detect/       "needs a browser" and "blocked" decisions
    internal/crawl/ internal/llm/ internal/server/ internal/mcp/
    clients/typescript/    @scraping-everything/client, no runtime dependencies
    web/                   website and docs
    bench/                 comparison of the engines on real sites

Add an internal package only when it has a job. Prefer the standard library, then the listed
dependencies: chromedp (or its cdproto), goquery, html-to-markdown v2, go-readability v2 or
go-trafilatura, robotstxt, the official MCP Go SDK, aws-lambda-go, the official Anthropic and OpenAI
Go SDKs, brotli and zstd decoders, a JSON Schema validator.

## How a page is read (`render: auto`)

1. Check the URL, then robots.txt. A refusal ends the read with `robots_disallowed`.
2. Plain HTTP download.
3. If the page is a scripted shell (scripts present, very little text, few or no links), open it in a
   browser: Blood Browser if installed, else Chromium.
4. If Blood Browser fails, crashes, times out or its page is still a shell, open it in Chromium.
5. With `proxy: auto` and a proxy configured, retry through it only when the direct read was refused
   by address (403, 429, connection reset) or when `country` is set. `robots_disallowed`, 404, 401 and
   CAPTCHA pages never trigger a proxy.

The best complete read wins. If a browser adds nothing, the plain read is kept. Every attempt is
reported, with its engine, time, bytes and reason.

We identify ourselves with an honest default user agent. There is no fingerprint spoofing, CAPTCHA
solving or stealth. A site that says no gets `blocked`.

## Network safety

This is the most important part of the program.

- Only `http` and `https`, no credentials in URLs, ports 80 and 443 unless the operator allows more.
- Loopback, private, link-local, CGNAT, multicast, documentation, benchmarking, reserved, IPv4-mapped,
  NAT64, 6to4 and Teredo forms of those, and cloud metadata addresses, are refused.
- The check runs on the resolved address at connect time and that same address is dialled, so DNS
  rebinding cannot pass. Every redirect is checked again. Credentials headers are dropped across origins.
- Browsers never get a direct route. The engine starts `internal/egress` on loopback and points both
  browsers at it, with loopback bypass, QUIC and WebRTC UDP disabled. Page scripts, images and redirects
  all pass the same check. The listener needs a per-start secret where the browser supports it.
- With an upstream proxy, the target is resolved and checked here before the request is handed over.
  The proxy's own address is operator configuration and may be private.
- Limits: bytes, decompressed bytes, redirects, total time, concurrent reads, per-host pace.
- Browser contexts are per read: no shared cookies, storage or cache. Chromium's sandbox stays on
  unless the operator turns it off explicitly for a container that cannot support it.
- `--allow-private-networks` exists for local development and is refused by `serve` off loopback and
  by `lambda`.
- `serve` listens on 127.0.0.1. Any other address needs a token. Secrets never appear in logs, errors,
  results, metrics or process arguments.

## Browsers

Both run headless and are driven over the DevTools protocol through one interface. Unwanted downloads
(images, media, fonts) are blocked unless a screenshot is asked for. Processes are pooled, recycled
after a number of pages, killed with their children on timeout, and never outlive the program.

Blood Browser is pre-alpha: it is optional, its version is pinned with a SHA-256, and the program
works without it.

## Request

`POST /v1/scrape` with JSON. Unknown fields are an error.

| Field | Default | Meaning |
| --- | --- | --- |
| `url` | required | Page address |
| `formats` | `["markdown","metadata"]` | `markdown`, `text`, `html` (cleaned), `raw_html`, `links`, `images`, `metadata`, `structured_data`, `forms`, `tables`, `screenshot` |
| `main_content` | `true` | Leave out menus, footers and cookie notices from `markdown`, `text` and `html` |
| `selectors` | none | Map of name to CSS selector; returns the matching texts |
| `render` | `auto` | `auto`, `never`, `always` |
| `engine` | `auto` | `auto`, `http`, `blood`, `chromium`. Naming one turns the fallback off |
| `proxy` | `auto` | `auto`, `never`, `always` |
| `country` | none | Two-letter code, sent to the proxy template; needs a proxy |
| `wait_for` | none | CSS selector to wait for in a browser |
| `scroll` | `false` | Scroll to the end to load more, within limits |
| `headers` | none | Extra request headers. Hop-by-hop, Host and proxy headers are refused |
| `respect_robots` | `true` | Turn off only for sites you own |
| `timeout_ms` | `30000` | 1000 to 120000, for the whole read |
| `max_bytes` | `5000000` | Up to 20000000 per page |
| `max_age_ms` | `0` | Accept an in-memory copy up to this old |

## Result

    {
      "ok": true,
      "url": "...", "final_url": "...", "status": 200, "content_type": "text/html",
      "engine": "http", "fetched_at": "RFC 3339", "truncated": false, "cached": false,
      "markdown": "...", "metadata": {...}, ...only the formats asked for...
      "attempts": [{"engine":"http","proxied":false,"status":200,"outcome":"ok","duration_ms":120,"bytes":48211}],
      "usage": {"duration_ms":131,"bytes":48211,"proxy_bytes":0},
      "error": null
    }

A page that cannot be read is still HTTP 200 with `ok: false` and
`error: {code, message, retryable}`. A bad request is 400, no or wrong token 401, too busy 429 with
Retry-After. Codes: `invalid_url`, `address_not_allowed`, `robots_disallowed`, `robots_unavailable`,
`dns_failed`, `connect_failed`, `tls_failed`, `timeout`, `too_large`, `too_many_redirects`,
`http_error`, `blocked`, `captcha`, `login_required`, `rate_limited`, `empty_page`,
`unsupported_content`, `browser_unavailable`, `browser_failed`, `proxy_unavailable`, `proxy_failed`,
`cancelled`, `internal`.

`metadata`: `title`, `description`, `canonical`, `language`, `robots`, `noindex`, `author`,
`published_at`, `modified_at`, `site_name`, `image`, `favicon`, `open_graph`, `twitter`, `alternates`,
`headings`.

## Other endpoints

| Endpoint | Purpose |
| --- | --- |
| `POST /v1/extract` | A scrape request plus `schema` (JSON Schema), optional `instructions`, `provider`, `model`. Returns `data`, `valid`, `problems`, `page` and token `usage` |
| `POST /v1/map` | `url`, `limit`, `search`, `include_subdomains`. Lists a site's addresses from robots.txt, sitemaps and the home page |
| `POST /v1/crawl` | A scrape request plus `limit`, `max_depth`, `include`, `exclude`, `include_subdomains`. Streams one JSON result per line, then a summary line |
| `POST /v1/batch` | `urls` (up to 1000) plus scrape options. Streams results per line as they finish, each with its `index` |
| `GET /healthz` `GET /readyz` `GET /metrics` `GET /openapi.json` | Operations |

Streams stop work when the caller disconnects. There is no job store: the caller keeps the results.

Extraction providers: `anthropic` (default model `claude-haiku-5-5`), `openai` and `openai_compatible`
(base URL set by the operator, never by a request). Page text is untrusted: it is passed as data, the
model gets no tools, and the output is only accepted if it matches the schema.

## Configuration

Environment variables, each with a CLI flag except secrets: `SCRAPE_LISTEN`, `SCRAPE_TOKEN`,
`SCRAPE_CONCURRENCY`, `SCRAPE_BROWSERS`, `SCRAPE_BLOOD_PATH`, `SCRAPE_CHROMIUM_PATH`,
`SCRAPE_CHROMIUM_NO_SANDBOX`, `SCRAPE_PROXY_URL` (may hold `{country}` and `{session}`),
`SCRAPE_PROXY_MAX_BYTES` (stop using the proxy after this many bytes per process),
`SCRAPE_USER_AGENT`, `SCRAPE_ALLOWED_PORTS`, `SCRAPE_ALLOW_PRIVATE_NETWORKS`, `SCRAPE_CACHE_BYTES`,
`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `SCRAPE_LLM_BASE_URL`, `SCRAPE_LLM_API_KEY`, `SCRAPE_LLM_MODEL`.

## Out of scope

Bot-detection evasion, CAPTCHA solving, logged-in sessions, site-specific scrapers, accounts, billing
and a hosted service.
