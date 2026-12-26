#!/bin/sh
# Starts the built images the way production does and checks that a video plays.
# Usage: scripts/smoke-test.sh WEB_IMAGE PREP_IMAGE
set -eu
web=$1
prep=$2
media=$(mktemp -d)
name=yeongsa-smoke-$$
trap 'docker rm -f "$name" >/dev/null 2>&1; rm -rf "$media"' EXIT

mkdir -p "$media/movies/Smoke (2000)"
chmod 755 "$media" "$media/movies" "$media/movies/Smoke (2000)"
user="$(id -u):$(id -g)"

docker run --rm --user "$user" -v "$media:/media" --entrypoint ffmpeg "$prep" -v error \
  -f lavfi -i testsrc=duration=2 -f lavfi -i sine=duration=2 \
  -c:v libx264 -pix_fmt yuv420p -c:a aac "/media/movies/Smoke (2000)/Smoke (2000).mkv"
docker run --rm --user "$user" -v "$media:/media" "$prep"

docker run -d --name "$name" --read-only -v "$media:/media:ro" --user 65534:65534 \
  --cap-drop=ALL --security-opt=no-new-privileges:true --pids-limit=64 --memory=128m --cpus=0.5 -e TZ=Asia/Seoul \
  -p 127.0.0.1:18080:8080 "$web" >/dev/null

base=http://127.0.0.1:18080
for _ in $(seq 30); do
  curl -fsS --noproxy '*' "$base/healthz" >/dev/null 2>&1 && break
  sleep 1
done
url=$(curl -fsS --noproxy '*' "$base/catalog.json" | grep -o '"url":"/v/[0-9a-f]*"' | cut -d'"' -f4)
[ -n "$url" ] || { echo "no video in the catalog"; docker logs "$name"; exit 1; }
# The image has no system time zone files, so this checks the built-in ones.
curl -fsS --noproxy '*' "$base/catalog.json" | grep -q '"updated":"[^"]*KST"'
[ "$(curl -s --noproxy '*' -r 0-99 -o /dev/null -w '%{http_code}' "$base$url")" = 206 ]
[ "$(curl -s --noproxy '*' -X POST -o /dev/null -w '%{http_code}' "$base/")" = 405 ]
docker exec "$name" /web -healthcheck
echo "smoke test passed"
