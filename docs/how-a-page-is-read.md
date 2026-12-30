# How a page is read

A plain download first, and a real browser only when the page needs one.

With the default settings, a read goes down these steps and stops as soon as it has the page.

1. **Check the address.** It must be a public web address. See [network safety](network-safety.md).
2. **Check `robots.txt`.** If the site does not allow the page, the read ends with `robots_disallowed`.
3. **Download the page.** This is a plain request, with no browser. It is enough for most pages.
4. **Open a browser, if needed.** Some pages arrive almost empty and fill themselves in with scripts. If the download has scripts and looks unfinished, the page is opened in a browser. It looks unfinished with very little text and few links, with little text for many scripts, with hardly anything but links, when it hides most of its text, when it has a frame such as a booking form, or when empty boxes keep the place of something. The same happens if the page lacks something that you [expect](scrape.md#say-what-must-be-there).
5. **Fill empty places.** Other pages can be read as they are, but have an empty place for something like results, reviews or a header. A browser opens those too. If it brings nothing, or does not work, the plain read is the answer.
6. **Try a second browser, if needed.** Blood Browser goes first if you [set it up](configuration.md), because it is lighter. If it fails or the page is still empty, Chromium opens it.

In a browser, a page is done when nothing loads and its text has stopped changing. Parts that wait for a reader to scroll down load too. Ask for `"scroll": true` if a list goes on without an end. If the page still waited for data, the result has the [warning](results.md#warnings) `page_unfinished`, and no `content_hash`.

A browser also brings what is in the page's own components and frames, such as a booking form or reviews from another site. Adverts, chats, videos, maps and consent tools in frames stay out. Frames of other sites obey the `robots.txt` of their site.

A refusal is never tried again in a browser. If the plain download brings a CAPTCHA, the result is `captcha`, and the read ends there, also with `auto`. That is on purpose: the site asked for a person. The same goes for `blocked` and `login_required`.

The best complete read wins. That is the one from the browser, unless it has clearly less text than the plain download.

## What `auto` costs

A plain read takes about 0.02 seconds of processor time, and a browser 1 to 1.5. On 225 public pages, `auto` opened one for a third of those that it could read. Half of those were only for
empty places: that took the average from 0.29 to about 0.55 seconds a page, and the slowest tenth from about 5 to 9 seconds.

If you read many pages and can do without the parts that scripts add, send `"fill_gaps": false`. Then a page with empty places has the [warning](results.md#warnings) `may_need_browser`, and
you can read just those again with `"render": "always"`.

## See what happened

Every result lists its attempts. The outcome is `ok`, `needs_browser` or an [error code](results.md):

```json
"engine": "chromium",
"attempts": [
  { "engine": "http", "proxied": false, "status": 200, "outcome": "needs_browser" },
  { "engine": "chromium", "proxied": false, "status": 200, "outcome": "ok" }
]
```

## Take control

| To do this | Send |
| --- | --- |
| Open fewer browsers | `"fill_gaps": false` |
| Never open a browser | `"render": "never"` |
| Always open a browser | `"render": "always"` |
| Use one engine and no other | `"engine": "http"`, `"blood"` or `"chromium"` |
| Wait for something to appear | `"wait_for": ".price"` |
| Scroll down to load more | `"scroll": true` |

Naming an engine turns the fallback off. If it cannot read the page, the read fails.

If a page needs a browser and none is installed, the result is `browser_unavailable`.

## When a proxy is used

A proxy is used only if you [set one up](proxies.md). Even then, the direct way is tried first.
