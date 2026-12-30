# Yeongsa

<p align="center">
  <img src="https://img.shields.io/badge/License-GPL%203.0-blue">
  <img src="https://img.shields.io/badge/Go-2cd2e8">
</p>

A small secure mediaserver for sharing your own films and TV shows with someone
who is remote, not tech-savvy, and is not able to install additional apps on their device. 

- Simple UI
- No transcoding, no database, no accounts
- Movies and TV shows, with seasons, subtitles and several audio languages
- Watch progress and theme are kept in the viewer's own browser for 30 days
- The web server is one static Go program in an otherwise empty docker image


![](./yeongsa.png)
> *The screenshot media titles are for illustration only.*

> **There is no login.** Anyone who can reach the address can watch and download
> everything. Limit who can reach it with a firewall, and only share files you
> have the right to share.

## Expected folders structure

Each movie and each show has its own folder. Folder names give the title and
year.

```
media/
  movies/
    Summer Trip (2024)/
      Summer Trip (2024).mp4
      Summer Trip (2024).en.srt     optional subtitles
      poster.jpg                    optional
  tv/
    Garden Diaries (2023)/
      poster.jpg                    optional
      Season 1/
        Garden Diaries S01E01 - Sowing.mp4
        Garden Diaries S01E02.mp4
```

- Episodes are matched by `S01E02`, `S01.E02` or `1x02` in the file name.
- Season folders are `Season 1`, `Season 01` or `Specials`.
- Subtitles are `<video name>.srt` or `<video name>.<language>.srt`, saved as
  UTF-8.
- `poster.jpg`/`.png` and `backdrop.jpg`/`.png` that you add are always used.

## What plays

Nothing is re-encoded, so the video has to be something browsers understand.

