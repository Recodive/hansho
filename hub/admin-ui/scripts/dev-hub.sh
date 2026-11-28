#!/bin/sh
# Starts a dev hub on 127.0.0.1:8090 with the admin on (password: correct-horse-battery).
#   sh scripts/dev-hub.sh           then `pnpm dev` serves http://localhost:3000/admin/ and proxies /admin/api here
#   sh scripts/dev-hub.sh --built   builds the real UI first (pnpm hub), so the hub itself serves it, with the real CSP, at http://localhost:8090/admin/ (Chrome or Firefox)
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
repo="$here/../.."
tmp="${TMPDIR:-/tmp}/hansho-admin-dev"
mkdir -p "$tmp"
public="https://localhost:3000"
if [ "${1:-}" = "--built" ]; then
  (cd "$here" && pnpm hub)
  public="https://localhost:8090" # the hub insists on https here; the same-origin check compares hosts only
fi
pids=""
trap 'for p in $pids; do kill "$p" 2>/dev/null || true; done' EXIT INT TERM
(cd "$repo/sdk/scripts/stubrelay" && go build -o "$tmp/stubrelay" main.go)
"$tmp/stubrelay" 127.0.0.1:0 >"$tmp/relay.log" 2>&1 &
pids="$pids $!"
i=0
while [ $i -lt 100 ]; do
  addr=$(sed -n 's/^listening //p' "$tmp/relay.log" | head -n 1)
  [ -n "$addr" ] && break
  i=$((i + 1)); sleep 0.1
done
[ -n "${addr:-}" ] || { echo "the stub relay did not start" >&2; exit 1; }
export HUB_ID=hub_dev HUB_RELAY_URL="http://$addr" HUB_ADMIN=true HUB_ADMIN_SPA=true HUB_ADMIN_PASSWORD=correct-horse-battery
[ -f "$tmp/master.key" ] || head -c 32 /dev/urandom | base64 >"$tmp/master.key" # kept, so the dev database stays readable
export HUB_MASTER_KEY="$(cat "$tmp/master.key")" HUB_DISPLAY_NAME="Dev Hub"
export HUB_PUBLIC_URL="$public" HUB_ADDR=127.0.0.1:8090 HUB_DB_PATH="$tmp/hub.db" HUB_KEY_PATH="$tmp/hub.key"
cd "$repo/hub" && go run ./cmd/hub serve
