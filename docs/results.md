# Results and errors

What comes back, and what to do when a page cannot be read.

Check `ok` first. It says whether the page was read.

## A page that was read

```json
{
  "ok": true,
  "url": "https://www.iana.org/help/example-domains",
  "final_url": "https://www.iana.org/help/example-domains",
  "status": 200,
  "content_type": "text/html",
  "engine": "http",
  "fetched_at": "2026-12-28T09:30:00Z",
  "truncated": false,
  "cached": false,
  "content_hash": "5f2b1c0e9a7d4836b1e0c4f7a2d95e38",
  "unchanged": false,
  "markdown": "# Example Domains\n\nA number of domains such as ...",
  "warnings": [],
  "attempts": [
    { "engine": "http", "proxied": false, "status": 200, "outcome": "ok", "duration_ms": 14, "bytes": 1592 }
  ],
  "usage": { "duration_ms": 74, "bytes": 1592, "proxy_bytes": 0 },
  "error": null
}
```

| Field | Meaning |
| --- | --- |
| `final_url` | The address after redirects |
| `status` | The HTTP status of the page |
| `engine` | What read it: `http`, `blood` or `chromium` |
| `truncated` | Not all of the page is here: it was longer than `max_bytes`, had more in it than the engine takes on, the server stopped in the middle or sent a partial byte range, or a frame that a visitor sees did not come |
| `cached` | This is a copy from memory |
| `content_hash` | Stands for the text of the content. Missing if the page came only in part or with an error. See [below](#see-if-a-page-changed) |
| `etag`, `last_modified` | How the site names this version of the page, if it does |
| `unchanged` | The page is as you know it, so its content is left out |
| `warnings` | What may be wrong with the content |
| `attempts` | Every try, in order |
| `usage` | Time and bytes in total, and bytes through the proxy. In a browser, what the page sends counts too, with addresses and headers |

The formats you asked for are fields too, such as `markdown` and `links`.

### Warnings

The page was read, but look at the content before you rely on it.

| Code | What happened |
| --- | --- |
| `main_content_fallback` | No part of the page is clearly the main one. The content is the whole page without menus, footers and notices |
| `hidden_text_removed` | The page holds text that visitors do not see. It was left out, and `count` says how many parts there were. Most pages have some, such as closed menus |
| `page_unfinished` | The page was still loading when it was taken. Something may be missing, such as an article that comes from an API. Data that its site refused counts too. Use [`wait_for`](scrape.md) or [`expect`](scrape.md#say-what-must-be-there) for what has to be there |
| `may_need_browser` | No browser has opened the page, and its HTML looks as if scripts bring more of it. `count` says how many empty places it has for that. Use [`"render": "always"`](how-a-page-is-read.md#take-control) to be sure, or [`fill_gaps`](how-a-page-is-read.md#what-auto-costs). The page can still be complete, and it keeps its `content_hash` and `etag`. Most pages that lack something do not have it, because their HTML does not show it |
| `frames_left_out` | The page shows frames of other sites that we may not read: their `robots.txt` does not allow it, there were more than 5 of one site, or its turn did not come in time. `count` says how many |
| `hidden_text_unchecked` | The browser could not work out what visitors do not see. The content may hold such text |
| `pages_without_text` | Some pages of a PDF are only pictures, such as scans. `count` says how many |

## See if a page changed

Keep the `content_hash` of a page. Next time, send it as `if_hash` with the same options:

```json
{ "url": "https://example.com/pricing", "if_hash": "5f2b1c0e9a7d4836b1e0c4f7a2d95e38" }
```

If the text is still the same, `ok` and `unchanged` are both `true`, and there is no content. `extract` does not ask the model then, so it costs nothing.

- Any other price, number, word or order of the text changes the hash. So does a text that moves from one of your `selectors` to another. White space, markup and scripts do not.
- Links, image addresses and `metadata` are not part of it. Neither are menus and footers, unless you send `"main_content": false`.
- The options are part of it. With other `formats`, for example, a page never counts as unchanged.
- **No `content_hash` means that this read cannot be compared.** The page was still loading, a part of it did not come, or it is probably the wrong page. That is not a change. Read it again later. If a page never has one, compare the content yourself.
- `unchanged` is about what was read. Look at the warnings: a frame or a scanned page that was left out may have changed.
- A clock, a visitor counter or "3 minutes ago" changes it each time. Watch only what matters: send `selectors` for it and `"formats": []`.
- **Read the page once more before you act on a change.** A site may show a test version for a moment.
- After an update of the engine, a hash can change once although the page did not.

### Let the site say it

Some sites can tell that nothing is new without sending the page. Send back `etag` and `last_modified` as well, if the result had them:

```json
{ "url": "https://example.com/pricing", "etag": "\"a1b2\"", "last_modified": "Mon, 28 Dec 2026 10:00:00 GMT", "if_hash": "5f2b1c0e9a7d4836b1e0c4f7a2d95e38" }
```

If the site answers "not modified", `unchanged` is `true` and `status` is 304. Keep the `content_hash` that you have, because this result has none. If the site sends the page, that does not mean that it changed. `if_hash` tells you.

Use them with the same options as before, and with `final_url` if the page redirects to another site. They only work with a plain download, so pages that need a browser have none.

In a batch or crawl, compare the `content_hash` of each line yourself, and skip lines without one.

## A page that could not be read

The API still answers with HTTP 200, because the request itself was fine. The reason is in `error`:

```json
{
  "ok": false,
  "url": "https://example.com/private",
  "error": {
    "code": "robots_disallowed",
    "message": "...",
    "retryable": false
  }
}
```

If `retryable` is true, the same request may work later. If the site said how long to wait, `retry_after_ms` has it.

| Code | What happened |
| --- | --- |
| `invalid_url` | The address is not a web address, or is longer than 8 KB |
| `address_not_allowed` | The address is private or local. See [network safety](network-safety.md) |
| `robots_disallowed` | `robots.txt` does not allow this page |
| `robots_unavailable` | `robots.txt` could not be read, so the answer is not known |
| `dns_failed` | The site's name could not be found |
| `connect_failed` | The site did not accept a connection |
| `tls_failed` | The secure connection failed, for example because of a bad certificate |
| `timeout` | The read took longer than `timeout_ms` |
| `too_large` | A JSON or PDF file is longer than `max_bytes`, so cutting it would break it. Or a short page has more parts, or deeper ones, than any real page |
| `too_many_redirects` | The page kept sending the reader on |
| `http_error` | The site answered with an error, such as 404, or with a redirect that leads nowhere |
| `blocked` | The site refused the reader |
| `captcha` | The site asks for a CAPTCHA |
| `login_required` | The page needs an account, or is a login form. If the site answered 200, the content is there too, because this is a guess |
| `rate_limited` | The site asks to slow down. This also comes back without asking the site, when it wants a longer pause than the read can wait |
| `empty_page` | The page has no content. For a PDF with "no text layer" in the message, it is a scan |
| `incomplete` | The page lacks something that you [expect](scrape.md#say-what-must-be-there). `missing` says what. The content is there too |
| `not_found_page` | The site answered 200, but the page says that it was not found, or the site sent the reader to its home page. The content is there too, because this is a guess |
| `unsupported_content` | The address is not a type of page it can read, or a PDF that is broken or locked with a password |
| `browser_unavailable` | The page needs a browser and none is installed |
| `browser_failed` | The browser stopped before the page was read |
| `proxy_unavailable` | A proxy is needed and none is set up |
| `proxy_failed` | The proxy did not work |
| `cancelled` | The caller stopped the read |
| `model_unavailable` | [Extract](extract.md) needs a provider key or a model name |
| `model_failed` | The model provider gave no usable answer |
| `internal` | Something went wrong in the engine |

## A request that was refused

| HTTP status | Meaning | What to do |
| --- | --- | --- |
| 400 | The request is wrong, for example an unknown field | Fix the request. The message says what is wrong |
| 401 | No token, or the wrong one | Send `Authorization: Bearer <token>` |
| 403 | The server has no token, and was called by a name other than `localhost` | [Set a token](deploy.md) |
| 413 | The request is larger than 4 MB | Send fewer addresses at a time |
| 415 | The body is not marked as JSON | Send `Content-Type: application/json` |
| 429 | Too much work at the moment | Wait as long as the `Retry-After` header says |

The body has the same `error` as above, with a `code` such as `invalid_request` or `too_busy`.
