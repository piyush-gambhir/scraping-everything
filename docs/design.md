# Design

Scraping Everything reads web pages safely and returns clean content. One Go program is the command
line, HTTP API, MCP server and AWS Lambda function. It keeps no accounts, database or customer data:
each product runs its own pinned copy with its own proxy account and keys.

This file is the contract. The engine, TypeScript client and docs must agree with it.

## Languages

| Part | Language | Why |
| --- | --- | --- |
| Engine, CLI, API, MCP, Lambda | Go | One small static binary, cheap concurrency, and full control of every outgoing connection |
| Client library | TypeScript | The products that call it are TypeScript |
| Docs | Markdown | They are read where the code is |

## Layout

    cmd/scrape/            the program: fetch, extract, map, crawl, batch, serve, mcp, lambda, doctor
    scrape/                public Go package: Scraper, Request, Result, errors
    download/              public Go package: one guarded question to one address, for programs that need no more
    htmlpage/              public Go package: facts from HTML that the caller has, and the details format
    weburl/                public Go package: addresses as browsers read them
    internal/netguard/     which addresses may be reached; guarded dialer
    internal/egress/       loopback proxy that every browser must use
    internal/fetch/        plain HTTP reads
    internal/body/         compression and character encodings
    internal/browser/      DevTools driver; Blood Browser and Chromium launchers and pool
    internal/robots/ internal/sitemap/ internal/pace/
    internal/page/         HTML to content
    internal/pdf/          PDF files to HTML
    internal/detect/       "needs a browser" and "blocked" decisions
    internal/worker/       the work on a page, in a child process that can be stopped
    internal/crawl/ internal/llm/ internal/server/ internal/mcp/
    internal/fault/        error codes, shared by every layer
    internal/schema/       Go types as JSON Schema, for openapi.json and MCP
    internal/testnet/      a pretend internet for the tests
    clients/typescript/    @scraping-everything/client, no runtime dependencies
    docs/                  the guide, and this file
    bench/                 scoreboard on real sites, load test on this machine, and a score of the main content
    docker/                seccomp profile and smoke test for the images

Add an internal package only when it has a job. Prefer the standard library, then the listed
dependencies: goquery, html-to-markdown v2, go-readability v2, the official MCP Go SDK and its JSON Schema
package, aws-lambda-go, the official Anthropic and OpenAI Go SDKs, brotli and zstd decoders,
go-pdfium with wazero, golang.org/x/net. The browsers need so few DevTools commands that the driver is our own. So is the
robots.txt matcher, which follows RFC 9309: `%2F` in a path is not `/`, and `%26` is not `&`.

## How a page is read (`render: auto`)

