# Network safety

What the engine refuses to connect to, and why.

A program that opens any address can be tricked. Someone could ask it for `http://169.254.169.254/`, which on a cloud server hands out secrets, or for a service inside your network. This kind of attack is called SSRF.

The engine checks every connection before it is made. You do not have to turn anything on.

## What is refused

- Anything other than `http` and `https`
- Addresses with a user name or password in them
- Ports other than 80 and 443, unless you [allow more](configuration.md)
- Your own machine, private networks and link-local addresses
- Cloud metadata addresses
- Shared, reserved, test and multicast ranges
- IPv6 forms that hide one of these inside

The result is `invalid_url` or `address_not_allowed`.

Your own public addresses are not refused, because the engine cannot know them. If something listens there that only your network should reach, block it in your firewall for the machine that runs the engine.

## When it is checked

- **At the moment of connecting.** The name is looked up, the address is checked, and that same address is used. A DNS answer that changes in between makes no difference.
- **After every redirect.** A public page cannot send the reader to a private one. Login headers are dropped when a redirect leaves the site.
- **Inside the browser.** Browsers have no direct way out. Everything a page loads goes through a local gate with the same check.
- **Before the proxy.** The address is checked here first.

## Limits on each read

There is a limit on size, also after decompression, on redirects, on time, on reads at once and on how fast one site is asked for pages. The work on a page, such as writing it as Markdown, is done in a process of its own. That process is stopped when the time is up, whatever the page holds, and it gets none of your keys. Each read in a browser starts clean, with no cookies or storage from another.

## Reading a site on your own machine

For local development only:

```bash
bin/scrape fetch http://localhost:3000 --allow-private-networks --allowed-ports 3000
```

`serve` refuses this setting when other machines can reach it. The Lambda function always refuses it.

## Reporting a problem

If you find a way around these checks, please report it in private. See [SECURITY.md](../SECURITY.md).
