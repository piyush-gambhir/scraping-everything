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

With `-keep folder` it also writes the pages to a folder, to study them. They belong to others: keep them out
of this repository.

Results change from day to day, because the sites do. One run shows a tendency, not a ranking.

## The run of 28 December 2026

The list had 32 sites then, read in about two minutes, from a laptop with 5 cores for Docker. The [full table](results/2026-12-28.md)
has every number.

- Plain HTTP read 30 of 32 sites. It got a CAPTCHA page from apnews.com and an empty page from bsky.app.
- Both browsers read all 32, with about the same text. Blood Browser found clearly less on two sites,
  dishoom.com and canada.ca.
- The browsers took the same time in the middle, 3.2 seconds. At its peak one Blood Browser used 725 MB and
  one Chromium 1207 MB. That counts shared memory more than once, which makes Chromium look larger.
- `auto` stayed with plain HTTP 27 times and used Blood Browser 4 times. It never needed Chromium's result. On
  those 4 sites it found much more than plain HTTP, and nowhere less.
- On 6 sites Chromium had at least 25% more text than `auto`. Some of it is a cookie notice. On
  zingermansdeli.com and ikea.com it is real content that arrives late. A [closer look](results/auto-2026-12-29.md)
  changed the rule for the second kind, and found that the first was mostly a notice too. Ask for
  `"render": "always"` if you need everything.
- patagonia.com showed a maintenance notice to every engine. It counts as read here.

The rule for scripted pages was changed after a first run showed that `auto` missed quotes.toscrape.com/js, so
that site is no longer a fair test of it.

# Checking the main content

`bench/content` compares the text we return for a page with the text that a person marked:

```bash
go run ./bench/content
```

The first run downloads the [Web Content eXtraction Benchmark](https://github.com/Murrough-Foley/web-content-extraction-benchmark)
(WCXB) by Murrough Foley to your cache folder, 82 MB, at a fixed commit and with a checksum. It is licensed under
[CC-BY-4.0](https://creativecommons.org/licenses/by/4.0/) and is not part of this repository.

- **Word F1** is the measure of the dataset: the words that both texts share, from 0 to 1.
- **Must be there** is the share of marked snippets of the content that we return, and **must not be there** the
  share of marked snippets of menus, notices and the like. The first should be high, the second low.
- We leave out 145 pages of the test part that repeat pages of the other part, and pages without an address, type or text.
- A third of the sites is kept aside. Change the code with the other part in view (`-worst 10` lists its worst
  pages), and use the part that was kept aside only to see whether the change holds.

The marked text is one opinion on what the main content is. It often leaves out reviews, related products and
sizes, so a product page can be read well and still score 0.5.

`go run ./bench/content -pages folder` looks for the snippets in `content/snippets.txt` in the pages that
`bench -keep` wrote. The [results](results/content-2026-12-29.md) are kept too.
