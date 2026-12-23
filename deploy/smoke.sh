#!/bin/sh
# Run after building the simulation image. Only the local machine can reach it.
set -eu
image=${1:-orbit:local}
bind=$(getent ahostsv4 localhost | awk 'NR==1 {print $1}')
test -n "$bind"
container=$(docker run -d --read-only --tmpfs /tmp:rw,noexec,nosuid,size=16m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges:true -p "$bind::8080" "$image")
cleanup() { docker rm -f "$container" >/dev/null; }
trap cleanup EXIT
port=$(docker port "$container" 8080/tcp | awk -F: 'NR==1 {print $NF}')
test -n "$port"
url="http://localhost:$port"
curl -4fsS --retry 8 --retry-connrefused --retry-delay 1 --max-time 5 "$url/" | cmp - frontend/index.html
for file in frontend/*; do
  curl -4fsS --max-time 5 "$url/${file##*/}" | cmp - "$file"
done
test "$(curl -4sS -o /dev/null -w '%{http_code}' "$url/does-not-exist")" = 404
test "$(docker exec "$container" id -u)" != 0
