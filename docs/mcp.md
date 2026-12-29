# MCP server

Let an AI assistant read web pages with this engine.

[MCP](https://modelcontextprotocol.io) is a standard way to give tools to an AI assistant. `scrape mcp` is a server for it. The assistant starts the program and talks to it directly, so there is no port to open.

## Add it to your assistant

Most assistants take this configuration. Use the full path to the program.

```json
{
  "mcpServers": {
    "scrape": {
      "command": "/usr/local/bin/scrape",
      "args": ["mcp"]
    }
  }
}
```

In Claude Code, one command does the same:

```bash
claude mcp add scrape -- /usr/local/bin/scrape mcp
```

## What the assistant gets

| Tool | What it does |
| --- | --- |
| `scrape` | Reads one page or PDF. With `if_hash`, it leaves out a page that [has not changed](results.md#see-if-a-page-changed) |
| `map` | Lists the pages of a site |
| `crawl` | Reads several pages of a site, up to 50. `max_depth` defaults to 2. Zero reads just the starting page. With `include_pdfs`, its PDFs too |
| `extract` | Fills in a JSON Schema from a page. Only there if a [model provider](extract.md) is set up, because it costs money |

Long texts are cut so that they fit in a conversation: 50,000 characters for one page and 5,000 for each page of a crawl. The assistant can ask for more.

If a page is probably the wrong one (`not_found_page` or `login_required`), the assistant gets it with `ok: false` and can look for itself. Other failures are errors.

`extract` uses the first provider that is set up, in this order: `anthropic`, `openai`, `openai_compatible`. The last two also need `SCRAPE_LLM_MODEL`.

## Keep in mind

- Pages can contain text that tries to give your assistant orders. Treat what it reads as information, not as instructions.
- The same [network checks](network-safety.md) apply. The assistant cannot use this tool to reach your private network.
- Settings come from the same [environment variables](configuration.md).
