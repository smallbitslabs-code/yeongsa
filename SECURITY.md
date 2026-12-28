# Security

## Reporting a problem

Please do not open a public issue. Use **Security → Report a vulnerability** on
the GitHub repository. Only the latest version on `main` is fixed.

## What yeongsa protects

- The server only reads. It accepts `GET` and `HEAD`.
- Only files found at startup can be requested, and symlinks cannot leave the
  media folder.
- The web image contains one static program: no shell and no libraries.
- In the Compose setup it runs as an unprivileged user, on a read-only file
  system, with no capabilities and no route to the internet.
- A strict Content Security Policy only allows the app's own files.
- With the optional DuckDNS setup, only the `caddy` container gets the token.

## What it does not protect

- There is **no authentication**. Everyone who can reach it can watch and
  download everything. Restrict access with your firewall.
- There is no rate limiting. A determined visitor can use up your bandwidth.
- With DuckDNS, anyone who learns your token can point your DuckDNS domains
  elsewhere and get certificates for them. Caddy's log can contain it when a
  request to DuckDNS fails. If it leaks, make a new one at duckdns.org.
- `prep` runs ffmpeg on your media. It is limited to local files, but only give
  it files you trust.
