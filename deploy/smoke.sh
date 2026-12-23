#!/bin/sh
# Disposable local container. Never print its access key or cookie jar.
set -eu
umask 077
image=${1:-orbit:local}
bind=$(getent ahostsv4 localhost | awk 'NR==1 {print $1}')
test -n "$bind"
tmp=$(mktemp -d)
container=$(docker run -d --read-only --tmpfs /tmp:rw,noexec,nosuid,size=16m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges:true -p "$bind::8443" -p "$bind::8444" "$image")
cleanup() { docker rm -fv "$container" >/dev/null; rm -rf "$tmp"; }
trap cleanup EXIT
test "$(docker inspect --format '{{.Config.User}}' "$container")" = '65532:65532'
ready() {
  port=$(docker port "$container" 8443/tcp | awk -F: 'NR==1 {print $NF}')
  test -n "$port"
  url="https://localhost:$port"
  listener=$(docker port "$container" 8444/tcp | awk -F: 'NR==1 {print $NF}')
  test -n "$listener"
  curl -4kfsS --retry 8 --retry-connrefused --retry-delay 1 --max-time 5 "$url/healthz"
  test "$(curl -4ksS --max-time 5 -o /dev/null -w '%{http_code}' "https://localhost:$listener/stream")" = 403
}
login() {
  curl -4ksS -c "$tmp/cookies" --data-urlencode "key@$tmp/key" -o /dev/null -w '%{http_code}' "$url/login" > "$tmp/code"
  test "$(cat "$tmp/code")" = 303
}
ready
docker exec "$container" /orbit key > "$tmp/key"
test "$(curl -4ksS -o /dev/null -w '%{http_code}' "$url/api/settings")" = 401
login
curl -4kfsS -b "$tmp/cookies" "$url/" > "$tmp/home"
grep -q 'id="orbit-config"' "$tmp/home"
curl -4kfsS -b "$tmp/cookies" "$url/live" > "$tmp/live"
grep -q 'src="/feed.js"' "$tmp/live"
curl -4kfsS -b "$tmp/cookies" "$url/feed.js" > "$tmp/feed"
grep -q '/api/live?compact=1' "$tmp/feed"
for file in frontend/*; do
  test "$file" != frontend/index.html || continue
  curl -4kfsS --max-time 5 "$url/${file##*/}" | cmp - "$file"
done
test "$(curl -4ksS -o /dev/null -w '%{http_code}' "$url/does-not-exist")" = 404
if [ "${ORBIT_BROWSER_TEST:-}" = 1 ]; then
  python3 tests/browser.py "$url/" "$tmp/key"
fi
curl -4kfsS -b "$tmp/cookies" -X PATCH -H 'Content-Type: application/json' \
  -d '{"dotSpeed":3}' "$url/api/settings" > "$tmp/updated"
curl -4kfsS -b "$tmp/cookies" -X PATCH -H 'Content-Type: application/json' \
  -d '{"groupBy":"custom"}' "$url/api/live/settings" > "$tmp/organization"
docker restart "$container" >/dev/null
ready
test "$(curl -4ksS -b "$tmp/cookies" -o /dev/null -w '%{http_code}' "$url/api/settings")" = 401
login
curl -4kfsS -b "$tmp/cookies" "$url/api/settings" | cmp - "$tmp/updated"
curl -4kfsS -b "$tmp/cookies" "$url/api/live/settings" | cmp - "$tmp/organization"
echo "Verified dashboard access, compact feed assets and persistent settings."
