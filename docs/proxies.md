# Proxies

Send some reads through your own proxy account.

You do not need a proxy to start. Add one if a site refuses your server's address, or if you need the page as seen from another country.

## Set it up

Bring the address from your own proxy provider:

```bash
export SCRAPE_PROXY_URL="http://user:password@proxy.example:8000"
```

The address can have two placeholders. They are filled in for each read:

| Placeholder | Filled in with |
| --- | --- |
| `{country}` | The `country` of the request |
| `{session}` | A new random value for each read, so that a read keeps one address from start to end |

For example: `http://user-country-{country}-session-{session}:password@proxy.example:8000`. Your provider's guide has the exact form.

If the address has `{country}`, also set the country to use when a request names none:

```bash
export SCRAPE_PROXY_COUNTRY=us
```

## When it is used

| `proxy` | What happens |
| --- | --- |
| `auto` | The direct way goes first. The proxy is used if the site refused the address (403, 429 or a dropped connection), or if you set `country` |
| `never` | Never |
| `always` | For every read |

With `auto`, a proxy is not tried when `robots.txt` says no, or for a 401, a 404 or a CAPTCHA. It would not be a right answer to any of those.

## Keep the cost down

Proxy providers often charge by the amount of data. `usage.proxy_bytes` on each result says how much went through. Set `SCRAPE_PROXY_MAX_BYTES` to start no more reads through the proxy after that many bytes. Reads that have begun go on to their end, so the total can be higher. The count starts again when the program restarts.

## Safety

The page's address is still checked here before the proxy gets it. The proxy's own address may be a private one, because you set it.
