# Beside other tools

Reads the public pages of `bench/score` with this program, Firecrawl (self-hosted), Crawl4AI and Jina Reader,
and scores all of them in the same way.

```bash
bench/rivals/run.sh
```

It builds our image, starts the others beside it, writes `rivals.md` and `rivals.json` to `bench/results`,
and removes the containers and networks again. The images stay. All 225 pages take about three hours. Needs Docker with 12 GB of memory, 20 GB of
disk and 4 cores. **Do nothing else on the machine meanwhile**, or the times mean little.

| Option | What it does |
| --- | --- |
| `-pages 15 -name trial` | Only 15 pages, always the same random ones. For trying it out, never for publishing |
| `-workers 3` | How many sites are read at once |
| `-pause 3s` | Pause between two reads of a site |
| `-keep /results/keep` | Also writes the answers, to study them. Only for the sites we tune on. They belong to others: keep them out of this repository |
| `RIVALS_OUT=folder` | Where the results go |

`go run ./bench/rivals -print bench/results/rivals.json` prints the tables of an old run again.

## What is measured

The reference, the list of pages and the rules are those of `bench/score`: `compare.go` and `chromium.go` are links to
its files, and a test fails if the few copied functions differ.

- **Text, links, prices.** The share of what a patient Chromium saw on two visits, one before and one after all others.
  A page that should have been read and was not counts as no text. Links and prices only count pages that were read.
- **False success.** The tool says that all is well, but less than half of the text is there, or the page does not exist.
  A tool that hands over an error page and names its status, such as 404, has said that something is wrong.
- **False failure.** The tool gives up on a page that Chromium could read.
- **Not in reference.** Lines that Chromium did not show on either visit. Mostly closed menus and cookie notices.
- **Against ours.** The mean difference in points on the same pages, and the range that 95 of 100 other choices of
  pages would give. **If 0 is in the range, there is no winner.**
- **Main content.** Nobody can say for certain what that is. Here the page says it: what its author put in a `main` element or
  a single `article`, and what stands in menus, headers and footers around it. Other pages do not count.
- **Time** is from the request to the last byte of the answer. **CPU** and **peak memory** are what the kernel counts
  for all containers of a tool during the read, databases and queues too. A tool reads one page at a time.

`markdown.go` turns everybody's Markdown into plain lines and links, ours too, so that a style of writing costs nobody
anything. Descriptions of pictures, numbers of lists and Markdown signs do not count, for or against.

## Settings

Each tool as its own documents recommend it for a whole page as Markdown, plus its nearest equivalent of our `auto` and
`always`. The exact requests are at the end of each result file, taken from the code.

| | Like `auto` | Like `always` | Main content |
| --- | --- | --- | --- |
| Ours | `main_content: false` | and `render: always` | the default |
| Crawl4AI | the default of `/crawl`, a browser | `load`, 3 s more, scroll, frames, shadow roots | `PruningContentFilterLXML`, `fit_markdown` |
| Firecrawl | `onlyMainContent: false` | and `waitFor: 2000` | the default |
| Jina | `X-Respond-With: markdown` | and a browser until the network is quiet, at most 30 s, with shadow roots | the default |

Sources, read on 29 December 2026: Crawl4AI [flattening shadow DOM](https://docs.crawl4ai.com/core/content-selection/),
[lazy loading](https://docs.crawl4ai.com/advanced/lazy-loading/) and [fit Markdown](https://docs.crawl4ai.com/core/fit-markdown/);
Firecrawl [advanced scraping](https://docs.firecrawl.dev/advanced-scraping-guide) and
[self-hosting](https://docs.firecrawl.dev/contributing/self-host); Jina [Reader](https://github.com/jina-ai/reader).

| Image | Version |
| --- | --- |
| `unclecode/crawl4ai` | 0.9.7 of 24 December 2026, the newest release |
| `ghcr.io/firecrawl/firecrawl` | 2.11.989 of 28 December 2026, `latest`. Its guide names 2.11.162 |
| `ghcr.io/firecrawl/playwright-service`, `nuq-postgres` | `latest`, there are no numbers |
| `redis`, `rabbitmq` | 8 on Alpine, 3.13.7 |
| Jina Reader | `r.jina.ai`, whatever runs that day |

`run.sh` pins them by digest. Before a new run, look for newer ones: an old version of a rival is not a fair rival.

## Rules

- `robots.txt` counts for all. A page that is closed to our name, or to `FirecrawlAgent`, `Crawl4AI` or `JinaReader`, is
  read by nobody. A longer pause that a site asks for is kept.
- One read at a time for each site, with a pause after each. That is 14 visits to a page, and none after the site has said 401 or
  429 to the reference.
- No stealth, proxy or CAPTCHA options. Crawl4AI's server is set up to move the mouse like a person, but does not do so for
  requests like ours: its own default, off, comes first.
- Jina only gets the public addresses of the list, without an account or key: 20 reads a minute. It is asked not to
  keep copies. If it stays at its limit, the page is left out for all.
- The others run from their official images, on networks of their own, with no open port, no folder, secret or Docker socket of
  the machine. They can still reach the internet and what your machine offers to its containers.
- Firecrawl is under the AGPL. We run it as it is, and none of its code is here.

## What may favour whom

**Us**

- We wrote the test and tuned our program on two thirds of its sites. The part that was kept aside is the one to look at, and
  `run.sh` puts it first. We have seen its scores before, though.
- The reference is a Chromium with our own user agent, from the same address and of the same version as the one in our image. We
  see a site as it does. Where a site refuses that Chromium, the page is not scored, and a tool that got in gets nothing for it. The
  results list who did, and that list belongs next to the scores.
- Our browser mode scrolls to the end once and reads frames and shadow roots, and the reference was written with that in mind.
- Our main content begins with the `main` element, and that is what the main content is measured by.
- A tool that marks an error only in the status gets the benefit. One that hides it does not.

**The others**

- Our program asks for `robots.txt` before it reads, and the others do not.
- Crawl4AI says that it is Chrome, and Firecrawl picks the name of another real browser for each read. That is how they come. Sites may
  treat them better than us, who say who we are.
- Jina's `auto` pretends to be a browser with `curl-impersonate`.

**Against Jina**

- It reads from its own data centre, not from ours. It may get another language, other prices or a CAPTCHA, and its time has the way to
  it in it. Without a key it has the lowest limits and no frames. **Its numbers say how the free service does from here, not how good its
  code is.** Its open source image, `ghcr.io/jina-ai/reader:oss`, would be the fairer rival, but is not part of this.

**Against Firecrawl**

- Self-hosted, it has no Fire-engine, which its hosted service uses for hard sites, and cannot read frames or shadow roots.
- It is built for many reads at once, with a queue and a dozen processes. One page at a time shows its weight and not its strength.

**Against both that we host**

- They have less memory than their documents give them: 2 GB and not 4 for Crawl4AI, 4 GB in all and not 12 or more for
  Firecrawl. Ours has 2 GB and not 3. "Killed for memory" must be 0, or the run does not count.
- `flatten_shadow_dom` makes Crawl4AI lose some text on pages that show HTML code. We turn it on because it is the way to read
  components, and its row with the default settings is there too.
- Crawl4AI's compose file makes the file system read-only, and then its full Chromium does not start. We give it the folder that it
  misses.

**Everybody**

- "Not in reference" counts lines, and tools break lines in different places.
- One run is one day. Sites change between two reads.
