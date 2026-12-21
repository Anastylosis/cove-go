#!/bin/sh
# Generate two short test clips (one mp4, one wmv) into dev/media, using the
# ffmpeg inside the pinned Cove image, for a rig with no real library (CI).
set -eu
cd "$(dirname "$0")"
mkdir -p media
IMAGE=$(sed -n 's/^ *image: *//p' docker-compose.yml)
ff() { docker run --rm --entrypoint ffmpeg -v "$PWD/media:/out" "$IMAGE" -loglevel error -y "$@"; }
ff -f lavfi -i testsrc=duration=8:size=640x360:rate=25 -f lavfi -i sine=duration=8 -shortest -c:v libx264 -c:a aac "/out/cove-go test clip.mp4"
ff -f lavfi -i testsrc2=duration=6:size=320x240:rate=25 -f lavfi -i sine=frequency=880:duration=6 -shortest -c:v wmv2 -c:a wmav2 "/out/cove-go-test-clip.wmv"
ls -l media

# A Stash library to import: a database with one tag, one performer and one
# studio, made by Stash itself.
STASH=stashapp/stash:v0.32.1
NAME=cove-go-make-stash
trap 'docker rm -fv "$NAME" >/dev/null 2>&1 || true' EXIT
docker rm -fv "$NAME" >/dev/null 2>&1 || true
docker run -d --name "$NAME" -v /root/.stash -p 127.0.0.1::9999 "$STASH" >/dev/null
URL=http://$(docker port "$NAME" 9999/tcp)
i=0
until curl -sf -o /dev/null "$URL/healthz"; do
	i=$((i + 1))
	[ "$i" -lt 60 ] || { echo "Stash did not come up" >&2; exit 1; }
	sleep 1
done
gql() { curl -sf "$URL/graphql" -H 'Content-Type: application/json' -d "$1"; }
gql '{"query":"mutation{setup(input:{configLocation:\"/root/.stash/config.yml\",stashes:[],databaseFile:\"/root/.stash/stash.sqlite\",generatedLocation:\"/root/.stash/generated\",cacheLocation:\"/root/.stash/cache\",storeBlobsInDatabase:true,blobsLocation:\"\"})}"}' >/dev/null
gql '{"query":"mutation{tagCreate(input:{name:\"cove-go-it Stash Tag\"}){id} performerCreate(input:{name:\"cove-go-it Stash Performer\"}){id} studioCreate(input:{name:\"cove-go-it Stash Studio\"}){id}}"}' |
	grep -q '"studioCreate":{"id"' || { echo "Stash refused the records" >&2; exit 1; }
docker stop "$NAME" >/dev/null # so that the database is written out whole
docker cp -q "$NAME:/root/.stash/stash.sqlite" media/stash.sqlite
# Stash keeps it in WAL mode, which needs a -shm file beside it even to read:
# Cove could not open it from the read-only /media.
python3 -I -c 'import sqlite3, sys; c = sqlite3.connect(sys.argv[1]); c.execute("pragma journal_mode=delete"); c.close()' media/stash.sqlite
rm -f media/stash.sqlite-shm media/stash.sqlite-wal
chmod 644 media/stash.sqlite
ls -l media
