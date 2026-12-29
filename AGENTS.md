# Notes for agents

- `docs/design.md` is the contract. Change it in the same commit as the behaviour it describes.
- Default branch: `main`. Merging does not publish anything. Pushing a `v*` tag publishes images and
  binaries, so tag only when the owner asks.
- The old static website is still live on Cloudflare at `projects.piyushgambhir.com/scraping-everything`.
  It is no longer in this repository and is not deployed from here. Do not touch it, or any other
  Worker on that domain.
- Never bypass commit signing or hooks.

## Go

- Every connection to a page goes through `internal/netguard`. Do not add an `http.Client` that does
  not. The exceptions are the operator's own proxy and the model providers.
- Tests never use the internet. They send public-looking names to local servers through the guard's
  `Resolver` and `Dial` fields.
- `openapi.json` is generated from the Go types: `go test ./internal/server -run TestOpenAPI -update`.
- Never run Blood Browser directly on your own machine. It is unaudited. Use the Docker test image:
  `docker build --target test -t scrape-test . && docker run --rm --network none scrape-test`.
