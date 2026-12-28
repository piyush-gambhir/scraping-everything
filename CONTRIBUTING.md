# Contributing

Contributions are welcome. Keep changes small, and add tests when behaviour changes. Do not commit API keys,
cookies or content from other people's sites.

[docs/design.md](docs/design.md) is the contract between the engine, the client and the docs. If a change
goes against it, change it in the same pull request and say why.

## Engine

You need Go 1.27.5 or newer. An older Go 1.21+ downloads it by itself.

```bash
go build -o bin/scrape ./cmd/scrape
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go test -race ./...
```

The tests never use the internet. Those that need Chromium look for it in the usual places, and skip if it is
not there. They run in the full browser too, if Playwright has installed one or `SCRAPE_TEST_FULL_CHROMIUM` names
one. Those for Blood Browser skip unless `SCRAPE_BLOOD_PATH` is set. Please do not set it on your own
machine, because Blood Browser is unaudited. This runs every test with both browsers in a container without a
network:

```bash
docker build --target test -t scrape-test .
docker run --rm --network none scrape-test
```

If you change how Chromium is started, also run the WebRTC tests with a network that leads nowhere. Without any
network, full Chromium does not try WebRTC, and the test proves less:

```bash
docker network create --internal nowhere
docker run --rm --network nowhere scrape-test go test -run 'WebRTC|Canary' -v ./internal/browser
```

To check the images:

```bash
docker build -t scrape .
docker build -t scrape-lambda -f Dockerfile.lambda .
docker/smoke.sh scrape scrape-lambda
```

Some files are written by tests. After a change to the API types, or to the Markdown output:

```bash
go test ./internal/server -run TestOpenAPI -update
go test ./internal/page -run TestMarkdown -update
```

## TypeScript client

You need the Node version in `.nvmrc` and pnpm.

```bash
pnpm install
pnpm --filter @scraping-everything/client typecheck
pnpm --filter @scraping-everything/client test
```

## Releases

Pushing a tag such as `v1.2.3` runs all of CI, and then publishes the images to GHCR and the binaries to a GitHub release. Only the
owner does this.
