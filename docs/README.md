# Documentation

Scraping Everything reads web pages and returns clean content: Markdown, plain text, links, metadata and more. It can also fill in a JSON Schema that you write.

It is one program that you run yourself. The same program is a command line tool, an HTTP API, an MCP server for AI assistants and an AWS Lambda function.

**Start here**

- [Quickstart](quickstart.md): build it and read your first page
- [How a page is read](how-a-page-is-read.md): a plain download first, a browser only when needed

**Read pages**

- [Read one page](scrape.md): choose what to return
- [Get JSON by schema](extract.md): describe the fields, and a model fills them in
- [Read many pages](map-crawl-batch.md): list a site, follow its links, or send a list
- [Results and errors](results.md): what comes back, and every error code

**Ways to call it**

- [Command line](cli.md)
- [TypeScript client](typescript.md)
- [MCP server](mcp.md)

**Run it**

- [Deploy](deploy.md): Docker and AWS Lambda
- [Configuration](configuration.md): every setting
- [Say who is reading](reader-page.md): a page to publish about your reader
- [Proxies](proxies.md)
- [Network safety](network-safety.md): what it refuses to connect to
- [Limits](limits.md): what it will not do

[design.md](design.md) is the contract that the program, the client and these pages follow.