| Your file | Result |
|---|---|
| MP4 with H.264 video and AAC or MP3 audio | Plays |
| MKV or MOV with the same | Repackaged into MP4 |
| Two or more audio languages | Repackaged into HLS, with a language menu |
| Text subtitles inside the file | Extracted |
| HEVC (H.265) video | Plays on some devices only |
| AC-3 or DTS audio only | Not shown, until you [convert the audio](#convert-audio-and-avi-files) |
| AVI files | Not shown, until you [convert them](#convert-audio-and-avi-files) |
| 10-bit H.264, older video codecs | Not shown. The `prep` log says why |
| Picture-based subtitles (DVD, Blu-ray) | Left out |

Repackaged copies are written to a `.prep` folder next to the video, so allow
about as much free space again for those files. Originals are never changed.

For a viewer far away, aim for 8 Mbit/s or less.

### Convert audio and AVI files

`scripts/convert-audio.sh` converts AC-3, E-AC-3, DTS, TrueHD and similar audio
to AAC, and AVI files to MP4. You run it yourself manually, before `prep`. It
needs ffmpeg installed.

```sh
scripts/convert-audio.sh /srv/media           # only lists what it would convert
scripts/convert-audio.sh --apply /srv/media   # converts
docker compose up -d --force-recreate         # lets prep and web scan again
```

You can also name one folder or file.

- Except in AVI files, video and subtitles are copied as they are, so only the
  audio takes time.
- A track is left alone if a playable track in the same language already exists.
  A commentary track does not count.
- Surround sound is mixed down to stereo. Add `--surround` to keep up to 5.1.
- Each original is kept next to the new file as `<name>.orig`, which yeongsa
  ignores. This doubles the space used. Once you have checked the result, delete
  the originals, or use `--delete-originals` to not keep them at all.
- Videos that stay hidden for another reason, such as 10-bit H.264, are skipped.

AVI files are handled differently:

- `Film.avi` becomes `Film.mp4`, with H.264 video and AAC audio. Re-encoding the
  video takes much longer than converting audio, and loses a little quality.
- An existing `Film.mp4` is never overwritten.
- AVI files usually do not say which language a track is. Name the tracks in
  order with three-letter codes, and check one result before converting the rest:

  ```sh
  scripts/convert-audio.sh --apply --languages rus,eng "/srv/media/tv/My Show"
  ```

- The names apply to every AVI file in that run.
- `.srt` files next to the video keep working. Subtitles inside an AVI file are
  left out.

## Run with Docker Compose

You need Docker, a domain name pointing at your server, and ports 80 and 443 for Caddy ACME to work.  
If you cannot use port 80 AND you have a dynamic public IP, you can [use DuckDNS](#with-duckdns) instead with a custom port.  
For every step on a fresh Linux machine, see
[Install on a Linux server](DEVELOP.md#install-on-a-linux-server).

```sh
git clone https://github.com/smallbitslabs-code/yeongsa.git
cd yeongsa
cp .env.example .env    # then edit it
docker compose up -d --build
docker compose logs prep
```

**If using pre-built images**
- Add `IMAGE_PREFIX=maksokami/yeongsa` to the .env file. This will pull the pre-built images from the [Docker Hub](https://hub.docker.com/u/maksokami).
- Skip `--build`:
```
docker compose pull
docker compose up -d
```

This starts three containers:

| Container | Job | Media folder | Network |
|---|---|---|---|
| `prep` | Runs once: repackages videos, fetches posters | read and write | internet |
| `web` | Serves the app | read only | none outside |
| `caddy` | TLS with a free Let's Encrypt certificate | none | ports 80, 443 |

**After adding or changing media files**, run this so that `prep` and `web` scan again:

```sh
docker compose up -d --force-recreate
```

### Certificates: with or without DuckDNS

Caddy gets a free certificate from Let's Encrypt, which first checks that the
domain is yours. Pick one of two ways:

| | Without DuckDNS (default) | With DuckDNS |
|---|---|---|
| Use it when | port 80 can reach this server | port 80 is taken or blocked  AND you can use DuckDNS |
| Domain | any | a free `<name>.duckdns.org` |
| Ports to open | 80 and 443 | 443 only (or any custom port you provide) |
| Secret needed | none | your DuckDNS token |

Docker's published ports bypass `ufw` and `firewalld`, so filter on your router
or cloud firewall.

#### Without DuckDNS

Set `DOMAIN` in `.env` and leave `COMPOSE_FILE` and `DUCKDNS_TOKEN` commented
out. If you only allow some countries, apply that to port 443. **Port 80 must be
open to every country**, because Let's Encrypt checks your domain from several
places. Caddy only answers certificate checks and redirects on that port.

#### With DuckDNS

Caddy puts a temporary record on your DuckDNS domain to prove it is yours, so
Let's Encrypt never connects to your server and port 80 is not used at all.

1. Sign in at [duckdns.org](https://www.duckdns.org/), create a domain, and set
   its IP to your public IP address. If that address changes now and then, set
   up one of DuckDNS's [updaters](https://www.duckdns.org/install.jsp): yeongsa
   does not update it for you.
2. Set these in `.env`. The token is at the top of the DuckDNS page.

   ```ini
   DOMAIN=yourname.duckdns.org
   COMPOSE_FILE=compose.yaml:compose.duckdns.yaml
   DUCKDNS_TOKEN=your-token
   ```

3. Start it, and watch for `certificate obtained successfully`. It can take a
   few minutes.

   ```sh
   docker compose up -d --build
   docker compose logs -f caddy
   ```

The first build takes a few minutes, because it compiles Caddy with the
[DuckDNS plugin](https://github.com/caddy-dns/duckdns). The versions are pinned
in [caddy-duckdns/go.mod](caddy-duckdns/go.mod). With published images
(`IMAGE_PREFIX`), `docker compose pull` downloads it ready made, as
`yeongsa-caddy-duckdns`. It needs Docker Compose 2.24.4
or newer (`docker compose version`). On Windows, separate the two file names
with `;` instead of `:`.

**Keep the token secret.** It can change your DuckDNS domains. If a request to
DuckDNS fails, Caddy's log can contain it, so remove it before you share a log.

To go back, comment both lines out again and run
`docker compose up -d --build --force-recreate`.

#### Another HTTPS port

If port 443 is taken too, set for example `HTTPS_PORT=8443` in `.env`, forward
that port on your router, and open `https://yourname.duckdns.org:8443`. This is
meant for DuckDNS: without it, port 80 is still needed, and it redirects to 443.

## Run with `docker run`

This starts only the web app, without TLS. Put your own TLS proxy in front of it
before exposing it to the internet. The DuckDNS option is for Compose only.

```sh
docker build --target web -t yeongsa-web .
docker build --target prep -t yeongsa-prep .

# Optional but recommended. Run again after adding files.
docker run --rm --user "$(id -u):$(id -g)" --read-only --tmpfs /tmp \
  --cap-drop=ALL --security-opt=no-new-privileges:true \
  -e TMDB_TOKEN -v /path/to/media:/media yeongsa-prep

docker run -d --name yeongsa --restart unless-stopped \
  --read-only -v /path/to/media:/media:ro \
  --user 65534:65534 --cap-drop=ALL --security-opt=no-new-privileges:true \
  --pids-limit=64 --memory=128m --cpus=0.5 \
  -e TZ=Europe/London -p 8080:8080 yeongsa-web
```

Without `prep`, only MP4 and WebM files are shown, and without their length.

## Time zone

The bottom of the page shows the version and when the library was last scanned
(the last restart). Set `TZ` to a zone name such as `Europe/London` or
`Australia/Sydney`, in `.env` for Compose or with `-e TZ=...` for `docker run`.
The default is UTC.

## Posters and titles

With a `TMDB_TOKEN` in `.env` (the free "API Read Access Token" from
[themoviedb.org](https://www.themoviedb.org/settings/api), not the shorter "API
Key"), `prep` downloads
posters, backgrounds, years and episode titles for folders it can match. If a
match is wrong, add the ID to the folder name:

```
Summer Trip (2024) [tt1234567]     IMDb ID
Summer Trip (2024) [tmdb-12345]    TMDB ID
```

Then delete that folder's `info.json`, `poster.jpg` and `backdrop.jpg` and run
again. With no match, the folder name is the title, and a card with the title is
shown when there is no poster. You can also write `info.json` yourself; `prep`
will not touch it:

```json
{ "title": "Summer Trip", "year": 2024, "episodes": { "S01E01": { "title": "Sowing" } } }
```

This product uses the TMDB API but is not endorsed or certified by TMDB.

## Troubleshooting

| Problem | Check |
|---|---|
| The library is empty | `web` runs as user 65534 and needs to read your files: `chmod -R o+rX /path/to/media` |
| A video is missing | `docker compose logs prep web` says why |
| `prep` cannot write | `PUID` and `PGID` in `.env` must own the media folder |
| Symlinked files are missing | Links that leave the media folder are refused on purpose |
| No certificate, without DuckDNS | Is port 80 open worldwide and does the domain point here? |
| No certificate, with DuckDNS | `docker compose logs caddy`. Are `DOMAIN` and `DUCKDNS_TOKEN` right? |
| `port is already allocated` | Something else uses port 80 or 443: see [With DuckDNS](#with-duckdns) |

## Development and security

See [DEVELOP.md](DEVELOP.md) and [SECURITY.md](SECURITY.md).

## License

[GPL-3.0](LICENSE). The bundled [hls.js](web/static/vendor/) is Apache-2.0.
