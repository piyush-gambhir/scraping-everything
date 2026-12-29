# Read one page

Send an address to /v1/scrape and choose what to return.

```bash
curl http://127.0.0.1:8080/v1/scrape \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://www.iana.org/help/example-domains",
    "formats": ["markdown", "links"]
  }'
```

If the server has a token, add `-H "Authorization: Bearer $SCRAPE_TOKEN"`.

## Choose what to return

`formats` is a list. Without it you get `markdown` and `metadata`.

| Format | What you get |
| --- | --- |
| `markdown` | The content as Markdown |
| `text` | The content as plain text |
| `html` | Cleaned HTML |
| `raw_html` | The HTML as it was read |
| `links` | Every link on the page, with its text |
| `images` | Every image, with its description and size if the page gives them |
| `metadata` | Title, description, language, author, dates and more |
| `structured_data` | Data the page publishes for search engines, without microdata in hidden parts |
| `forms` | The forms and the fields a person would fill in |
| `tables` | The data tables, as headers and rows |
| `screenshot` | A picture of the page: a PNG file in base64. This always needs a browser |

`markdown`, `text` and `html` leave out menus, footers and cookie notices. Send `"main_content": false` to keep them. Text that visitors do not see is left out either way, but closed tabs and folded answers stay. `raw_html` has everything.

## Pick out exact parts

If you know the page, name the parts with CSS selectors:

```json
{
  "url": "https://www.iana.org/help/example-domains",
  "selectors": { "heading": "h1", "paragraphs": "p" }
}
```

You get the text of everything that matches, under `selectors` and the names you chose. If that is all you need, send `"formats": []` as well.

## Say what must be there

You know best what the page should hold. A page with prices needs a price:

```json
{
  "url": "https://example.com/pricing",
  "expect": { "contains": ["€"], "selectors": [".price"] }
}
```

`contains` lists texts that a visitor must see. Upper and lower case are the same. `selectors` lists CSS selectors that must match an element with visible content. Hidden text still appears in ordinary `selectors` results.

If the plain download lacks one of them, a browser opens the page. If it is still missing, `ok` is `false` and `error` has the code `incomplete` and the list `missing`. The content is there all the same, so you can see what the page shows instead.

## Read a PDF

Send the address of a PDF as you would send a page. You get its text page by page, with tables and headings where they can be told apart.

Look at the numbers in an important table yourself. A PDF only says where each character stands, so the rows are a good guess.

A scan has no text in it, and gives `empty_page`. A PDF that is longer than `max_bytes` gives `too_large`, so send a higher limit. At most 300 pages are read.

## All the options

| Field | Default | Meaning |
| --- | --- | --- |
| `url` | required | The page to read |
| `formats` | `["markdown", "metadata"]` | What to return |
| `main_content` | `true` | Leave out menus, footers and cookie notices |
| `frames` | `true` | Read the pages in frames as parts of the page. With `false`, nothing in a frame counts, for example if you want only what a business says itself, and not the booking form of another company in it |
| `selectors` | none | Names and CSS selectors for exact parts |
| `expect` | none | Texts and CSS selectors that must be on the page |
| `render` | `auto` | `auto`, `never` or `always` open a browser |
| `engine` | `auto` | `auto`, `http`, `blood` or `chromium` |
| `proxy` | `auto` | `auto`, `never` or `always` use the proxy |
| `country` | none | Two-letter country code for the proxy |
| `wait_for` | none | CSS selector to wait for in a browser, for up to 30 seconds |
| `scroll` | `false` | Scroll to the end to load more |
| `headers` | none | Extra headers. They are only sent to the site in `url`, and in a browser only by the page itself, not by frames of other sites in it. Scripts from others that the page runs as its own can send them too. `If-None-Match` and `If-Modified-Since` are refused. Use `etag` and `last_modified` on scrape and extract only |
| `respect_robots` | `true` | Turn off only for sites you own |
| `timeout_ms` | `30000` | Time for the whole read, from 1000 to 120000 |
| `max_bytes` | `5000000` | How much of a page to read, up to 20000000. A longer page is cut. Fewer pages are read at once when this is high |
| `max_age_ms` | `0` | Accept a copy from memory up to this old. The [cache size](configuration.md) is a setting |
| `if_hash` | none | The `content_hash` of an earlier result, to [see if the page changed](results.md#see-if-a-page-changed) |
| `etag`, `last_modified` | none | The same fields of an earlier result, to [let the site say it](results.md#let-the-site-say-it) |

`screenshot`, `wait_for` and `scroll` open a browser even if the page does not need one.

A field that is not in this list is an error, so a typing mistake never goes unnoticed.
