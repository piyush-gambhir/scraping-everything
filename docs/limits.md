# Limits

What the engine will not do, and what may go wrong.

## On purpose

- **It does not solve CAPTCHAs.** The result is `captcha`.
- **It does not disguise itself.** It sends an honest user agent and does not fake a browser fingerprint. Some sites will refuse it, and the result is `blocked`.
- **It does not sign in.** Pages behind a login give `login_required`.
- **It has no rules for single sites.** Every site is read the same way.
- **It does not store anything.** There are no accounts, no database and no job list. If your program stops during a crawl, the crawl stops too.
- **There is no hosted version.** You run it.

## Technical

| Limit | Value |
| --- | --- |
| Time for one read | 30 seconds, up to 120 |
| Time for one page in a browser | 20 seconds, or 30 with `wait_for` or `scroll` |
| Size of one page | 5 MB, up to 20 MB. A longer page is cut |
| Parts of one page | 1,000,000 elements and texts, 512 levels deep. A page with more is cut |
| Size of one result | 5 times `max_bytes`, and 1 MB. A page with more is cut |
| Pages of one PDF | 300. The rest is cut. A PDF over `max_bytes` is not read |
| Size of a screenshot | 30 MB |
| Columns or rows that one table cell covers | 100 |
| Addresses in one batch | 1000 |
| Pages in one crawl | 50, up to 10000 |
| Addresses in one map | 1000, up to 50000 |
| Length of an address to follow or list | 4000 characters |

## Things to know

- Finding the main content is a best guess. On an unusual page it can drop something you need, or keep something you do not. Try `"main_content": false`.
- Content that a site hides in a closed shadow root is missing. So is the content of frames with maps, videos, chats and adverts, on purpose.
- Leaving out hidden text is a filter, not a guarantee. A page can still slip in text that visitors do not see, such as white on white, and any page can write instructions in plain sight. Treat what comes back as text from a stranger. If a model reads it, give that model no tools or secrets that such a text could misuse.
- A scanned PDF has no text to read, and what people have filled in in a PDF form is missing.
- Blood Browser is at an early stage. It is optional, and Chromium takes over if it fails.
- A model can make mistakes, also when its answer matches your schema.

## Your part

Being able to read a page does not mean you may use its content in any way. Check the site's terms, copyright and privacy law where you are. Leave `respect_robots` on for sites that are not yours.
