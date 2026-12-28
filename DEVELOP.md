# Developing yeongsa

- [Install on a Linux server](#install-on-a-linux-server), to run it for real
- Below: working on the code

## Set up

The quickest way is to open the repository in the dev container
(`.devcontainer/`, supported by VS Code and GitHub Codespaces).

To set up by hand on Ubuntu or Debian:

1. Install ffmpeg and git: `sudo apt update && sudo apt install -y ffmpeg git`
2. Install Go 1.27 or newer from [go.dev/dl](https://go.dev/dl/). The packages
   in apt are usually too old. For example, on a 64-bit PC:

   ```sh
   sudo rm -rf /usr/local/go
   sudo tar -C /usr/local -xzf go1.27.5.linux-amd64.tar.gz
   echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.profile
   . ~/.profile && go version
   ```

3. Install Node 22 or newer (only for tests) from
   [nodejs.org](https://nodejs.org/en/download).
4. Install Docker (only for images): see
   [step 2 of the server install](#2-install-docker).
5. In the repository, install the test tools:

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
scripts              image smoke test, audio converter run by hand
web/static           the frontend (vanilla JS and CSS)
web/test, e2e        frontend and browser tests
caddy-duckdns        Caddy plus the DuckDNS plugin, its own Go module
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

## Updating Caddy

Dependabot updates the official image in `compose.yaml`, and the image and Go
module in `caddy-duckdns/`. Keep the Caddy version the same in both: after
`go get github.com/caddyserver/caddy/v2@<version>`, run `go mod tidy` there.

If the `govulncheck` step fails for that module, update the library it names to
the fixed version the same way (`go get <module>@<version>`).

## Install on a Linux server

These steps are for Ubuntu 24.04 or newer. Other distributions differ only in
how Docker is installed. You do not need Go or Node on the server.

### 1. Before you start

- A Linux machine that stays on, with room for your media. Allow about twice the
  size of files that need repackaging (MKV, or several audio languages).
- A domain name, with a DNS **A record** pointing at your public IP address. Only
  add an AAAA record if IPv6 really reaches the server.
- Ports 80 and 443 reachable from the internet. At home, forward both on your
  router to this machine.
- If you cannot use port 80, get a free `duckdns.org` domain and follow
  [With DuckDNS](README.md#with-duckdns). Then only the HTTPS port is needed.

### 2. Install Docker

These are the commands from
[Docker's own instructions](https://docs.docker.com/engine/install/ubuntu/)
(follow that page for Debian):

```sh
sudo apt update
sudo apt install ca-certificates curl git
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
sudo chmod a+r /etc/apt/keyrings/docker.asc

sudo tee /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: $(. /etc/os-release && echo "${UBUNTU_CODENAME:-$VERSION_CODENAME}")
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
EOF

sudo apt update
sudo apt install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo docker run hello-world
```

The commands below use `sudo docker`. Adding yourself to the `docker` group
avoids `sudo`, but gives your account the same power as root.

### 3. Get the code

```sh
git clone https://github.com/smallbitslabs-code/yeongsa.git
cd yeongsa
```

While the repository is private, git asks you to sign in. The
[GitHub CLI](https://cli.github.com/) (`gh auth login`) is the easiest way.

### 4. Prepare your media folder

Lay it out as described in the [README](README.md#folders), for example in
`/srv/media` with `movies/` and `tv/` inside. Then:

```sh
sudo chown -R "$(id -u):$(id -g)" /srv/media   # prep writes here as you
chmod -R u+rwX,go+rX /srv/media                # web (user 65534) reads it
```

### 5. Get the TMDB token

This is optional. Without it you get no downloaded posters or episode titles.

1. Create a free account at [themoviedb.org](https://www.themoviedb.org/).
2. Open [Settings → API](https://www.themoviedb.org/settings/api) and request
   developer (non-commercial) access.
3. On that page, copy the **API Read Access Token**. It is the very long one,
   starting with `eyJ`.

Do **not** use the shorter **API Key** on the same page. TMDB offers both, but
yeongsa only accepts the Read Access Token, which is sent in a header and so
never appears in a web address or a log.

### 6. Create `.env`

The token and your settings go in a file called `.env`, in the `yeongsa` folder
next to `compose.yaml`. Compose reads it automatically.

```sh
cp .env.example .env
chmod 600 .env      # only you can read it
nano .env
```

```ini
MEDIA_DIR=/srv/media
DOMAIN=watch.example.com
TMDB_TOKEN=eyJ...paste the whole token on one line, without quotes
TZ=Europe/London
PUID=1000
PGID=1000
```

- With DuckDNS, also set `COMPOSE_FILE` and `DUCKDNS_TOKEN`
  ([how](README.md#with-duckdns)). Without it, leave them commented out.
- `PUID` and `PGID` are the numbers printed by `id -u` and `id -g`.
- `timedatectl list-timezones` lists valid values for `TZ`.
- `.env` is ignored by git. Never commit it or paste the token anywhere else.

### 7. Set up the firewall

Allow port 80 from everywhere (certificates need it) and port 443 from the
countries you want. With DuckDNS, leave port 80 closed and open only the HTTPS
port. Keep everything else closed, and SSH limited to keys.

> **Docker bypasses `ufw` and `firewalld`.** Ports published by a container are
> open even if those tools say they are blocked. Filter countries on your router
> or your provider's cloud firewall. If it must be on this machine, the rules
> belong in Docker's
> [`DOCKER-USER` chain](https://docs.docker.com/engine/network/firewall-iptables/).

After setting it up, test from a connection that should be blocked.

### 8. Start it

```sh
sudo docker compose up -d --build
sudo docker compose logs -f prep     # Ctrl+C stops following, not the app
sudo docker compose ps               # web should be "healthy"
```

The first start can take a while if files need repackaging; the site comes up
when `prep` has finished. Then open `https://` followed by your domain.

To try it on your home network before you have a domain, run only the web app
and open `http://<server address>:8080`. This has no TLS, so do not forward that
port on your router:

```sh
sudo docker build --target web -t yeongsa-web .
sudo docker run --rm --read-only -v /srv/media:/media:ro --user 65534:65534 \
  --cap-drop=ALL --security-opt=no-new-privileges:true -p 8080:8080 yeongsa-web
```

### Day to day

| Task | Command, run in the `yeongsa` folder |
|---|---|
| Added or changed files, or `.env` | `sudo docker compose up -d --force-recreate` |
| A video has AC-3 or DTS audio | [`scripts/convert-audio.sh`](README.md#convert-audio-that-browsers-cannot-play), then recreate |
| See what went wrong | `sudo docker compose logs prep web caddy` |
| Stop | `sudo docker compose down` |
| Update | `git pull`, then `sudo docker compose pull --ignore-buildable caddy` and `sudo docker compose up -d --build --force-recreate` |

The containers start again by themselves after a reboot.

With published images, set `IMAGE_PREFIX=<dockerhub user>/yeongsa` in `.env`,
use `sudo docker compose pull` to update, and leave out `--build`. To go back to
an earlier build, set `TAG=sha-<commit>`.

### If something is wrong

| What you see | What to check |
|---|---|
| `TMDB_TOKEN is not set` in the `prep` log | The line is in `.env`, in the `yeongsa` folder, then recreate |
| `TMDB refused the token` | You copied the API Key instead of the Read Access Token, or only part of it |
| `no match on TMDB` | Add the ID to the folder name, see the [README](README.md#posters-and-titles) |
| No certificate in the `caddy` log | DNS points here and port 80 is open to every country. With DuckDNS, check the domain and token instead |
| Empty library | Step 4 permissions, and that `MEDIA_DIR` holds `movies/` and `tv/` |

Nothing needs a backup except your media and `.env`. Certificates are re-issued
if the `caddy_data` volume is lost, within Let's Encrypt's rate limits.

## Releasing

A release is a version number that stays put. You make one when `main` works
well and you want to be able to come back to exactly this build.

Three words you will meet:

- **Tag**: a name pinned to one commit, such as `v0.2.0`.
- **Release**: GitHub's page for a tag, with notes about what changed.
- **Image**: the packaged program that your server downloads from Docker Hub.

Merging to `main` is not a release. It publishes images named `latest` and
`sha-<commit>`, which show a version such as `0.1.0+abc1234`. GitHub may also
show a deployment called "release" afterwards. That is the name of the workflow
that publishes the images, and of the environment it runs in.

Publishing needs the repository variable `DOCKERHUB_USERNAME` and the secret
`DOCKERHUB_TOKEN`. Without the variable the publish step is skipped.

Everything up to step 5 happens in the browser, on the repository's GitHub page.

### 1. Pick the number

Versions have three parts, such as `1.4.2`. Raise one and set those after it to
zero.

| What changed | Raise | Example |
|---|---|---|
| Only fixes | the last | `0.1.0` to `0.1.1` |
| Something new | the middle | `0.1.1` to `0.2.0` |
| People must change their setup to update | the first | `0.2.0` to `1.0.0` |

While the first part is `0`, the project counts as young, and the middle number
may also cover changes to the setup.

### 2. Write the number into the code

The app shows the number in `internal/version/VERSION`, not the tag, so the two
must match. If the file already holds the number you want and no release has
used it, go to step 3.

1. Open `internal/version/VERSION` on GitHub and click the pencil.
2. Replace the number. No `v` here.
3. Click **Commit changes**, choose to create a new branch, and open the pull
   request.
4. Wait for the checks to pass, then merge.

### 3. Wait for `main` to be green

Open **Actions** and check that the newest `release` run for `main` has a green
tick. It takes about five minutes. If it failed, fix that first.

### 4. Publish the release

1. On the repository's front page, click **Releases** in the right-hand column
   (or **Create a new release** if there are none yet).
2. Click **Draft a new release**.
3. Open **Choose a tag**, type the number with a `v` in front, such as `v0.2.0`,
   and choose **Create new tag**.
4. Set **Target** to `main`.
5. Use the tag as the title. Click **Generate release notes**, then read them and
   add anything a user has to do when updating.
6. Click **Publish release**.

Publishing creates the tag, and the tag starts the workflow again.

### 5. Check the result

1. Under **Actions**, wait for the `release` run labelled with your tag. Every
   `publish` job must be green.
2. On Docker Hub, `yeongsa-web`, `yeongsa-prep` and `yeongsa-caddy-duckdns`
   should each list the new number, without the `v`. A release also moves
   `latest` to this build.

### 6. Update the server

`latest` moves with every merge, so name the version in `.env`:

```sh
IMAGE_PREFIX=<dockerhub user>/yeongsa
TAG=0.2.0
```

Then, in the `yeongsa` folder on the server:

```sh
git pull
sudo docker compose pull
sudo docker compose up -d --force-recreate
```

The bottom of the web page now shows the new number, with nothing after it. To go
back, put the previous number in `TAG` and run the last two commands again.

### If something goes wrong

| What happened | What to do |
|---|---|
| A job failed for a passing reason, such as a network error | Open the run and click **Re-run failed jobs** |
| The code has a bug | Fix it in a pull request, then release the next number |
| The tag does not match `VERSION` | Set `VERSION` to the next number and release that |
| The `publish` jobs were skipped | `DOCKERHUB_USERNAME` is not set |
| The run for your tag was cancelled | Wait for the other `release` runs to finish, then re-run it |

Never move or reuse a published number. Someone may already be running it.

### From the command line

Instead of step 4, you can push the tag yourself. This publishes the images but
creates no release page.

```sh
git switch main
git pull
git tag -a v0.2.0 -m v0.2.0
git push origin v0.2.0
```
