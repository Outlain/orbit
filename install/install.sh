#!/bin/sh
# Install one Orbit collector on a Linux systemd host. Run from a directory
# containing the reviewed installer, matching binary and release checksums.
set -eu
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
fail() { printf '%s\n' "$*" >&2; exit 1; }
usage="Usage: sudo sh install.sh INSTANCE [--configure | --pair | --upgrade]"
[ "$#" -ge 1 ] && [ "$#" -le 2 ] || fail "$usage"
instance=$1
action=${2:-install}
case "$instance" in
  ''|[!a-z]*|*[!a-z0-9-]*) fail "Use a short lowercase instance name, starting with a letter." ;;
esac
[ "${#instance}" -le 20 ] || fail "Use at most 20 characters."
case "$action" in
  install|--configure|--pair|--upgrade) ;;
  *) fail "$usage" ;;
esac
[ "$(id -u)" -eq 0 ] || fail "Run as root."
[ -d /run/systemd/system ] || fail "This installer requires systemd."
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) fail "Use a supported 64-bit AMD or ARM system." ;;
esac

user=orbit-$instance
configdir=/etc/orbit/$instance
config=$configdir/config.json
state=/srv/orbit/$instance
binary=/usr/local/lib/orbit/$instance
template=/etc/systemd/system/orbit-agent@.service
unit=orbit-agent@$instance.service
as_agent() { runuser -u "$user" -- "$binary" "$@"; }
stage=$(mktemp -d /tmp/orbit-install.XXXXXXXXXX)
tty_state=
cleanup() {
  if [ -n "$tty_state" ]; then stty "$tty_state"; fi
  rm -rf "$stage"
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP

if [ "$action" = install ] || [ "$action" = --upgrade ]; then
  file=orbit-agent-linux-$arch
  [ -f "$file" ] && [ -f SHA256SUMS ] || fail "Download $file and SHA256SUMS first."
  install -m 0600 "$file" "$stage/$file"
  awk -v file="$file" '$2==file {print $1 "  " file}' SHA256SUMS > "$stage/selected"
  (cd "$stage" && sha256sum --strict -c selected) || fail "Collector checksum failed."
fi
cat > "$stage/service" <<'UNIT'
[Unit]
Description=Orbit collector %i
Wants=network-online.target
After=network-online.target

[Service]
User=orbit-%i
Group=orbit-%i
ExecStart=/usr/local/lib/orbit/%i run -config /etc/orbit/%i/config.json -state /srv/orbit/%i
Restart=on-failure
RestartSec=15s
TimeoutStopSec=15s
NoNewPrivileges=yes
UMask=0077
ProtectSystem=strict
ProtectHome=read-only
ReadWritePaths=/srv/orbit/%i
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelLogs=yes
ProtectKernelModules=yes
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
RestrictRealtime=yes
CapabilityBoundingSet=
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6
LockPersonality=yes

[Install]
WantedBy=multi-user.target
UNIT

# Only root may write parent directories containing service programs and
# settings. Preserve permissions of any existing, more restrictive directories.
for parent in /usr/local/lib/orbit /etc/orbit /srv/orbit; do
  [ ! -L "$parent" ] || fail "Refusing a symbolic link as an installation directory."
  if [ ! -e "$parent" ]; then install -d -m 0755 "$parent"; fi
  [ "$(find "$parent" -maxdepth 0 -type d -user root ! -perm /022 -print)" = "$parent" ] || fail "Unsafe installation directory permissions."
done
if [ -e "$template" ]; then
  cmp -s "$template" "$stage/service" || fail "Existing systemd template differs. Review before continuing."
else
  install -m 0644 "$stage/service" "$template"
fi
systemctl daemon-reload

if [ "$action" = install ]; then
  if id "$user" >/dev/null 2>&1 || getent group "$user" >/dev/null; then fail "Account already exists. Choose another instance name or use --configure, --pair or --upgrade."; fi
  for path in "$configdir" "$binary" "$state"; do
    if [ -e "$path" ] || [ -L "$path" ]; then fail "Instance path already exists."; fi
  done
  useradd --system --no-create-home --user-group --home-dir "$state" --shell /usr/sbin/nologin "$user"
  install -d -m 0750 -o root -g "$user" "$configdir"
  install -d -m 0700 -o "$user" -g "$user" "$state"
  install -m 0755 "$stage/$file" "$binary"
  touch "$configdir/.managed"
else
  [ -f "$configdir/.managed" ] && [ -x "$binary" ] && id "$user" >/dev/null || fail "No matching installation."
fi

if [ "$action" = --upgrade ]; then
  install -m 0755 "$stage/$file" "$binary.new"
  mv -f "$binary.new" "$binary"
  systemctl restart "$unit"
  echo "Updated $unit. Confirm connectivity in Orbit."
  exit 0
fi
if [ "$action" = install ] || [ "$action" = --configure ]; then
  as_agent configure > "$stage/config" || fail "Fix the settings and run this installer with --configure."
  install -m 0640 -o root -g "$user" "$stage/config" "$config.new"
  mv -f "$config.new" "$config"
fi
if ! as_agent check -config "$config"; then
  echo "Inspect $config and grant only local read access to any required credential files."
  echo "Run this installer with --pair after correcting the issue."
  exit 1
fi

if [ "$action" = --pair ] || [ ! -f "$state/identity.json" ]; then
  if [ -e "$state/identity.json" ]; then
    echo "Revoke this instance in Orbit before replacing its identity."
    printf 'Type REPAIR to replace the saved identity > '
    read -r reply
    [ "$reply" = REPAIR ] || fail "Cancelled."
    systemctl stop "$unit"
    runuser -u "$user" -- rm -f -- "$state/identity.json"
  fi
  printf 'Trusted collector CA SHA-256 fingerprint > '
  read -r fp
  if [ -t 0 ]; then
    tty_state=$(stty -g)
    stty -echo
  fi
  if ! as_agent pair -config "$config" -state "$state" -fingerprint "$fp"; then
    fail "Pairing failed. Check the invitation and retry this installer with --pair."
  fi
  if [ -n "$tty_state" ]; then stty "$tty_state"; tty_state=; fi
  printf '\n'
fi
systemctl enable "$unit"
systemctl restart "$unit"
echo "Started $unit. Confirm the node in Orbit."
