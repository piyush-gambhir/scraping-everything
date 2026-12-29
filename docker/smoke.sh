#!/usr/bin/env bash
# Checks the two images. Usage: docker/smoke.sh SERVER_IMAGE LAMBDA_IMAGE
# The containers read a page from a small web server beside them, on a network whose addresses look
# public. Nothing is read from the internet.
set -euo pipefail

server=$1
lambda=$2
here=$(cd "$(dirname "$0")" && pwd)
name=scrape-smoke-$$
containers=()

cleanup() {
  for c in "${containers[@]}"; do docker rm -f "$c" >/dev/null; done
  docker network rm "$name" >/dev/null
  docker image rm "$name" >/dev/null 2>&1 || true
}
expect() { # what, text, answer
  if [[ $3 != *"$2"* ]]; then
    echo "FAILED: $1: $3"
    exit 1
  fi
  echo "ok   $1"
}
# A read-only container without capabilities, as docker-compose.yml has it.
strict=(--read-only --tmpfs /tmp:mode=1777 --cap-drop ALL --security-opt no-new-privileges)
sandbox=(--security-opt "seccomp=$here/seccomp.json")

docker network create --subnet 11.22.33.0/24 "$name" >/dev/null
trap cleanup EXIT

page='<title>App</title><div id="root"></div><script>document.getElementById("root").textContent = "Fresh bread, read by a script"</script>'
containers+=("$(docker run -d --network "$name" --network-alias site.example busybox:1.37 \
  sh -c "mkdir /www && echo '<h1>Bakery</h1><p>Fresh bread every morning.' > /www/plain.html && echo '$page' > /www/app.html && httpd -f -p 80 -h /www")")

notices() { # image
  for file in LICENSE THIRD_PARTY_NOTICES; do
    expect "holds $file" same "$(docker run --rm --network none --entrypoint cat "$1" "/usr/share/doc/scrape/$file" | cmp - "$here/../$file" 2>&1 && echo same)"
  done
}

ready() { # image
  expect 'has the PDF parser ready, which only root can change' 'root 644' \
    "$(docker run --rm --network none --entrypoint sh "$1" -c 'find /usr/local/share/scrape/pdfium -type f -size +10M -exec stat -c "%U %a" {} +')"
}

echo "== $server"
notices "$server"
ready "$server"
expect 'both browsers start, with the sandbox on' 'sandbox    on' \
  "$(docker run --rm --network none "${strict[@]}" "${sandbox[@]}" "$server" doctor)"
expect 'does not listen without a token' 'SCRAPE_TOKEN must be set' "$(docker run --rm "${strict[@]}" "$server" 2>&1 || true)"

api=$(docker run -d --network "$name" -p 127.0.0.1::8080 -e SCRAPE_TOKEN=smoke-token "${strict[@]}" "${sandbox[@]}" "$server")
containers+=("$api")
address=http://$(docker port "$api" 8080)
for _ in $(seq 50); do curl -fs "$address/readyz" >/dev/null 2>&1 && break; sleep 0.2; done
call() { curl -sS -m 60 -H 'Content-Type: application/json' -H "Authorization: Bearer $1" -d "$3" "$address$2"; }
expect 'asks for the token' '"unauthorized"' "$(call wrong /v1/scrape '{}')"
expect 'reads a page' '# Bakery\n\nFresh bread' "$(call smoke-token /v1/scrape '{"url":"http://site.example/plain.html"}')"
for engine in blood chromium; do
  body='{"url":"http://site.example/app.html","engine":"'$engine'"}'
  expect "reads a scripted page with $engine" 'read by a script' "$(call smoke-token /v1/scrape "$body")"
  body='{"url":"http://169.254.169.254/","engine":"'$engine'"}'
  expect "refuses a private address with $engine" '"address_not_allowed"' "$(call smoke-token /v1/scrape "$body")"
done
expect 'crawls' '"summary"' "$(call smoke-token /v1/crawl '{"url":"http://site.example/plain.html"}')"
expect 'does not run as root' 'uid=10001' "$(docker exec "$api" id)"
for pid in $(docker exec "$api" sh -c 'for p in /proc/[0-9]*; do case "$(cat $p/comm)" in scrape|exe) echo ${p#/proc/} ;; esac; done'); do
  expect "hides the environment of process $pid" 'Permission denied' "$(docker exec "$api" cat "/proc/$pid/environ" 2>&1 || true)"
done
if docker logs "$api" 2>&1 | grep -q smoke-token; then expect 'keeps the token out of the log' never 'it is there'; fi
docker stop -t 15 "$api" >/dev/null
expect 'stops cleanly' 'exit 0' "exit $(docker inspect -f '{{.State.ExitCode}}' "$api")"

echo "== $lambda"
notices "$lambda"
ready "$lambda"
# AWS's emulator stands in for Lambda.
docker build -q -t "$name" - >/dev/null <<EOF
FROM $lambda
ARG TARGETARCH
ADD --checksum=sha256:65ade4687c22c308ff7acac6974d088d8aafaadea59e61985a083bad86f921d2 --chmod=755 https://github.com/aws/aws-lambda-runtime-interface-emulator/releases/download/v1.38/aws-lambda-rie-arm64 /rie-arm64
ADD --checksum=sha256:5ccd1df155e92aa3eb055e60fba492afdebf424626a7983b13a39aa5c2b71616 --chmod=755 https://github.com/aws/aws-lambda-runtime-interface-emulator/releases/download/v1.38/aws-lambda-rie-x86_64 /rie-amd64
RUN ln -s "/rie-\$TARGETARCH" /rie
ENTRYPOINT ["/rie", "/usr/local/bin/scrape", "lambda"]
EOF
fn=$(docker run -d --network "$name" -p 127.0.0.1::8080 --read-only --tmpfs /tmp:mode=1777 \
  -e SCRAPE_CHROMIUM_NO_SANDBOX=true "$name")
containers+=("$fn")
address=http://$(docker port "$fn" 8080)
sleep 1
invoke() { curl -sS -m 60 -d "$1" "$address/2015-03-31/functions/function/invocations"; }
expect 'reads a page' '# Bakery\n\nFresh bread' "$(invoke '{"path":"/v1/scrape","body":{"url":"http://site.example/plain.html"}}')"
for engine in blood chromium; do
  body='{"path":"/v1/scrape","body":{"url":"http://site.example/app.html","engine":"'$engine'"}}'
  expect "reads a scripted page with $engine" 'read by a script' "$(invoke "$body")"
done
expect 'returns a stream as a list' '[{"index":' "$(invoke '{"path":"/v1/batch","body":{"urls":["http://site.example/plain.html"]}}')"
expect 'explains a bad request' '"status":400' "$(invoke '{"path":"/v1/scrape","body":{"link":"x"}}')"
echo 'All good.'
