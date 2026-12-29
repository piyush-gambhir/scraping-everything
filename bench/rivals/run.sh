#!/usr/bin/env bash
# Compares this program with Firecrawl, Crawl4AI and Jina Reader. See README.md.
#   bench/rivals/run.sh [options of the program, such as -pages 15 -name trial]
# RIVALS_OUT is the folder for the results, bench/results if it is not set.
#
# Everything it starts is named se-rivals and is removed at the end, except the images. No port is open to
# anybody, and no container gets a folder, a secret or the Docker socket of this machine.
set -euo pipefail

# Official images, by digest. README.md has their versions and where the settings come from.
crawl4ai=unclecode/crawl4ai@sha256:4164cb5aa9e5541c9ed1ddc68e76080c6faf1224e0f3594fca1aedaaacf7be8c
firecrawl=ghcr.io/firecrawl/firecrawl@sha256:053461b2b10601404a3079ac3cc9270ac10b53a7613c749ae6ba94347c6b57ea
playwright=ghcr.io/firecrawl/playwright-service@sha256:937fd57c1f093a2117d40ce0493bee4c9743ecc37f79564653b67425750903d6
postgres=ghcr.io/firecrawl/nuq-postgres@sha256:c2e33ff3b8d462800132cb4d9d00ea0069fb046784a85b471293931386b35fc5
redis=redis@sha256:7c001f908c1ff6b7cb87fabf75dce17abea4de0f4a4a1e26d94a43a7c2a4ddb2
rabbitmq=rabbitmq@sha256:e582c0bc7766f3342496d8485efb5a1df782b5ce3886ad017e2eaae442311f69

# All containers share these cores. The rivals' memory limits are 6 GB together.
cores=${RIVALS_CORES:-0-3}
name=se-rivals
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
out=${RIVALS_OUT:-$repo/bench/results}
parts=(ours crawl4ai firecrawl playwright postgres redis rabbitmq bench)

if [[ -n $(docker ps -aq --filter "name=^/$name-") ]]; then
  echo "Another run is going on, or was cut off: there are containers named $name-*." >&2
  exit 1
