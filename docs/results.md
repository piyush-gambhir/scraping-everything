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
| `truncated` | Not all of the page is here: it was longer than `max_bytes`, had more in it than the engine takes on, or the server stopped in the middle |
| `cached` | This is a copy from memory |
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
| `page_unfinished` | The page was still loading when it was taken. Something may be missing, such as an article that comes from an API. Use [`wait_for`](scrape.md) or [`expect`](scrape.md#say-what-must-be-there) for what has to be there |
| `frames_left_out` | The page shows frames of other sites that we may not read: their `robots.txt` does not allow it, there were more than 5 of one site, or its turn did not come in time. `count` says how many |
| `hidden_text_unchecked` | The browser could not work out what visitors do not see. The content may hold such text |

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
| `too_large` | A JSON file is longer than `max_bytes`, so cutting it would break it. Or a short page has more parts, or deeper ones, than any real page |
| `too_many_redirects` | The page kept sending the reader on |
| `http_error` | The site answered with an error, such as 404, or with a redirect that leads nowhere |
| `blocked` | The site refused the reader |
| `captcha` | The site asks for a CAPTCHA |
| `login_required` | The page needs an account, or is a login form. If the site answered 200, the content is there too, because this is a guess |
| `rate_limited` | The site asks to slow down. This also comes back without asking the site, when it wants a longer pause than the read can wait |
| `empty_page` | The page has no content |
| `incomplete` | The page lacks something that you [expect](scrape.md#say-what-must-be-there). `missing` says what. The content is there too |
| `not_found_page` | The site answered 200, but the page says that it was not found, or the site sent the reader to its home page. The content is there too, because this is a guess |
| `unsupported_content` | The address is not a type of page it can read |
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
