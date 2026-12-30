# Command line

Read pages from your terminal or a script.

| Command | What it does |
| --- | --- |
| `scrape fetch URL` | Reads one page |
| `scrape extract URL --schema FILE` | Reads one page and fills in a JSON Schema with a model |
| `scrape map URL` | Lists the addresses of a site |
| `scrape crawl URL` | Reads the pages of a site |
| `scrape batch [URL...]` | Reads a list of pages |
| `scrape serve` | Starts the HTTP API |
| `scrape mcp` | Serves an [AI assistant](mcp.md) |
| `scrape lambda` | Serves [AWS Lambda](deploy.md#aws-lambda) |
| `scrape doctor` | Checks the browsers and the settings |
| `scrape version` | Prints the version |

`scrape <command> --help` lists every option of a command. Options may come before or after the address.

## Read one page

```bash
scrape fetch https://www.iana.org/help/example-domains
```

This prints Markdown. To get something else:

```bash
scrape fetch https://www.iana.org/help/example-domains --formats text
scrape fetch https://www.iana.org/help/example-domains --formats links,metadata
scrape fetch https://www.iana.org/help/example-domains --formats screenshot --output page.png
scrape fetch https://www.iana.org/help/example-domains --selector heading=h1
scrape fetch https://www.iana.org/help/example-domains --json
```

One text format is printed as it is. Several formats, lists and selectors are printed as JSON. `--output FILE` writes one text or a screenshot to a file. `--json` prints the whole [result](results.md), with how the page was read.

## Get JSON by schema

Put a [JSON Schema](extract.md) in a file, set the key of your provider, and run:

```bash
export ANTHROPIC_API_KEY="your key"
scrape extract https://www.iana.org/help/example-domains --schema schema.json
```

This prints the data. If the answer does not match the schema, it prints what is wrong and fails.

| Option | Meaning |
| --- | --- |
| `--schema FILE` | Required. The JSON Schema |
| `--instructions TEXT` | Extra guidance for the model |
| `--provider NAME` | `anthropic`, `openai` or `openai_compatible` |
| `--model NAME` | The model to use |
| `--json` | Print the whole answer, not only the data |

## Read many pages

```bash
scrape map https://example.com --search blog --limit 100
scrape crawl https://example.com --limit 20 --include '/blog/*' > pages.ndjson
scrape batch https://example.com https://example.org
scrape batch < addresses.txt
```

`map` prints one address per line. `crawl` and `batch` print one JSON result per line, as pages finish. In a file for `batch`, put one address on each line. Lines that start with `#` are skipped.

| Option | For | Meaning |
| --- | --- | --- |
| `--limit N` | `map`, `crawl` | The most addresses to list (default 1000), or pages to read (default 50) |
| `--include-subdomains` | `map`, `crawl` | Also use subdomains |
| `--include-pdfs` | `crawl` | Also read PDF files |
| `--search WORDS` | `map` | Only addresses that contain all these words |
| `--json` | `map` | Print the whole result |
| `--max-depth N` | `crawl` | How many links away from the first page to go (default 3) |
| `--include PATTERN` | `crawl` | Only follow paths that match. May be repeated |
| `--exclude PATTERN` | `crawl` | Do not follow paths that match. May be repeated |

## How to read a page

These work with `fetch`, `extract`, `crawl` and `batch`. They do the same as the fields of [the API](scrape.md#all-the-options).

| Option | Meaning |
| --- | --- |
| `--formats LIST` | What to return, separated by commas |
| `--full-page` | Keep menus, footers and cookie notices. `extract` always does, unless you say `--full-page=false` |
| `--fill-gaps` | Also open a browser for a page that can be read but has empty places. [Costs more](how-a-page-is-read.md#what-auto-costs) |
| `--no-frames` | Leave out what is in frames, such as a booking form of another company |
| `--selector name=css` | Return the texts that match. May be repeated |
| `--expect TEXT` | This must be [on the page](scrape.md#say-what-must-be-there). May be repeated |
| `--expect-selector CSS` | This must match something. May be repeated |
| `--render MODE` | Open a browser: `auto`, `never` or `always` |
| `--engine NAME` | `auto`, `http`, `blood` or `chromium` |
| `--proxy MODE` | Use the proxy: `auto`, `never` or `always` |
| `--country CODE` | Two-letter country code for the proxy |
| `--wait-for CSS` | Wait for this in a browser |
| `--scroll` | Scroll to the end to load more |
| `--header 'name: value'` | Send an extra header. May be repeated |
| `--ignore-robots` | Do not ask `robots.txt`. Only for sites you own |
| `--timeout TIME` | Time for one page, such as `45s`, from `1s` to `2m` |
| `--max-bytes N` | How much of a page to read |
| `--max-age TIME` | Accept a copy from memory up to this old |
| `--if-hash HASH` | For `fetch` and `extract`: print nothing if the page still has this [`content_hash`](results.md#see-if-a-page-changed). If the page came only in part, `fetch` prints it and says on standard error that it cannot be compared |
| `--etag TAG`, `--last-modified DATE` | For `fetch` and `extract`: print nothing if [the site says](results.md#let-the-site-say-it) that nothing is new |

## Settings

These work with every command except `version`. Each one is also an [environment variable](configuration.md), and the option wins if both are set.

`--concurrency`, `--browsers`, `--chromium-path`, `--chromium-no-sandbox`, `--blood-path`, `--proxy-country`, `--proxy-max-bytes`, `--user-agent`, `--allowed-ports`, `--allow-private-networks`, `--cache-bytes`, `--llm-base-url`, `--llm-model`

`serve` also has `--listen`.

Tokens, keys and the proxy address have no option. Other people on the same machine can see the options of a running program, so set those in the environment.

## In a script

The program ends with `0` if it worked. `fetch`, `extract` and `map` end with `1` if the page could not be read, and print the reason to standard error. `crawl` and `batch` go on after a failed page, so check `ok` on each line. An unknown command ends with `2`.
