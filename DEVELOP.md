# Developing yeongsa

## Set up

The quickest way is to open the repository in the dev container
(`.devcontainer/`, supported by VS Code and GitHub Codespaces).

To set up by hand, install:

- Go 1.27 or newer
- Node 22 or newer (only for tests)
- ffmpeg
- Docker with Compose (for images)

```sh
npm ci --ignore-scripts
npx playwright install --with-deps chromium
```

The server has no Go dependencies and the frontend has no build step.

## Run it

```sh
mkdir -p media/movies media/tv      # ignored by git; add a few videos
go run ./cmd/prep -media ./media    # set TMDB_TOKEN for posters
go run ./cmd/web -media ./media     # http://localhost:8080
```

Frontend files are built into the binary, so restart `web` after editing them.

## Tests

Write the test first, watch it fail, then write the code.

```sh
go test ./...        # parsers, scanner, server security, prep with real ffmpeg
npm test             # watch progress and catalog logic
npm run test:e2e     # real browser against real binaries
scripts/smoke-test.sh yeongsa-web yeongsa-prep   # built images, locked down
```

To fuzz a parser:
`go test ./internal/naming -run=XXX -fuzz=FuzzParsers -fuzztime=30s`.

## Layout

```
cmd/web, cmd/prep    the two programs
internal/naming      titles, seasons, episodes, subtitle names
internal/library     scans the media folder; builds the catalog and file list
internal/server      the read-only HTTP server
internal/subtitle    SRT to WebVTT
internal/prep        ffmpeg work and artwork
internal/tmdb        TMDB client
web/static           the frontend (vanilla JS and CSS)
web/test, e2e        frontend and browser tests
```

## Rules to keep

- A request path is only looked up in the table built at startup. Never build a
  file path from a request.
- Only `GET` and `HEAD`. No uploads, forms or query parameters.
- Put text on the page with text nodes (`textContent`), never `innerHTML`.
- No inline scripts or styles: the security policy blocks them.
- `web` makes no outbound requests and holds no secrets.
- `prep` never modifies or deletes a file you supplied.
- New dependencies need a good reason.

## Sending a change

1. Branch from `main`: `git switch -c my-change`.
2. Commit with a message that says why.
3. Push and open a pull request. The `test` workflow must pass.
4. After review, merge. Do not push to `main` directly.

Never commit `.env`, tokens or media.

## Updating hls.js

```sh
npm pack hls.js@<version>
```

Compare the file's hash with `npm view hls.js@<version> dist.integrity`, copy
`dist/hls.min.js` and `LICENSE` into `web/static/vendor/`, update the version
and SHA-256 in that folder's README, and run all tests.

## Running in production

1. Use a supported Linux server with automatic security updates and Docker.
2. Allow ports 80 (everyone) and 443 (the countries you want). Close the rest,
   and keep SSH to keys only.
3. Follow the Compose steps in the [README](README.md). Keep `.env` readable
   only by you: `chmod 600 .env`.
4. Check health with `docker compose ps`; `web` should be `healthy`.

Update:

```sh
git pull
docker compose pull caddy
docker compose up -d --build --force-recreate
```

With published images, use `docker compose pull` and leave out `--build`. To go
back, set `TAG=sha-<commit>` in `.env`.

Nothing needs a backup except your media and `.env`. Certificates are re-issued
if the `caddy_data` volume is lost, within Let's Encrypt's rate limits.

## Releasing

Every merge to `main` publishes `latest` and `sha-…` images, which show the
version with the commit, for example `0.1.0+abc1234`. To release, set the number
in `internal/version/VERSION`, merge it, then push the matching tag such as
`v1.0.0` to also publish `1.0.0`.
