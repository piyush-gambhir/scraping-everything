# Scoreboard: how much of a page comes back

`bench/score` reads the 225 pages of [score/sites.txt](score/sites.txt) with plain HTTP, Blood Browser, Chromium and `auto`, and compares
each read with what a visitor sees. The pages are of small and local businesses on many site builders, shops, clinics,
restaurants, schools, travel and visa sites, governments, docs, news and apps, in several languages.

What a visitor sees is what a patient Chromium shows. It has its own driver and rules, loads the images, goes down the page like a
reader, and asks for every text whether it can be seen, also in frames and shadow roots. It leaves out cookie notices, and
frames with adverts, chats, videos, maps and CAPTCHAs. It visits each page twice, and only what was there both times counts.

- **Text, links, prices** are the shares of the reference's blocks of text, links and amounts that came back. A page that failed, and
  should not have, counts as 0.
- **False success** is a read that says `ok` with less than half of the text, or for an address that does not exist (`gone`).
- **False failure** is an error for a page that the reference could read.
- **Not in reference** is the share of our lines that the reference did not see. That is cookie notices, closed menus and answers, which we
  keep on purpose, and what should have stayed hidden.
- A third of the sites is **kept aside**, by a hash of the name. Change the code with the others in view, and look at those kept aside only as a
  number at the end. `-keep` writes the pages of the others only.

Only one page of a host is read at a time. robots.txt is respected, the user agent is ours, and a site that refuses the first
read is not asked again by the reference or another engine. Run it in the test image:

```bash
docker build --target test -t scrape-test .
docker run --init --name scrape-score --shm-size 1g --security-opt seccomp=docker/seccomp.json -e SCRAPE_CHROMIUM_NO_SANDBOX=false \
  scrape-test sh -c 'go build -o /tmp/scrape ./cmd/scrape && go run ./bench/score -scrape /tmp/scrape -out /tmp/results'
docker cp scrape-score:/tmp/results/. bench/results/
docker rm scrape-score
```

`-before` names an older program, which then reads every page on the same visit. `-only text,text` reads the addresses with one of
these texts.

## The runs of 28 and 29 December 2026

The first run is [before](results/score-2026-12-28.md) the work on frames, components, late content and plain reads, and the last is
[after](results/score-2026-12-29.md) it. In the last run, the older program read every page on the same visit, and those are the numbers here.

| | Text before | after | False success before | after | 90% s before | after |
|---|---|---|---|---|---|---|
| `auto`, 151 pages to tune on | 88.5% | 92.2% | 7 | 3 | 3.9 | 5.3 |
| `auto`, 74 kept aside | 91.5% | 92.5% | 3 | 3 | 5.3 | 4.7 |
| Chromium, to tune on | 93.3% | 97.0% | 3 | 0 | 10.2 | 7.6 |
| Chromium, kept aside | 95.2% | 98.3% | 2 | 1 | 9.4 | 7.6 |

- **The browser reads improved as much on the sites kept aside as on the others.** The rules on when to open a browser did not: they gain 3.7 points on the
  sites that we looked at, and 1 on the others.
- **A plain read has 83 to 87% of the text on average**, and nothing in the HTML of most of the others says that something is missing. `"render": "always"` is the way to
  get 97 to 98%, at about six times the processor time.
- **`auto` takes 0.35 seconds of processor time a page instead of 0.24**, and opens a browser on 53 pages instead of 24.
- One page in six (34 of 213) could not be read at all, because the site refused us, asked for proof of a person, or had no robots.txt that could be read. The reference stays away
  from those, so nobody knows what was missed.
- One day is one day. Five shops on Shopify answered "too many requests" to their first visitor.

## The run of 31 December 2026

