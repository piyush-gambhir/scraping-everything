# The Scraping Project

Monorepo for the Intelligent Web Scraping Platform.

```
apps/
  api/   FastAPI — LLM-powered scraping, batch jobs, webhooks, billing
  web/   Next.js 15 — operator dashboard (jobs, schemas, audit logs)
```

The web app is a [pnpm workspace](https://pnpm.io/workspaces) member; the API is a Python [uv](https://docs.astral.sh/uv/) project with its own `pyproject.toml`.

## Setup

```bash
# Frontend deps (from repo root)
pnpm install

# Backend deps
cd apps/api && uv sync
```

Copy env templates before running either app:

```bash
cp apps/api/.env.example apps/api/.env
cp apps/web/.env.example apps/web/.env   # if present
```

## Develop

```bash
pnpm dev:api    # FastAPI on :8000 (needs Redis; see apps/api README)
pnpm dev:web    # Next.js on :3000
```

Run both for the full dashboard experience. API docs: http://localhost:8000/docs

## Docker (API stack)

From `apps/api`:

```bash
make up         # postgres, redis, prometheus, grafana + API
make start-dev  # local uvicorn with reload (no Docker for the app itself)
```

## Deploy

Manual deploy scripts (also wired as disabled-by-default GitHub Actions):

```bash
pnpm deploy:api production   # Docker Hub — apps/api
pnpm deploy:web production   # Vercel — apps/web
```

See `apps/api/.env.deploy.example` and `apps/web/.env.deploy.example`.

## History

Git history from the original `the-scraping-project` (API) and `the-scraping-project-fe` (web) repos is preserved under `apps/api` and `apps/web`.