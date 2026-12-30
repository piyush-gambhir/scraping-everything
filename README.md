# Scraping Everything

[![CI](https://github.com/piyush-gambhir/scraping-everything/actions/workflows/ci.yml/badge.svg)](https://github.com/piyush-gambhir/scraping-everything/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-1f6feb.svg)](LICENSE)

Reads web pages and returns clean content: Markdown, text, links, tables, metadata and more. It downloads a
page first and opens a browser only when the page needs one.

It is one Go program that you run yourself. It works as a command line tool, an HTTP API, an MCP server for AI
assistants and an AWS Lambda function. It has no accounts, no database and no hosted version.

## Try it

You need [Go](https://go.dev/dl/), and Chromium or Chrome for pages that are built by scripts.

```bash
git clone https://github.com/piyush-gambhir/scraping-everything.git
cd scraping-everything
go build -o bin/scrape ./cmd/scrape

bin/scrape doctor
bin/scrape fetch https://go.dev/doc/effective_go
```

Start the API and call it:

```bash
bin/scrape serve

curl http://127.0.0.1:8080/v1/scrape \
  -H 'Content-Type: application/json' \
  -d '{"url": "https://go.dev/doc/effective_go", "formats": ["markdown", "links"]}'
```

Or use Docker, with both browsers inside:

```bash
docker build -t scrape .
docker run --rm --security-opt seccomp=docker/seccomp.json scrape fetch https://go.dev/doc/effective_go
```

## What it does

| | |
| --- | --- |
| [Read a page](docs/scrape.md) | Twelve formats, CSS selectors, screenshots |
| [Fill in a JSON Schema](docs/extract.md) | With Anthropic, OpenAI or a compatible service, using your key |
| [Read many pages](docs/map-crawl-batch.md) | List a site, follow its links, or send a list |
| [Stay out of your network](docs/network-safety.md) | Private and cloud metadata addresses are refused, in browsers too |

It respects `robots.txt` and says who it is. It does not solve CAPTCHAs, get around bot detection or sign in.
Some sites will refuse it, and it tells you which: every result lists what was tried and what happened.

## Read more

- [Documentation](docs/README.md)
- [TypeScript client](docs/typescript.md)
- [API description](openapi.json) (OpenAPI 3.1)
- [How the engines compare](bench/README.md) on public sites
- [Security](SECURITY.md): read this before you put it on a server
- [Contributing](CONTRIBUTING.md)

## License

[MIT](LICENSE). The images also hold [Chromium](https://www.chromium.org/) and
[Blood Browser](https://github.com/context-dot-dev/blood-browser), which have licenses of their own. [The notices](THIRD_PARTY_NOTICES) list
them and everything else that is not ours.
