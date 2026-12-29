# Deploy

Run your own copy, on a server with Docker or on AWS Lambda.

## Before you start

- **Set a token.** Anyone who can call the API can make your server read pages, and spend your proxy and model budget. Without a token, the server only listens on its own machine.
- **Put HTTPS in front.** The API itself speaks plain HTTP. Use a load balancer or a reverse proxy such as Caddy, or keep the API inside a private network.
- **Say who you are.** Publish [a page about your reader](reader-page.md) and name it in `SCRAPE_USER_AGENT`. The built-in name links to this project, which does not know who runs a copy.
- **Pin the version.** Build from a commit or tag that you have tested, and update on purpose.

## Docker

Get the code and make a token:

```bash
git clone https://github.com/piyush-gambhir/scraping-everything.git
cd scraping-everything
echo "SCRAPE_TOKEN=$(openssl rand -hex 32)" > .env
```

Build and start it:

```bash
docker compose up -d --build
```

The image has the program, Chromium and Blood Browser. `docker-compose.yml` starts it with few rights: it cannot write files outside `/tmp`, does not run as root, and only this machine can reach port 8080. Change `ports` when HTTPS is in front.

Without Compose, the same is:

```bash
docker build -t scrape .
docker run -d --name scrape --restart unless-stopped --env-file .env \
  --read-only --tmpfs /tmp:size=1g,mode=1777 --memory 5g --pids-limit 1000 --env GOMEMLIMIT=1500MiB \
  --cap-drop ALL --security-opt no-new-privileges:true \
  --security-opt seccomp=docker/seccomp.json \
  -p 127.0.0.1:8080:8080 scrape
```

`docker/seccomp.json` lets Chromium use its own sandbox, which Docker's default rules block.

Check it:

```bash
curl http://127.0.0.1:8080/healthz

source .env
curl http://127.0.0.1:8080/v1/scrape \
  -H "Authorization: Bearer $SCRAPE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "url": "https://example.com" }'
```

To check the browsers and the settings:

```bash
docker compose exec scrape scrape doctor
```

Put model keys and the proxy address in `.env` too. For other [settings](configuration.md), add lines under `environment` in `docker-compose.yml`.

### Memory

The limits add up to what the container may take. These are the most that each part takes with the default settings:

| Part | Most |
| --- | --- |
| The program, with the pages and results that it holds: `GOMEMLIMIT` | 1.5 GB |
| The work on ordinary pages, and two workers that wait for the next PDF: 64 MB for each of `SCRAPE_CONCURRENCY` | 0.5 GB |
| The work on large pages and PDFs: 192 MB for each of `SCRAPE_CONCURRENCY`, and 1 GB at least | 1.5 GB |
| Browsers: about 700 MB for a heavy page, for each of `SCRAPE_BROWSERS` | 1.4 GB |
| The files of the browsers in `/tmp` | 0.1 GB |
| **Together** | **5 GB, which is the limit** |

Ordinary pages take much less. The first three parts are held to their limit: pages with some hundred thousand links wait for each other, and so do PDFs, which count as 448 MB each. Three PDFs are read at once with these settings, and most take less than a second. Browsers are not held to theirs. If a page makes one take too much, the system ends that browser or some work on a page, which is done again, and the program goes on.

The sum is for the worst case. On 29 December 2026, eight reads at once of pages with 200,000 links and of PDFs, with ordinary and browser reads beside them, took 1.3 GB at their peak on 4 processors, and none failed.

For 3 GB, set `SCRAPE_CONCURRENCY=4`, `SCRAPE_BROWSERS=1` and `GOMEMLIMIT=900MiB`. That is 0.9 GB for the program, 1.25 GB for the work on pages and PDFs, two of those at once, and 0.8 GB for the browser and its files. If you change one of them, do the sum again.

### Watch it

| Address | Use |
| --- | --- |
| `/healthz` | The program is running |
| `/readyz` | It can take more work. It says `busy` when it is full or stopping |
| `/metrics` | Numbers for Prometheus. Needs the token |
| `/openapi.json` | A description of the API |

When you stop the container, the API gives running reads 20 seconds to finish. Docker only waits 10 seconds, so use `docker compose stop -t 25`.

## AWS Lambda

Lambda is a good fit for reads that come now and then. Each call returns at most 6 MB, and `crawl` and `batch` return all their pages at the end.

Build the Lambda image and push it to your own ECR repository. Replace the parts in capitals:

```bash
docker build --platform linux/arm64 --provenance=false \
  -t ACCOUNT.dkr.ecr.REGION.amazonaws.com/scrape:v1 -f Dockerfile.lambda .
docker push ACCOUNT.dkr.ecr.REGION.amazonaws.com/scrape:v1
```

Create the function:

```bash
aws lambda create-function \
  --function-name scrape \
  --package-type Image \
  --code ImageUri=ACCOUNT.dkr.ecr.REGION.amazonaws.com/scrape:v1 \
  --role arn:aws:iam::ACCOUNT:role/ROLE \
  --architectures arm64 \
  --memory-size 3072 \
  --timeout 180 \
  --environment 'Variables={SCRAPE_CHROMIUM_NO_SANDBOX=true,SCRAPE_CONCURRENCY=4,SCRAPE_BROWSERS=1}'
```

Chromium's own sandbox cannot run on Lambda, so it is turned off here. Lambda keeps your function apart from others, but a page that breaks out of the browser could reach the function's memory and its role. That is one more reason to give the role as little as possible.

The role needs no more than permission to write logs.

The function timeout has to be longer than `timeout_ms`, and longer again for `extract`, which gives the model up to 2 minutes.

Call it with the path and body of an [API request](scrape.md):

```bash
aws lambda invoke --function-name scrape \
  --cli-binary-format raw-in-base64-out \
  --payload '{ "path": "/v1/scrape", "body": { "url": "https://example.com" } }' \
  answer.json
```

There is no token here: AWS decides who may call the function. A refused request comes back as `{"status": 400, "error": {...}}`.

From TypeScript, use the client's [Lambda transport](typescript.md#call-aws-lambda-directly).
