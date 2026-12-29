# Configuration

Every setting, as an environment variable.

Each setting also has a [command line flag](cli.md), apart from the secrets. Secrets are only read from the environment, so they do not show up in a list of running programs.

## Server

| Variable | Meaning |
| --- | --- |
| `SCRAPE_LISTEN` | Address and port of the HTTP API. Default `127.0.0.1:8080` |
| `SCRAPE_TOKEN` | Secret. The token that callers must send. Required for any address other than your own machine |
| `SCRAPE_CONCURRENCY` | How many pages to read at once. Default 8. As many `robots.txt` files may be read beside them. One batch or crawl gets at most half, and all together three quarters, so that there is room for others |
| `GOMEMLIMIT` | Read by Go itself. Collects garbage sooner when the program takes this much, for example `1500MiB`. Set it if the memory of the machine or container is tight. [How the memory adds up](deploy.md#memory) |
| `SCRAPE_CACHE_BYTES` | Memory for recent pages, used by `max_age_ms`. Default 64 MB. `0` turns it off |

Pages and results that are not yet delivered share 96 MB for each page of `SCRAPE_CONCURRENCY`. Reads with a large `max_bytes` or a screenshot have half as much again for themselves, and 432 MB at least, so only one or a few of them run at once. The processes that work on pages take up to 64 MB for each, and large pages and PDFs share another 192 MB for each, and 1 GB at least. The browsers come on top. [The sum](deploy.md#memory).

## Reading

| Variable | Meaning |
| --- | --- |
| `SCRAPE_USER_AGENT` | How the engine introduces itself to sites. Keep it honest, and link to [a page about your reader](reader-page.md). `serve` warns if it is not set |
| `SCRAPE_ALLOWED_PORTS` | Ports that may be opened besides 80 and 443, separated by commas |
| `SCRAPE_ALLOW_PRIVATE_NETWORKS` | For local development only. See [network safety](network-safety.md) |

## Browsers

| Variable | Meaning |
| --- | --- |
| `SCRAPE_BROWSERS` | How many browsers to run at once. Default 2. A page keeps one for 20 to 30 seconds at most. One batch or crawl gets at most half, and all together three quarters. With a single browser, everybody shares it |
| `SCRAPE_CHROMIUM_PATH` | Where Chromium is, if it is not found by itself |
| `SCRAPE_CHROMIUM_NO_SANDBOX` | Turns off Chromium's own protection. Only for containers that cannot support it |
| `SCRAPE_BLOOD_PATH` | Where Blood Browser is. It is off unless this is set |

## Proxy

| Variable | Meaning |
| --- | --- |
| `SCRAPE_PROXY_URL` | Secret. The address of your [proxy](proxies.md) |
| `SCRAPE_PROXY_COUNTRY` | The country for the proxy when a request names none. Required if the address has `{country}` |
| `SCRAPE_PROXY_MAX_BYTES` | Start no more reads through the proxy after this many bytes. Reads that have begun go on, so the total can be higher |

## Models

These are only for [JSON by schema](extract.md).

| Variable | Meaning |
| --- | --- |
| `ANTHROPIC_API_KEY` | Secret. For the `anthropic` provider |
| `OPENAI_API_KEY` | Secret. For the `openai` provider |
| `SCRAPE_LLM_BASE_URL` | Address of an OpenAI-compatible service |
| `SCRAPE_LLM_API_KEY` | Secret. Key for that service |
| `SCRAPE_LLM_MODEL` | The model to use with `openai` and `openai_compatible` if a request names none |

To see what the program makes of your settings, run `scrape doctor`.