1. Check the URL, then robots.txt. A refusal ends the read with `robots_disallowed`.
2. Plain HTTP download.
3. If the page is a scripted shell or only sends the reader on with a meta refresh (another address, and less than 300 characters), open it in a browser:
   Blood Browser if it is turned on, else Chromium. A shell has scripts, and very little text with few or no
   links, or a frame that a reader may see, or less than 1300 characters for 20 scripts or more, or less than 500 characters besides links and menus, or little text while it hides more than twice as much, or at least five
   empty boxes ("skeletons", "placeholders") that keep the place of what a script will bring, or at least 15 kinds of elements of the site's own (`<shop-card>`), because their text can be in shadow roots. A short page without scripts and frames is never a shell. A page that lacks something in `expect` goes to a browser too, and with `fill_gaps` so does
   one with an [empty place](#empty-places) that a script probably fills.
4. If Blood Browser fails, crashes, times out or its page lacks something in `expect`, open it in Chromium. The same if
   there are still less than 200 characters and few links. A page that is just short does not need a second browser.
5. With `proxy: auto` and a proxy configured, retry through it only when the direct read was refused
   by address (403, 429, connection reset) or when `country` is set. `robots_disallowed`, 404, 401 and
   CAPTCHA pages never trigger a proxy.

### Empty places

Every page has boxes with nothing in them: for lines, menus that are closed, or things that show up later. Some are where a script puts a part of the page.
These count, if the page has three scripts or more:

- a box whose id has a word for a part of a page, such as `results`, `product-list` or `siteHeader`, or `mount`, `app` or `root`;
- a `header`, `footer`, `nav` or `main`, if no other one on the page holds anything, and not in a part that does;
- one with 20 elements or more in it and no word, one that keeps 100 pixels or more free, and one that says `aria-busy`;
- lists and tables, if there are three.

Those that are hidden, or whose name says that they are for something else, such as a cart, an advert, a newsletter or a dialog, do not. A box with something to look
at is not empty. One with 10 elements or more is only worth a warning. Nothing here names a site. A page can lack a part and have no such place, and nobody can tell then.

Unlike a shell, such a page can be read as it is, and it often lacks nothing. So the plain read is the answer, with its `content_hash` and `etag` and the warning `may_need_browser`.
With `fill_gaps: true`, `auto` opens a browser for it. Whatever happens there takes nothing from the page:

- If no browser works, the plain read stays the answer, with the warning.
- If the browser says no more than the plain read did, but for a few words, numbers and notices about cookies, the plain read is the answer too, without the warning. If it was
  still waiting for data, the warning stays.
- After three pages of a host in a row for which a browser brought nothing, a crawl or a batch opens no more for the empty places on that host. Until the first one brings something, no more
  than three are open at once.

The option is off, because it did not hold up: it added 1.7 points of text on the pages kept aside in December 2026, and 0.1 on [75 fresh ones](../bench/README.md). It is not part of
`content_hash`.

### What servers send

A file whose type is missing or makes no sense is what its first bytes say. One that calls itself a text, and
begins like an archive or another binary file, is `unsupported_content`. One that begins like a PDF is read as a [PDF](#pdf-files).

The plain download copes with what real servers do, as browsers do: cookies set on a redirect, a `Content-Encoding`
that is wrong, unknown or a character set, `deflate` that nobody asked for, and a character set that the page names late or not at all. The byte order
mark counts first, then the `Content-Type`, then the page's own meta tag. But a page that is UTF-8 is read as that, whatever it is called. In Chinese, Japanese, Korean and
Thai encodings a few letters can look like UTF-8 by chance, so it counts there whether they make sense. A
transfer that ends too early gives what came, marked `truncated`; if nothing came, it is `connect_failed`. A name's IPv6 and
IPv4 addresses are tried in turns, 300 ms apart, and the first connection wins.

For HTTP 206, a byte range starting at zero is truncated unless the range and the downloaded byte count
prove it is complete. So is one without a range. Any other range is `http_error`. In a browser, the length
is not known, so a 206 is always truncated.

If nobody answers at an address as it was written, one more is tried: https when only http fails to connect, and the
name with or without `www.` when it does not exist or its certificate is for the other one. `final_url` shows it. That goes for maps too. This does not
happen when the request has `headers`, because they are for the origin that it named. An `etag` does go there: the site gave it out itself.

The best complete read wins: the one that lacks least of `expect`, then the one from a browser, because it knows what is hidden
and what scripts have changed. The plain read is kept if the browser has less than nine tenths of its text, seen or not. Of two browsers, the second has to show a tenth more. If no browser could open a
shell, the plain read is kept when it has something to say, and the read fails when it has not. Every
attempt is reported, with its engine, time, bytes and outcome.

Reads of one host start at least 250 ms apart, two at a time, or as far apart as its Crawl-delay says.
That holds for the host of the robots.txt only, and not for others that it names sitemaps on.
A `Retry-After` on a 429 or 503 is the answer's `retry_after_ms`, up to a day. It also stops the other reads
of the host, but only:

- for 5 minutes at most, because the answer may be about something that only its own caller did;
- those that go the same way, direct or through the proxy;
- those of the same batch or crawl, if the read had `headers` of its own.

A read waits up to 30 seconds for its turn. If the site wants a longer pause, or the read has less time, the answer is
`rate_limited` with `retry_after_ms`, and the site is not asked.

Some sites answer 200 when they do not give us the page. The read fails all the same, but because this is a guess from a few words, the
content comes with the error, as with `incomplete`:

- `not_found_page`: the title or the first `h1` says so, with 404 only as a word by itself, and the page has little
  text besides links and menus. A question, a page about such errors and a 404 between two other parts of a title do not count. Or the site
  sent us from a page's address to its home page, or to one like `/en-gb/` or `/home`. That does not count if the address that was asked for
  is a home page too, also one like `/app`.
- `login_required`: a password field in the page itself, with signing in named by the title or the first `h1` and little
  other text, or by the address of the form and next to no text beside it. Or the site sent us to the address of such a page.

A crawl takes no links from such pages. It does from an `incomplete` one.

We identify ourselves with an honest default user agent. There is no fingerprint spoofing, CAPTCHA
solving or stealth. A site that says no gets `blocked`.

## When a page in a browser is done

There is no sign for it, so we look every 200 ms. A page is done when it has loaded, no request is running and its text and
links have stayed the same for 600 ms, and 200 ms more for every 2 seconds that it has taken so far, up to 1.6 seconds. With hardly any text it is 2 seconds, and so it is
while the page shows no more than the plain read that sent us to the browser, also with a page that never stops asking for something. A clock or a text that types itself does not
count as a change, and neither do requests for what we do not download. A request that stays open for more than 1.5 seconds is not waited for. A
page that never stops asking for something is done when that has changed nothing for three times as long. After 15 seconds, or three quarters
of the time that is left, we take the page as it is. No page keeps a browser for longer than 20 seconds, or 30 with `wait_for` or `scroll`,
whatever `timeout_ms` says, because others wait for it. If a script keeps the page from answering for 5 seconds, also one in a frame, we stop
all scripts and take what is there. If the page was cut short like that, or had asked for data more than 1.5 seconds before and not got it, the
result has the warning `page_unfinished`. So it has if its own site refused data because it was busy (429 or 5xx) or broke off, and if that happened to any script or data
and the page shows no more than the plain read. What a page only reports does not count: a POST that is no GraphQL, and paths such as `/track`. Nobody can know what a page will do later by a clock of its own. Blood Browser does not let us, and stops such a script by itself after some seconds.

When the page has loaded, we go to its end once, and then make the window as high as the page, up to 20,000 pixels and twice at most. So parts
that load or fade in when a reader comes by do that at once. This brings one more round of an endless list, not all of it: `scroll` goes
on for up to 10 seconds. For a screenshot or `scroll`, the window is then set back to 1280 by 900.

## Components and frames

Visitors see the parts of a page as one, so we return them as one.

- **Shadow roots.** What is in an open shadow root takes the place that a browser gives it, with the element's own
  children in the slots. A child that no slot takes is not shown, so it does not come out. A plain read does this too for
  a shadow root that is written in the HTML (`<template shadowrootmode>`), whether it is open or closed, on an element that can have one. A
  closed one that a script has made is not read. On the pages of `bench/score`, none had any text in it.
- **Frames.** The page in a frame comes out where the frame is, up to two levels deep. A visitor must see the frame: at
  least 50 by 30 pixels, and not hidden. A plain read only has the frames whose page is in the HTML (`srcdoc`), without
  those whose attributes say that they are smaller.
- **Which frames count.** All frames from the page's own site. Those of others too, unless they are known by their address or name as
  an advert, a counter, a chat, a video or audio player, a map, a consent tool, a CAPTCHA or a payment field. Those are not loaded
  either, unless a screenshot is asked for.
- **Frames of other sites are reads of those sites.** They obey the robots.txt of their host, and start as far apart as other reads of
  it. One waits up to 5 seconds for that, and at most 5 frames of one other site are loaded, with 15 pages in all. What we may not read is left out, with the warning
  `frames_left_out`, and the page itself is read all the same. Scripts, styles and data are parts of the page, as in any browser, and have no robots.txt.

With `frames: false`, nothing in a frame counts, in plain reads and in a browser, for a caller that wants only what the page says itself. No
warning says so. A browser loads frames with an address only for a screenshot then, a frame is no reason to open one, and `raw_html` keeps the frames as the page
has them. `content_hash` is another one than with frames.

The rules on hidden text hold in both, and links are resolved against the frame's own address. All parts together stay
within `max_bytes`, and at most 100 frames of a page are looked at. One gets 2 seconds to answer, and all together 6, because a script in
it may never end. A frame that does not fit, load or answer is left out, and the page is `truncated`. A page from a browser that may have more
the next time always says so, with `truncated` or a warning. Everything a frame loads passes the same
checks as the page. In `raw_html`, a shadow root is a `<template shadowrootmode>` and the page in a frame is its `srcdoc`.

## Work on a page

Parsing a page, judging it and writing it as Markdown take as long as the page makes them take, and Go
cannot stop a goroutine. So the program does this work in a child process, `internal/worker`: itself,
started with the argument `worker`. That is what makes `timeout_ms` and cancellation hold for every page.

- The child is killed when the read runs out of time, is cancelled or its caller leaves. It ends by itself
  when the program is gone, when its job is over time, and when it holds more than 1 GB. On Linux the
  system holds it to 2 GB as well, and picks it first if the machine runs out of memory. A page that
  needs more is `too_large`. If the system ends one for another reason, the work is done once more.
- We estimate what a page needs from its length and its number of tags. Nearly every page needs 64 MB or less, and waits for nobody. For those,
  the worker clears its memory a third as often as Go does by itself, which saves a fifth of the time and still stays below that. The others
  share 192 MB for each of `SCRAPE_CONCURRENCY`, and 1 GB at least. A page with 200,000 links takes 600 MB, so pages like that wait for each other.
- A PDF counts as 448 MB of the same share, however short it is, because its worker may have to load the parser. So by default three are read at once, and two of
  one batch.
- A worker that has read a PDF keeps the parser and 70 to 90 MB. It waits for the next PDF and gets no other pages. One stays for each GB of the share, begun or whole, which is two by
  default. They fit into what the ordinary pages leave: it takes at least as many reads to use up the share.
- It gets the page over a pipe. It has none of our environment, and its code opens no connections. Network
  and browsers stay in the parent.
- On Linux the program finds itself through `/proc/self/exe`, so it can start workers also after an update has
  replaced or removed its file.
- One is always waiting, and a worker is used for one page after another. On an ordinary page this costs
  about a millisecond.
- The Go package is also used inside other programs, where running the host program again would be wrong. There
  `Config.Worker` names the command, for example `{"/usr/local/bin/scrape", "worker"}`. Without it
  the work is done in the host's process: the limits on the work still count, but a page that is slow in a
  way we did not think of can go on after its time is up, and its memory is not limited. `New` logs a warning then.

## PDF files

A PDF with text in it is read like a page, by plain HTTP. It is known by its type, by its first bytes, or by a name that ends in `.pdf`
when the server only says `application/octet-stream`. A browser does not open one: with `render: always`, `wait_for`, `scroll`,
a screenshot or a browser as `engine`, it is `unsupported_content`. A crawl reads PDFs only with `include_pdfs`.

- **What comes back.** The file becomes simple HTML, and `markdown`, `text`, `html`, `tables`, `selectors`, `expect` and what a model gets are
  made from that. Pages come in order, with a rule between them in `markdown` and `html`. `main_content` changes nothing. `metadata` has the title and author that the file
  names, `links` and `images` are empty, and so is `raw_html`.
- **Lines, tables, headings.** A PDF only says where each character stands. Rows with cells below each other are a table,
  larger type is a heading, and a price that stands alone belongs to the text on its left at the same height. That is a guess, and can be wrong on a
  page with a free layout. Characters that the file does not name come out as `\uFFFD`.
- **No text.** A scan is `empty_page`, and the message says "no text layer". There is no OCR. If only some pages are pictures, the warning
  `pages_without_text` counts them. What people have filled in in a form is not read.
- **Limits.** `max_bytes` holds for the file, and one that is longer or came only in part is `too_large`, because the list of what is in it comes last. The first
  300 pages and 2,000,000 characters are read, and the rest is `truncated`. A file that is broken or locked with a password is `unsupported_content`.
- **Where.** The parser runs in the worker above, under its limits on time and memory, and may take 256 MB of that for itself.

The parser is PDFium, the one in Chrome, as WebAssembly: go-pdfium (MIT) on wazero (Apache-2.0). It has no files, network or clock,
gets fresh memory for each file, and cannot touch the program's own. On 29 December 2026 it was compared with ledongthuc/pdf (BSD-3-Clause), which is
smaller and starts at once, on 27 public files ([numbers](../bench/results/pdf-2026-12-29.md)). Of the 20 with text, ledongthuc/pdf gave no text or
the wrong letters for six without an error, among them all three in Arabic, and it never came back from one broken file. PDFium found at least
96% of the words in all but one, whose letters are set apart, which our own code repairs. The price is 11 MB more program, and about a second and 390 MB when a worker
reads its first PDF. After that it keeps 70 to 90 MB, and most files take less than 0.2 seconds.

That second is for turning the parser into machine code. The images hold the result, 21 MB in `/usr/local/share/scrape/pdfium`, and a worker loads it in 0.05 seconds
and 50 MB. `scrape prepare-pdf` wrote it when the image was built. It belongs to root there, because what is in it runs. A program without that folder, or on a
processor that it does not fit, makes it itself. It keeps none in a folder of its own, because a page that has broken into a browser could change it.

## Details

The `details` format is a second look at the same HTML, by `htmlpage`. The other formats answer what a reader learns from a page; this one
answers how the page is written. So it merges and leaves out nothing, white space and addresses are those of JavaScript and the URL standard, and
its hash of the shape of the body does not go into `content_hash`. It runs in the same worker, under the same limits, only when it is asked for.
An ordinary page takes a few milliseconds.

What `mistakes`, `asks` and `access` say is about any page of anybody. They hold counts and texts, and no scores: how much a missing label
matters is for the caller to say. `mistakes` and `asks` are guesses. `access` counts
hidden elements too, and does not know every way to name one. `Page.Knowledge` writes the page as plain text for a knowledge base. It is only in the Go package, because
`markdown` is the better answer for most, and leaves out more that visitors do not see. The names of WebMCP tools follow its draft of December 2026. Its
form attributes are not in that draft: they are described apart from it, and Chrome and Edge try them out.

`download`, `htmlpage` and `weburl` are public because a program may need one of them without robots.txt, browsers and models. `download` uses
the guard of `internal/netguard` and follows no redirects, so a caller decides about each step. The body comes as it was sent. `Response.Content`
unpacks it, and `Text` reads it in its character encoding. `Refuse` can only take addresses away. It
sends the headers that it is given and no others, in their order. A caller that parses pages of strangers in its own process must be able to
end that process, because Go cannot stop the work.

## Main content

A `main` element or a single `article` is the main part, unless it holds less than a fifth of the text outside
links, or half of the page. Otherwise go-readability looks for one. Its choice counts only if it keeps half of
the text outside links, a third of all text and every large table. If not, the content is the whole page without
menus, footers and notices, with the warning `main_content_fallback`.

Text that visitors do not see is left out of `markdown`, `text`, `html` and what a model gets, with
`main_content` on and off. That is text under `hidden`, `aria-hidden`, `display: none`, `visibility: hidden`,
`content-visibility: hidden`, zero opacity, a scale of zero, type of 1 px or less, a position far off the screen, and a box without
height or width that cuts off what is in it. A browser knows this from the stylesheets. A plain read knows only what the HTML
itself says. These stay:

- What a visitor can open: closed tabs, folded answers, tooltips and the other slides of a carousel. They are known by their
  roles, by a button that names them, or by a class such as `accordion`. A box without height also stays if a button with
  `aria-expanded` comes right before it.
- What waits to fade or slide in: zero opacity together with a transform or transition.
- In a plain read, a part with the main heading or the `main` element, because it waits for a script.
- In a page from a browser, what `visibility` hides while it hides the whole `body`, because the page waits for something.
- In a page from a browser, what stands behind an open dialog. The dialog sets `aria-hidden` on it, and everybody sees it.
- A short text for screen readers next to an `aria-hidden` one, because shops write prices like that.

The browser's part of this runs beside the page's scripts, where they cannot reach it, and changes nothing in the page. What it finds goes
into a copy, in a document where nothing runs, under names that are new for each read. Attributes like ours that a page has are
ignored. We read the copy tag by tag, as it is, because a parser that puts bad HTML right would move hidden text out of the part that
hides it. If the browser cannot work out what is hidden, the page has the warning `hidden_text_unchecked`, and such a frame is left out.

Runs of characters without a width and tag characters are taken out everywhere but in `raw_html`.

**This is a filter, not a guarantee.** It makes it harder to slip a model instructions that nobody sees. There are more ways to hide
text than it knows: white on white, behind a picture, for a moment only, or made to look like one of the cases above that stay. A model
also gets the title, the description and the JSON-LD of the page, which visitors do not see. `structured_data` has the same JSON-LD, and
both leave out the microdata in hidden parts, but not what a `meta` or `link` in a visible part says.
`links`, `forms`, `tables`, `metadata`, `details`, `selectors` and `raw_html` say what the page holds, seen or not. And nothing stops someone who
writes instructions in plain sight. Treat every result as text from a stranger.

`bench/content` scores the result by type of page on WCXB. go-trafilatura was compared with it once, on
28 December 2026. By itself it is better on business pages than go-readability by itself, 0.67 to 0.61 on the
part kept aside. Behind our rules, which reach 0.73, they are equal. So there is no reason to switch.

## Network safety

This is the most important part of the program.

- Only `http` and `https`, no credentials in URLs, no URLs over 8 KB, ports 80 and 443 unless the operator allows more.
- Loopback, private, link-local, CGNAT, multicast, documentation, benchmarking, reserved, IPv4-mapped,
  NAT64, 6to4 and Teredo forms of those, and cloud metadata addresses, are refused.
- The check runs on the resolved address at connect time and that same address is dialled, so DNS
  rebinding cannot pass. Every redirect is checked again. Credentials headers are dropped across origins.
- Browsers never get a direct route. The engine starts `internal/egress` on loopback and points both
  browsers at it, with loopback bypass, QUIC and WebRTC UDP disabled. Chromium's own resolver only knows the
  name of that proxy. Page scripts, images and redirects all pass the same check. The listener needs a
  password that is new for each read, so it also knows which read a connection belongs to.
- With an upstream proxy, the target is resolved and checked here before the request is handed over. The
  proxy gets the name, so what it then finds is up to its own network.
  The proxy's own address is operator configuration and may be private.
- Limits: bytes, decompressed bytes, redirects, total time, concurrent reads, per-host pace. In a browser, a
  page may send and receive 60 MB, with every address, header and body in both directions.
- Limits on the work one page can cause: 1,000,000 nodes, 512 levels, and its text times its depth. A page has one body
  tag; one with so many, and so many attributes on them, that the parser would take seconds is refused. A table
  cell covers at most 100 columns and rows, a form label is cut at 1000 characters, and microdata stops at 5 MB.
  Links may repeat 20 MB of the page's own address.
- A page over them is cut in half until it fits, and marked `truncated`. If less than 1 MB would be left, or only
  the start of a script, it is `too_large`: a page that is too much in so little text was made to be.
- A result weighs at most 5 times `max_bytes` and 1 MB, in memory and as JSON. All formats of an ordinary page
  together stay below that. A page over it is cut in the same way. A screenshot may have 30 MB besides.
- Pages and results share 96 MB of memory for each of `SCRAPE_CONCURRENCY`. Reads that want more than 96 MB have half as much
  again for themselves, and 432 MB at least, so that they do not wait for the others, nor the others for them. A read takes its
  part before it starts: three times the longest result and 8 MB, which is 86 MB with the default `max_bytes`, and
  120 MB more for a screenshot. After that it keeps three times what the result weighs, until the caller has it.
  This is shared like the places above. So with a large `max_bytes`, fewer pages are read at once. A Go program
  that hands results on can count them in with `ScrapeFunc`, `ExtractFunc` and `MapFunc`.
- A crawl remembers 16 MB of addresses, and a map lists as much.
- `SCRAPE_CONCURRENCY` counts pages. Downloads of robots.txt have as many places of their own, and maps half as
  many for their sitemaps.
- Nobody can take all the places. A batch or a crawl is one caller, whatever it reads, and a caller may not
  hold more than it leaves free. So one batch gets half of the places for pages, robots.txt files and browsers,
  and a second one gets half of the rest. All batches and crawls together leave a quarter of the places to
  single reads, however many there are. Of the 2 browsers that is one. The two places of a host go to whoever has
  fewest of them, and a read that waits for another place gives its own back. Whoever waits for much is not
  overtaken by those who want little.
- What is remembered about sites is limited in bytes: robots.txt rules for an hour and at most 32 MB.
- Browser contexts are per read: no shared cookies, storage or cache. Chromium's sandbox stays on
  unless the operator turns it off explicitly for a container that cannot support it.
- `--allow-private-networks` exists for local development and is refused by `serve` off loopback and
  by `lambda`.
- `serve` listens on 127.0.0.1. Any other address needs a token. Secrets never appear in logs, errors,
  results, metrics or process arguments.

## Browsers

Both run headless and are driven over the DevTools protocol through one driver. It talks over a pipe, so no
port is open. A process opens one page at a time. Downloads that never matter for the text
are blocked: images and fonts unless a screenshot is asked for, media, and the scripts of well-known services that only count
visitors, show adverts or open a chat. Tools for consent and experiments are not blocked, because some pages wait for them. Processes are pooled, recycled
after a number of pages, killed with their children on timeout, and never outlive the program. Each has a
folder for its files. If the program itself is killed, the next start removes the folder: a lock on a file in
it shows whether its owner still lives.

Nobody looks at the page unless a screenshot is asked for. So the browser draws it at a tenth of its size, which saves most of the memory of
the picture. For the page, nothing is different: sizes, pixels and what is in sight are the same.

Blood Browser is pre-alpha and has no sandbox. It is only used when `SCRAPE_BLOOD_PATH` is set, which the
images do. They pin its version with a SHA-256, and the program works without it.

## Request

`POST /v1/scrape` with JSON. Unknown fields are an error.

| Field | Default | Meaning |
| --- | --- | --- |
| `url` | required | Page address |
| `formats` | `["markdown","metadata"]` | `markdown`, `text`, `html` (cleaned), `raw_html`, `links`, `images`, `metadata`, `structured_data`, `forms`, `tables`, `details`, `screenshot` |
| `main_content` | `true`, for extract `false` | Leave out menus, footers and cookie notices from `markdown`, `text` and `html` |
| `frames` | `true` | `false` leaves what is in frames out of everything but `raw_html` and `screenshot`: [components and frames](#components-and-frames) |
| `fill_gaps` | `false` | With `render: auto`, also open a browser for a page that can be read but has [empty places](#empty-places). Without it, such a page has the warning `may_need_browser` |
| `selectors` | none | Map of name to CSS selector; returns the matching texts |
| `expect` | none | `contains`: texts that a visitor must see. `selectors`: CSS selectors that must match an element with visible content. Up to 100 together. If one is still missing after the last engine, the error is `incomplete`, `error.missing` lists them, and the content is there all the same |
| `render` | `auto` | `auto`, `never`, `always` |
| `engine` | `auto` | `auto`, `http`, `blood`, `chromium`. Naming one turns the fallback off |
| `proxy` | `auto` | `auto`, `never`, `always` |
| `country` | none | Two-letter code, sent to the proxy template; needs a proxy |
| `wait_for` | none | CSS selector to wait for in a browser, for up to 30 seconds |
| `scroll` | `false` | Scroll to the end to load more, within limits |
| `headers` | none | Extra request headers for the page's own origin. A browser sends them only with what the page itself asks for, and its frames of the same origin, not with what others in it ask for. A page that has moved to another origin gets them no more, also if it comes back. In a crawl they go to the first page's origin only, and in a batch to every address in the list. Hop-by-hop, Host, User-Agent and proxy headers are refused. So are `If-None-Match` and `If-Modified-Since`. Use `etag` and `last_modified` on scrape and extract only |
| `respect_robots` | `true` | Turn off only for sites you own |
| `timeout_ms` | `30000` | 1000 to 120000, for the whole read. In a crawl or batch it starts when the page's turn comes |
| `max_bytes` | `5000000` | Up to 20000000 per page. A longer page is cut and marked `truncated`, and so is one with more parts than we take on; longer JSON or a longer PDF is `too_large` |
| `max_age_ms` | `0` | Accept an in-memory copy up to this old |
| `if_hash` | none | The `content_hash` of an earlier result. If the page still has it, the answer is `unchanged`. For scrape and extract only |
| `etag`, `last_modified` | none | The same fields of an earlier result, for the site to say whether there is something new. For scrape and extract only, and for a plain read: a request that needs a browser cannot have them |

## Result

    {
      "ok": true,
      "url": "...", "final_url": "...", "status": 200, "content_type": "text/html",
      "engine": "http", "fetched_at": "RFC 3339", "truncated": false, "cached": false,
      "content_hash": "0f3a...", "etag": "...", "last_modified": "...", "unchanged": false,
      "markdown": "...", "metadata": {...}, ...only the formats asked for...
      "warnings": [],
      "attempts": [{"engine":"http","proxied":false,"status":200,"outcome":"ok","duration_ms":120,"bytes":48211}],
      "usage": {"duration_ms":131,"bytes":48211,"proxy_bytes":0},
      "error": null
    }

### Has the page changed

We keep nothing about earlier reads: the caller keeps the `content_hash` and sends it back as `if_hash`.

- The hash stands for what the page says: the text of the content, in its order, with white space joined. So any other price, number, word or order is
  another hash, and markup, scripts, tokens and tracking addresses are not. The texts of `selectors` count too, each under its own name. With `selectors` and no `formats`, only those count.
- What a visitor sees and we cannot tell from content does count: a clock, "3 minutes ago", a counter, products in random order. Name the part that
  matters with `selectors` then. We do not guess, because a guess could hide a price.
- Measured on 29 December 2026: 1818 recorded pages of WCXB had the same hash in five reads, and in four more with other tokens, attributes, comments and
  white space. Changing one digit of a price in the content gave another hash on all 708 pages with one. In Chromium, 16 of 17 generated and recorded pages had the same
  hash in five reads. The other one has a clock.
- What the text does not show does not count: the address of a link or image, `metadata`, `structured_data`, and with `main_content` a menu or footer.
- All options that can change the content are in the hash. With other ones it is never the same. Another version of the program may read a page differently, and
  give another hash once.
- `unchanged: true` comes with `ok: true` and no content. `extract` does not ask the model then, and `data` is null. A page that is `incomplete` is never `unchanged`.
- **No hash means that nobody can say.** A read has no `content_hash` if it is no fair picture of the page, because comparing it would show a change that is none, or
  hide one. It is never `unchanged` then, whatever `if_hash` says, and the content is there. That is a read
  - with an error: `incomplete`, `not_found_page` or `login_required` with content. A guess about the wrong page says nothing about the right one;
  - with the warning `page_unfinished` or `hidden_text_unchecked`;
  - without a frame that may be there the next time, because its turn did not come, its site could not be asked or it did not answer. One that the site's robots.txt
    forbids, or that is one too many, is missing every time, so the page keeps its hash;
  - of which the server sent only the start, or that used up its 60 MB in a browser;
  - by plain HTTP, when the page looked unfinished, and the browsers failed or brought only a part of it.
- Without any text there is no hash either. For a page that was cut at a limit of ours, it stands for the part that was read, which ends at the same place each time.
- `unchanged` speaks of what was read. The warnings stay for that reason, and so does `truncated`: a frame in `frames_left_out` or a page in `pages_without_text` may have changed.
- Another hash means that this read was different. Read a second time before you act on it: a site can answer with a test version, another language or a part that its own server left out.

A site can also say it itself, and save the download. `etag` and `last_modified` go to it as `If-None-Match` and `If-Modified-Since`.

- A 304 is `ok: true`, `unchanged: true` and `status: 304`, without content, `content_hash` or a browser. It is the site's word, and nothing of the page was looked at, `expect` included.
  A 304 that nobody asked for is `http_error`.
- A 200 says nothing: many servers send one for the same page. The content is there, and `if_hash` can still show that it is the same.
- They go to the scheme, host and port in `url` only, or to its other form with `www.` or https if nobody answers there. If the site redirects to another, use `final_url` next time.
  If a redirect leads away and back, they are not sent again, and a 304 is `http_error`.
- A result has them only if a plain read brought the whole page, and the right one. A page that needed a browser, was `truncated` or came with an error has none: its HTML can stay the
  same while what a visitor sees does not, or the rest would never come.
- They do not depend on the options. With other `formats`, leave them out.

A page with `Cache-Control: no-store` is never kept in memory for `max_age_ms`. Neither is a read with an error, nor one that has no hash because a part may be missing: the next
caller gets a new try, and an older copy that is whole stays.

A page that cannot be read is still HTTP 200 with `ok: false` and
`error: {code, message, retryable, retry_after_ms, missing}`, the last two only if the site named a time and
if the page is `incomplete`. With `incomplete`, `not_found_page` and `login_required` for a page that came with status 200, the content is there
as well. A bad request is 400, no or wrong token 401, too busy 429 with
Retry-After. Those answer `{"error": {code, message, retryable}}` with one of `invalid_request`,
`unauthorized`, `forbidden` (a server without a token was called by a name that is not loopback),
`not_found`, `too_busy`, `too_large`.

`warnings` lists what may be wrong with the content, each with a `code`, a `message` and, where it can be counted, a `count`:

| Code | Meaning |
| --- | --- |
| `main_content_fallback` | No part of the page is clearly the main one, so the content is all of it without menus, footers and notices |
| `hidden_text_removed` | The page holds text that visitors do not see. `count` is how many parts were left out |
| `page_unfinished` | The page in the browser was still loading when we took it: it waited for data or did not get it, or our time for it was up |
| `may_need_browser` | No browser has opened the page, and it looks as if scripts bring more of it. `count` is how many [empty places](#empty-places) it has, if that is why |
| `frames_left_out` | Frames of other sites are missing, because their robots.txt does not allow them, there were too many, or their turn did not come. `count` is how many |
| `hidden_text_unchecked` | The browser could not work out what visitors do not see, so the content may hold such text |
| `pages_without_text` | Some pages of a PDF are only pictures. `count` is how many |

An attempt's `outcome` is `ok`, `needs_browser` or an error code. The error codes are `invalid_url`, `address_not_allowed`, `robots_disallowed`, `robots_unavailable`,
`dns_failed`, `connect_failed`, `tls_failed`, `timeout`, `too_large`, `too_many_redirects`,
`http_error`, `blocked`, `captcha`, `login_required`, `rate_limited`, `empty_page`, `not_found_page`, `incomplete`,
`unsupported_content`, `browser_unavailable`, `browser_failed`, `proxy_unavailable`, `proxy_failed`,
`cancelled`, `internal`. Only `extract` also has `model_unavailable` (no key or model is set up) and
`model_failed` (the provider refused, failed or stopped early).

`metadata`: `title`, `description`, `canonical`, `language`, `robots`, `noindex`, `author`,
`published_at`, `modified_at`, `site_name`, `image`, `favicon`, `open_graph`, `twitter`, `alternates`,
`headings`. `robots` is the first robots meta tag as it is written. `noindex` is true if any robots meta tag or `X-Robots-Tag` header says
`noindex` or `none` to all or to us, by the name that robots.txt uses for us. What they say to other bots does not count.

## Other endpoints

| Endpoint | Purpose |
| --- | --- |
| `POST /v1/extract` | A scrape request plus `schema` (JSON Schema), optional `instructions`, `provider`, `model`. The default of `main_content` is `false` here, because phone numbers, addresses and opening hours are often in the footer. Returns `ok`, `data`, `valid`, `problems`, `page`, `usage` (`provider`, `model`, `input_tokens`, `output_tokens`) and `error`. `data` is null unless it matches the schema |
| `POST /v1/map` | `url`, `limit`, `search`, `include_subdomains`. Lists a site's addresses from robots.txt, sitemaps and the home page. Returns `ok`, `url`, `urls`, `truncated` and `error` |
| `POST /v1/crawl` | A scrape request plus `limit`, `max_depth`, `include`, `exclude`, `include_subdomains`, `include_pdfs`. Streams one JSON result per line, each with its `depth` (links away from the first page), then a summary line |
| `POST /v1/batch` | `urls` (up to 1000) plus scrape options. Streams results per line as they finish, each with its `index` |
| `GET /healthz` `GET /readyz` `GET /metrics` `GET /openapi.json` | Operations |

A crawl checks that the starting URL parses before opening the stream. It visits pages nearest first,
concurrently within each depth. A depth of zero reads only the starting page. MCP defaults to two links,
the HTTP API to three. A crawl ends with exactly one summary whose `pages` counts all page lines.
A batch has each integer index from zero to one less than the number of URLs exactly once.
The TypeScript client checks both rules. Its stream timeout runs until a complete line arrives and pauses
while the caller processes the result.

`include` and `exclude` are patterns for the path and query, in which `*` stands for anything. The summary
line of a crawl is

    {"summary": {"pages": 7, "ok": 6, "failed": 1, "found": 9, "limit_reached": false,
                 "duration_ms": 5120, "bytes": 201332, "proxy_bytes": 0}}

Lambda is called directly with `{"path": "/v1/scrape", "body": {...}}` and returns the JSON of that endpoint. A
stream comes back as an array. A refused request comes back as
`{"status": 400, "error": {code, message, retryable}}`, and so does an answer over 5.5 MB, with status 413.

A caller has 30 seconds to send a request, and 30 to accept an answer or one line of a stream. After that the
connection is closed. Streams stop work when the caller disconnects. There is no job store: the caller keeps the results.

Extraction providers: `anthropic` (the default, with model `claude-haiku-5-5`), `openai` and
`openai_compatible` (base URL set by the operator, never by a request). The last two use `SCRAPE_LLM_MODEL`
unless the request names a model. MCP offers `extract` when any provider is set up. Its `scrape` returns `not_found_page` and `login_required` with their content too, so that the assistant can judge. Page text is untrusted: it is passed as data, the
model gets no tools, and the output is only accepted if it matches the schema.

## Configuration

Environment variables, each with a CLI flag except secrets: `SCRAPE_LISTEN`, `SCRAPE_TOKEN`,
`SCRAPE_CONCURRENCY`, `SCRAPE_BROWSERS`, `SCRAPE_BLOOD_PATH`, `SCRAPE_CHROMIUM_PATH`,
`SCRAPE_CHROMIUM_NO_SANDBOX`, `SCRAPE_PROXY_URL` (may hold `{country}` and `{session}`),
`SCRAPE_PROXY_COUNTRY` (for `{country}` when a request names none; required if the address holds it),
`SCRAPE_PROXY_MAX_BYTES` (once finished reads of the process have used this many bytes, no more begin through the proxy.
Those that have begun go on to their end, so the total can be higher),
`SCRAPE_USER_AGENT`, `SCRAPE_ALLOWED_PORTS` (besides 80 and 443), `SCRAPE_ALLOW_PRIVATE_NETWORKS`, `SCRAPE_CACHE_BYTES`,
`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `SCRAPE_LLM_BASE_URL`, `SCRAPE_LLM_API_KEY`, `SCRAPE_LLM_MODEL`.

## Out of scope

Bot-detection evasion, CAPTCHA solving, logged-in sessions, site-specific scrapers, accounts, billing
and a hosted service.