This is about pages that came back without a part of them and did not say so. A new rule opened a browser for pages with [empty places](../docs/design.md#empty-places).

**It did not hold up on pages that nobody had looked at, so it is off now**, and `fill_gaps` turns it on. We picked [75 pages](score/fresh.txt) of WCXB by a hash, none of a site that the rules
were made on or tested with, and [read them](results/score-fresh-2026-12-31.md) once with the final program and `fill_gaps`, and with v0.3.0 on the same visit:

| Pages that both programs read | Text before | after | Points | Links |
|---|---|---|---|---|
| 52 fresh ones | 92.4% | 92.5% | **0.1** | 0.6 |
| 58 kept aside, in the run below | | | 1.7, 0.7 of them from one site | |

On the fresh pages, `auto` opened a browser for 17 instead of 15 of the 75. One page gained 22 points. One lost 27: it had less text in Chromium too. Chromium by itself had 96.7%. Processor time was
0.67 seconds a page after 0.59, and the slowest tenth took 8.4 seconds after 6.5. That does not pay for the cost.

What stays in any case: contents of closed `details` in Blood Browser, more patience with a page that shows nothing new, warnings, and `content_hash` and `etag` for pages with empty places.

### The run on the known sites

The [run](results/score-2026-12-31.md) has the older program (v0.3.0) on the same visit, and the rule turned on.

| `auto` | Text before | after | Links before | after | Below 90% before | after, of them without a warning | False success before | after | Browser used before | after | Median s | 90% s |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 151 pages to tune on | 90.3% | 93.2% | 93.5% | 95.1% | 26 | 17, 13 | 3 | 3 | 30 | 54 | 1.2 to 2.3 | 4.4 to 8.7 |
| 74 kept aside | 92.1% | 93.9% | 92.5% | 93.9% | 12 | 9, 9 | 4 | 3 | 21 | 30 | 1.2 to 1.5 | 5.0 to 9.2 |

On the pages to tune on, one site asked only the older program for proof of a person. Without that page and other failures, the text went from 92.0% to 94.1%, and on those kept
aside from 92.1% to 93.9%. A page took 0.68 seconds of processor time instead of 0.29, and 1.58 in Chromium with `"render": "always"`, which has 97 to 98% of the text.

- **[Empty places](../docs/design.md#empty-places) opened a browser** on 30 pages more that both programs could read. 15 of them had at least 2 points more text then, and one had less.
- **One thing was taken out after the run.** When Blood Browser showed no more than the plain read, Chromium had a look too. That was so on 19 pages and brought nothing. Eight of them are kept aside, so those had a part in this decision. So the times and
  the processor time above are higher than they are now: by about 0.13 seconds of processor time a page.
- **The warning `may_need_browser`** says little when `auto` gives it: those 10 pages had 98% of their text. With `render: never` it says more. The 83 plain reads with it had 82%
  of the text, and the 73 without it 93%.
- **What is still missed** has no sign in the HTML, comes by a clock, or is in a frame that we may not read. One page in Blood Browser (bsky.app) lacked most of its text because its site
  did not send the data, and it said so. Another (a salon on Wix) lacked a frame and did not.
- [Why pages lacked something](results/missing-2026-12-31.md), sorted by cause.

Each full run asks 225 pages for six to eight reads. Do it when there is something to compare.

# Load test: what a read costs

`bench/load` reads pages from this machine only, so it can be repeated. It reports processor time with every process of the
program, memory with shared pages counted once (PSS), waiting time, and how often the same page fails, lacks something or comes back
different. The pages are generated: plain ones, and ones that load late, on scroll, in components or in frames. We made them ourselves, so they show what broke, and not how
well we do on the web.

```bash
docker run --rm --init --network none --shm-size 1g --user 0 --cap-add SYS_PTRACE --security-opt seccomp=docker/seccomp.json \
  -e SCRAPE_CHROMIUM_NO_SANDBOX=false -e HOME=/tmp scrape-test \
  sh -c 'go build -o /tmp/scrape ./cmd/scrape && chmod 755 /tmp/scrape && go run ./bench/load -scrape /tmp/scrape'
```

The [results](results/load-2026-12-29.md) of 29 December 2026 compare before and after, and so do [those of 31 December](results/load-2026-12-31.md).

- `-engines` also takes `batch` and `crawl`, which read all plain pages with one request, and `pdf`.
- `-parts` also shows the processor time of the program, its page workers and each process of the browser.
- `-archive file` reads the 2008 recorded pages of WCXB instead, and `-first 100` only so many of them. `go run ./bench/content` downloads
  that file. Without a network, a browser gets no stylesheets, scripts or pictures for them.
- `-keep folder` writes what came back, to compare two programs page by page.

Until 29 December 2026 the test also counted its own processor time and memory, when a shell had started it. So the numbers of that day are too
high for small pages, before and after alike.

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
