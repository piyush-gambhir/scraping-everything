# Quickstart

Build the program and read a page.

## 1. Build it

Pick one of the two.

### As a binary

You need [Go](https://go.dev/dl/).

```bash
git clone https://github.com/piyush-gambhir/scraping-everything.git
cd scraping-everything
go build -o bin/scrape ./cmd/scrape
```

Many pages need nothing else. Pages that are built by scripts need Chromium or Chrome on the same machine. This command looks for one and tries it:

```bash
bin/scrape doctor
```

### With Docker

The image brings its browsers with it.

```bash
git clone https://github.com/piyush-gambhir/scraping-everything.git
cd scraping-everything
docker build -t scrape .
```

## 2. Read a page

```bash
bin/scrape fetch https://www.iana.org/help/example-domains
```

With Docker:

```bash
docker run --rm --read-only --tmpfs /tmp \
  --security-opt seccomp=docker/seccomp.json \
  scrape fetch https://www.iana.org/help/example-domains
```

[Deploy](deploy.md) explains these options.

You get the page as Markdown. The [command line](cli.md) page shows what else it can do.

## 3. Start the HTTP API

```bash
bin/scrape serve
```

It listens on `127.0.0.1:8080`, so only your own machine can reach it. With Docker, follow [deploy](deploy.md) instead. To let other machines in, read the same page first.

## 4. Call it

```bash
curl http://127.0.0.1:8080/v1/scrape \
  -H "Content-Type: application/json" \
  -d '{ "url": "https://www.iana.org/help/example-domains", "formats": ["markdown"] }'
```

The answer has the content and how it was read:

```json
{
  "ok": true,
  "url": "https://www.iana.org/help/example-domains",
  "final_url": "https://www.iana.org/help/example-domains",
  "status": 200,
  "content_type": "text/html",
  "engine": "http",
  "markdown": "# Example Domains\n\nA number of domains such as ...",
  "attempts": [
    { "engine": "http", "proxied": false, "status": 200, "outcome": "ok" }
  ],
  "error": null
}
```

Some fields are left out here. [Results and errors](results.md) lists them all.

## Next

- [Choose what to return](scrape.md)
- [Call it from TypeScript](typescript.md)
- [Give it to an AI assistant](mcp.md)
