# Security policy

## Supported versions

Security fixes are applied to the `main` branch.

## Reporting a vulnerability

Use GitHub's private vulnerability reporting for this repository:

1. Open the **Security** tab.
2. Select **Report a vulnerability**.
3. Include steps to reproduce, the affected endpoint and the impact.

Do not open a public issue for a suspected vulnerability. Never include API keys, cookies or
scraped personal data.

## Running the API safely

The API is meant for local or private use. Before you expose it to a network, know that:

- Only the `/platform/admin` endpoints require an API key. Extraction, job and dashboard endpoints
  can be called without one.
- It fetches the URLs it is given, so callers can reach anything the server can reach. Put it behind
  an authenticating proxy, and block its access to internal networks and cloud metadata addresses.
- The passwords in `docker-compose.yml` and `config/pgadmin_servers.json` are for local development.
  Change them everywhere else.
- Keep provider keys in `.env`, which Git ignores.
