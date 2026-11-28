#!/bin/sh
# Copies the generated admin into the hub's embed directory: clears it first, keeps .gitkeep, skips dotfiles.
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
dest="$here/../internal/api/admin_dist"
mkdir -p "$dest"
find "$dest" -mindepth 1 ! -name .gitkeep -delete
(cd "$here/.output/public" && find . -type f ! -name '.*' ! -path '*/.*' -exec sh -c 'for f; do mkdir -p "$0/$(dirname "$f")"; cp "$f" "$0/$f"; done' "$dest" {} +)
echo "to-hub: $(find "$dest" -type f ! -name .gitkeep | wc -l | tr -d ' ') files in $dest"
