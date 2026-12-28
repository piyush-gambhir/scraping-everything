# Comparing the engines

`bench` reads the public sites in `sites.txt` with plain HTTP, Blood Browser, Chromium and `auto`. It
writes sizes, times and outcomes to `results/`, and no page content.

Blood Browser has had no security audit. Run the comparison in the test image, which holds both browsers
and nothing of yours:

```bash
mkdir -p bench/results
docker build --target test -t scrape-test .
docker run --name scrape-bench --security-opt seccomp=docker/seccomp.json \
  -e SCRAPE_CHROMIUM_NO_SANDBOX=false scrape-test go run ./bench -out /tmp/results
docker cp scrape-bench:/tmp/results/. bench/results/
docker rm scrape-bench
```

Results change from day to day, because the sites do. One run shows a tendency, not a ranking.

## The run of 28 December 2026

32 sites in about two minutes, from a laptop with 5 cores for Docker. The [full table](results/2026-12-28.md)
has every number.

- Plain HTTP read 30 of 32 sites. It got a CAPTCHA page from apnews.com and an empty page from bsky.app.
- Both browsers read all 32, with about the same text. Blood Browser found clearly less on two sites,
  dishoom.com and canada.ca.
- The browsers took the same time in the middle, 3.2 seconds. At its peak one Blood Browser used 725 MB and
  one Chromium 1207 MB. That counts shared memory more than once, which makes Chromium look larger.
- `auto` stayed with plain HTTP 27 times and used Blood Browser 4 times. It never needed Chromium's result. On
  those 4 sites it found much more than plain HTTP, and nowhere less.
- On 6 sites Chromium had at least 25% more text than `auto`. Some of it is a cookie notice. On
  zingermansdeli.com and ikea.com it is real content that arrives late. `auto` does not open a browser for a
  page that already has text, so ask for `"render": "always"` if you need everything.
- patagonia.com showed a maintenance notice to every engine. It counts as read here.

The rule for scripted pages was changed after a first run showed that `auto` missed quotes.toscrape.com/js, so
that site is no longer a fair test of it.
