#!/usr/bin/env bash
# Turns the recording from e2e/scripts/demo.mjs into the README/social assets.
#
#   cd web && npx vite preview --port 4300 --strictPort &
#   PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
#     node e2e/scripts/demo.mjs        # prints videoStartOffsetSec / beatLengthSec
#   e2e/scripts/demo-gif.sh <offset> <length>
#
# Requires ffmpeg with libx264. Writes docs/assets/demo.gif, demo.mp4 and
# demo-poster.png.
set -euo pipefail

offset=${1:?usage: demo-gif.sh <start-offset-seconds> <duration-seconds>}
length=${2:?usage: demo-gif.sh <start-offset-seconds> <duration-seconds>}
fps=${FPS:-15}
width=${WIDTH:-960}

root=$(cd "$(dirname "$0")/../.." && pwd)
src=$(ls -t "$root"/e2e/demo-video/*.webm | head -1)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "source : $src"
echo "trim   : ${offset}s + ${length}s"

# GIF needs its own palette; the default one turns the purple UI into mush.
ffmpeg -v error -y -ss "$offset" -t "$length" -i "$src" \
  -vf "fps=$fps,scale=$width:-1:flags=lanczos,palettegen=stats_mode=diff" "$tmp/palette.png"

ffmpeg -v error -y -ss "$offset" -t "$length" -i "$src" -i "$tmp/palette.png" \
  -lavfi "fps=$fps,scale=$width:-1:flags=lanczos[x];[x][1:v]paletteuse=dither=bayer:bayer_scale=3" \
  -loop 0 "$root/docs/assets/demo.gif"

ffmpeg -v error -y -ss "$offset" -t "$length" -i "$src" \
  -c:v libx264 -pix_fmt yuv420p -crf 21 -movflags +faststart "$root/docs/assets/demo.mp4"

ffmpeg -v error -y -ss "$offset" -i "$src" -frames:v 1 "$root/docs/assets/demo-poster.png"

ls -lh "$root/docs/assets/demo.gif" "$root/docs/assets/demo.mp4" "$root/docs/assets/demo-poster.png"
