# Contributing

Contributions are welcome.

## Setup

You need Node 26 (26.15.1 or newer), pnpm 12.30.1, Python 3.14 and
[uv](https://docs.astral.sh/uv/).

```bash
pnpm install
cd apps/api && uv sync
```

See the [README](README.md) for how to run the website and the API.

## Before a pull request

Run the same checks as CI, from the repository root:

```bash
pnpm typecheck
pnpm lint
pnpm build
pnpm test:api
```

The MongoDB test is skipped unless `MONGO_DB_URI` and `MONGO_DB_NAME` are set. CI runs it against a
real MongoDB.

Keep changes focused, and add tests when behaviour changes. Do not commit API keys, cookies or
scraped data.
