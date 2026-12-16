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
