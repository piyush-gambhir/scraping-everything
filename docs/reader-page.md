# Say who is reading

A page to publish, so that site owners know who you are and how to stop you.

A site only sees a name in its log. If the name leads to a page with a contact, its owner can write to you. If it does not, blocking you is all they can do.

## 1. Publish the page

Copy this to your own website, replace the parts in capitals, and take out what is not true for you:

```markdown
# About ACMEREADER

ACMEREADER reads public web pages for COMPANY. If it is in your log, this page says what it does and how to stop it.

**What it reads.** WHAT YOU READ, for example: the public pages of companies that our customers add to their list.

**What we do with it.** WHAT FOR, for example: we show opening hours and prices in our app. We do / do not use it to train AI models. We keep it for HOW LONG.

**How to recognise it.** It sends this user agent:

    Mozilla/5.0 (compatible; ACMEREADER/1.0; +https://YOUR-SITE.example/reader)

It comes from these addresses: YOUR ADDRESSES, or "changing cloud addresses".

**How it behaves.** It follows `robots.txt`. It opens at most two pages of a site at a time, and waits between them as long as your `Crawl-delay` says. After a `Retry-After` it stays away for that time, or for five minutes if that is shorter. It does not sign in, solve CAPTCHAs or pretend to be a person.

**How to stop it.** Add this to your `robots.txt`. It takes up to an hour to notice:

    User-agent: ACMEREADER
    Disallow: /

**Contact.** Write to READER@YOUR-SITE.example. We answer within HOW MANY days, and can delete what we have read.
```

Only promise what you do. If you turn off `respect_robots` for sites of your own, or use a [proxy](proxies.md), say so.

## 2. Set the name

```bash
export SCRAPE_USER_AGENT="Mozilla/5.0 (compatible; ACMEREADER/1.0; +https://YOUR-SITE.example/reader)"
```

The word after `compatible;` is the name that counts in `robots.txt`. If you leave that form out, it is the first word, as in `ACMEREADER/1.0`. Choose one word without spaces.

## 3. Check it

Read a page that shows your request back, or your own server's log, and look for the name.