fi
cleanup() {
  for part in "${parts[@]}"; do docker rm -fv "$name-$part" >/dev/null 2>&1 || true; done
  docker network rm "$name" "$name-firecrawl" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker build -t "$name-ours" "$repo"
docker build -t "$name-bench" --build-arg "OURS=$name-ours" -f "$here/Dockerfile" "$repo"
for image in "$crawl4ai" "$firecrawl" "$playwright" "$postgres" "$redis" "$rabbitmq"; do
  docker image inspect "$image" >/dev/null 2>&1 || docker pull -q "$image"
done

secret() { openssl rand -hex 24; }
ours_token=$(secret) crawl4ai_token=$(secret) password=$(secret)
# start part memory network [docker options] image [command]
start() {
  local part=$1 memory=$2 network=$3
  shift 3
  docker run -d --name "$name-$part" --network "$network" --cpuset-cpus "$cores" --memory "$memory" --memory-swap "$memory" \
    --pids-limit 2000 --security-opt no-new-privileges "$@" >/dev/null
}
docker network create "$name" >/dev/null
docker network create "$name-firecrawl" >/dev/null

# As docker-compose.yml has it, with 1 GB less memory.
start ours 2g "$name" --read-only --tmpfs /tmp:size=1g,mode=1777 --cap-drop ALL --security-opt "seccomp=$repo/docker/seccomp.json" \
  -e "SCRAPE_TOKEN=$ours_token" -e GOMEMLIMIT=1000MiB "$name-ours"

# As its docker-compose.yml has it, with half of the memory, and with a folder for .config. Without that folder
# its full Chromium does not start on a read-only file system, and it falls back to the headless shell.
start crawl4ai 2g "$name" --user appuser --shm-size 1g --read-only --cap-drop ALL --tmpfs /tmp \
  --tmpfs /var/lib/redis:uid=999,gid=999,mode=0700 --tmpfs /var/lib/crawl4ai/outputs:uid=999,gid=999,mode=0700 \
  --tmpfs /home/appuser/.crawl4ai:uid=999,gid=999,mode=0700 --tmpfs /home/appuser/.cache/url_seeder:uid=999,gid=999,mode=0700 \
  --tmpfs /home/appuser/.gunicorn:uid=999,gid=999,mode=0700 --tmpfs /home/appuser/.config:uid=999,gid=999,mode=0700 -e "CRAWL4AI_API_TOKEN=$crawl4ai_token" "$crawl4ai"

# As its self-hosting guide has it: the queue on PostgreSQL, no AI, no accounts. Less memory.
start redis 128m "$name-firecrawl" "$redis" redis-server --bind 0.0.0.0
start rabbitmq 384m "$name-firecrawl" "$rabbitmq"
start postgres 384m "$name-firecrawl" -e POSTGRES_USER=postgres -e "POSTGRES_PASSWORD=$password" -e POSTGRES_DB=postgres "$postgres"
start playwright 1g "$name-firecrawl" --cap-drop ALL --tmpfs /tmp/.cache:noexec,nosuid,size=1g -e PORT=3000 -e MAX_CONCURRENT_PAGES=10 "$playwright"
# Asked as its own user: as root, the question could write a cookie that the server then cannot read.
for try in {1..60}; do
  sleep 2
  docker exec -u rabbitmq "$name-rabbitmq" rabbitmq-diagnostics -q check_running >/dev/null 2>&1 &&
    docker exec "$name-postgres" pg_isready -q -U postgres && break
  if [[ $try == 60 ]]; then
    echo "RabbitMQ or PostgreSQL does not start." >&2
    exit 1
  fi
done
start firecrawl 2200m "$name-firecrawl" --ulimit nofile=65535 -e HOST=0.0.0.0 -e PORT=3002 -e WORKER_PORT=3005 -e ENV=local \
  -e USE_DB_AUTHENTICATION=false -e "REDIS_URL=redis://$name-redis:6379" -e "REDIS_RATE_LIMIT_URL=redis://$name-redis:6379" \
  -e "PLAYWRIGHT_MICROSERVICE_URL=http://$name-playwright:3000/scrape" -e "NUQ_RABBITMQ_URL=amqp://$name-rabbitmq:5672" \
  -e POSTGRES_USER=postgres -e "POSTGRES_PASSWORD=$password" -e POSTGRES_DB=postgres -e "POSTGRES_HOST=$name-postgres" -e POSTGRES_PORT=5432 \
  -e NUM_WORKERS_PER_QUEUE=8 -e CRAWL_CONCURRENT_REQUESTS=10 -e MAX_CONCURRENT_JOBS=5 -e BROWSER_POOL_SIZE=5 \
  -e HARNESS_STARTUP_TIMEOUT_MS=240000 "$firecrawl"
docker network connect "$name" "$name-firecrawl"

ids() { # the containers of a tool, as JSON
  local list=()
  for part in "$@"; do list+=("\"$(docker inspect -f '{{.Id}}' "$name-$part")\""); done
  (IFS=,; echo "[${list[*]}]")
}
sizes() { # the images of a tool, as JSON
  local list=()
  for image in "$@"; do
    # "docker image ls" writes the size on disk for people: 1.19GB.
    local disk
    disk=$(docker image ls --format '{{.Size}}' "$image" | head -1 | awk '{ n = $1 + 0; if (/GB/) n *= 1e9; else if (/MB/) n *= 1e6; else if (/kB/) n *= 1e3; printf "%.0f", n }')
    list+=("{\"name\":\"$image\",\"size\":$(docker image inspect -f '{{.Size}}' "$image"),\"disk\":${disk:-0}}")
  done
  (IFS=,; echo "[${list[*]}]")
}
setup=$(printf '{"tokens":{"ours":"%s","crawl4ai":"%s"},"containers":{"ours":%s,"crawl4ai":%s,"firecrawl":%s},"images":{"ours":%s,"crawl4ai":%s,"firecrawl":%s}}' \
  "$ours_token" "$crawl4ai_token" "$(ids ours)" "$(ids crawl4ai)" "$(ids firecrawl playwright postgres redis rabbitmq)" \
  "$(sizes "$name-ours")" "$(sizes "$crawl4ai")" "$(sizes "$firecrawl" "$playwright" "$postgres" "$redis" "$rabbitmq")")

# It sees the counters of all control groups, read-only. That is how it knows what the others use.
if ! docker run --name "$name-bench" --network "$name" --cpuset-cpus "$cores" --memory 3g --memory-swap 3g --cgroupns host --cap-drop ALL \
  --security-opt no-new-privileges --security-opt "seccomp=$repo/docker/seccomp.json" -e "RIVALS=$setup" "$name-bench" "$@"; then
  for part in ours crawl4ai firecrawl playwright; do echo "== $part"; docker logs --tail 25 "$name-$part" 2>&1 | cut -c1-300; done >&2
  exit 1
fi
mkdir -p "$out"
docker cp "$name-bench:/results/." "$out/"
