# Security policy

## Report a vulnerability

Use GitHub's private vulnerability reporting: open the **Security** tab of this repository and select
**Report a vulnerability**. Say how to repeat it and what an attacker gains. A way around the network
checks is always worth a report.

Do not open a public issue. Never send API keys, cookies or personal data.

Fixes go to the `main` branch and the newest release.

## What the program protects against

The program opens addresses that strangers may have chosen. It is built so that they cannot use it to
reach your own network.

- Every connection to a page is made in one place, `internal/netguard`. It looks the name up, checks the
  address and connects to that same address. [docs/network-safety.md](docs/network-safety.md) lists what is
  refused.
- Browsers have no direct way out. They are started with a proxy on loopback, `internal/egress`, which
  makes the same check and needs a password that is new for each read. A test opens a hostile page in each
  browser and tries `fetch`, images, frames, redirects, workers, WebSockets, popups, WebRTC and WebTransport.
  It runs in the headless shell and in full Chromium, because they take different switches. If a request did
  leave without the proxy, Chromium's resolver finds no address for it, this machine's included.
- A test fails if any other package makes a connection of its own.
- Each read has its own browser context. Browsers get none of the program's environment variables, talk to
  it over a pipe and not a port, and stop when it stops.
- The work on a page is done in a child process without our environment, which is killed when the time is up
  or when it takes more than 1 GB. A Go program that uses the `scrape` package has to ask for this with
  `Config.Worker`. Without it, `New` logs a warning.
- On Linux, other processes of the same user cannot read the program's memory or environment.
- Page text goes to a model as data, without tools, and only an answer that matches the schema is accepted.

## What it does not protect against

- **A page that breaks out of a browser.** Its code would run as the program's user and could open
  connections of its own, around the proxy. Chromium has a sandbox against this. Blood Browser has none.
  Run the program in a container, away from anything that matters, and block private networks and cloud
  metadata addresses in the firewall too.
- **Your own public addresses.** Every public address is allowed, and the program cannot know which are
  yours: a router's admin page on its public side, a service that only trusts your network, neighbours in
  your cloud with public IPv6. Block those in the firewall for the machine or container that runs this.
- **An outside proxy that looks names up again.** The address is checked here first, but your proxy provider
  connects from its own network, to whatever address it finds.
- **Many callers with one token.** There is one token and no accounts. Callers share the limits.
- **Wrong or hostile content.** What a page says, and what a model takes from it, can be false.

## Chromium's sandbox

Chromium builds its sandbox from Linux user namespaces. Docker's default rules block those, and then
Chromium does not start. You have three choices:

1. **Allow it.** Start the container with `--security-opt seccomp=docker/seccomp.json`. This is Docker's own
   profile with one more rule, for `clone`, `unshare` and `chroot`. It works without root, without extra
   capabilities, with `no-new-privileges` and with a read-only file system. `docker-compose.yml` does this.
   Some hosts also block user namespaces for every program, for example with AppArmor on Ubuntu 24.04.
2. **Turn it off.** Set `SCRAPE_CHROMIUM_NO_SANDBOX=true`. A page that breaks into the browser is then
   stopped only by the container. AWS Lambda does not allow user namespaces, so there this is the only way
   to use Chromium.
3. **Use no browser.** Send `"render": "never"`.

`scrape doctor` says whether the sandbox works. The program never turns it off by itself.

## Blood Browser

Blood Browser is new, pre-alpha software. It has had no security audit, and its authors say that its
processes are not a sandbox. This is how we use it:

- It is off unless `SCRAPE_BLOOD_PATH` is set. The images set it. Turn it off there with
  `-e SCRAPE_BLOOD_PATH=`.
- The images pin the version and its SHA-256.
- We tested version 0.1.12: all the traffic of our hostile test page went through the proxy. Another version
  may behave differently. Run the tests again before you change it.

## If you run the API

- It listens on `127.0.0.1` and refuses any other address without `SCRAPE_TOKEN`. Use a long random token,
  and HTTPS in front.
- Without a token it only answers to loopback names, so that a website cannot reach it through a visitor's
  browser.
- A caller has 30 seconds to send a request and 30 to accept the answer, with or without a token. After that
  the connection is closed.
- `SCRAPE_ALLOW_PRIVATE_NETWORKS` is for development on your own machine.
- Keep keys in the environment. They have no command line options, and they are not written to logs, errors,
  results or metrics.
