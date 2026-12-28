# @scraping-everything/web

The Scraping Everything website, docs and dashboard. Next.js App Router, Tailwind CSS and Fumadocs.

```
app/(website)          landing page and docs, with their own styles (website.css)
app/(console)/(app)    dashboard
app/(console)/(auth)   sign-in screens (preview only, not connected to an auth provider)
content/docs           docs pages (MDX)
```

From the repository root:

```bash
pnpm install
pnpm dev:web      # http://localhost:3000
pnpm typecheck
pnpm lint
pnpm build:web
```

To open the dev server from another machine, list its hosts in `apps/web/.env.local`:

```bash
DEV_ORIGINS=100.64.0.1,my-laptop
```
