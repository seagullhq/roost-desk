#!/bin/sh
# Installs or upgrades roost-desk as a systemd service. The data in /var/lib/roost-desk
# is never touched.
#
#   sudo sh install.sh [path to the roost-desk binary]
#
# Without a path it takes the binary next to this script: build it with "task build".
set -eu

here=$(cd "$(dirname "$0")" && pwd)
binary=${1:-$here/roost-desk}
unit=$here/roost-desk.service
target=/opt/roost-desk/roost-desk

fail() {
	echo "error: $*" >&2
	exit 1
}

[ "$(id -u)" -eq 0 ] || fail "run as root: sudo sh install.sh"
[ -d /run/systemd/system ] || fail "systemd is required"
[ -f "$unit" ] || fail "missing $unit"
[ -f "$binary" ] || fail "missing $binary: build it with 'task build', or pass its path"
# a binary built on Windows or macOS without GOOS=linux would only fail at the start
[ "$(head -c 4 "$binary" | tail -c 3)" = ELF ] || fail "$binary is not a Linux binary"

mkdir -p /opt/roost-desk
# copied beside the target, then renamed: a running program can't be overwritten
install -m 0755 "$binary" "$target.new"
if [ -f "$target" ]; then
	cp -p "$target" "$target.old"
fi
mv -f "$target.new" "$target"
install -m 0644 "$unit" /etc/systemd/system/roost-desk.service

systemctl daemon-reload
systemctl enable roost-desk
systemctl restart roost-desk

# a wrong architecture or a busy port stops it right after the start
sleep 3
if ! systemctl is-active --quiet roost-desk; then
	journalctl -u roost-desk --no-pager -n 20 >&2 || true
	if [ -f "$target.old" ]; then
		mv -f "$target.old" "$target"
		systemctl restart roost-desk || true
		fail "the new version did not start: the previous binary is back"
	fi
	fail "roost-desk did not start"
fi
rm -f "$target.old"

address=$(hostname -I 2>/dev/null | awk '{print $1}')
echo
echo "roost-desk is running: http://${address:-localhost}:8080"
echo "(another port if ROOST_PORT or Server Settings changed it)"
echo
# written only while there are no users
code=$(journalctl -u roost-desk --no-pager 2>/dev/null | grep 'setup code' | tail -1 || true)
if [ -n "$code" ]; then
	echo "First setup (on an upgrade with users, ignore an old line):"
	echo "$code"
fi
echo
echo "WARNING: the panel uses plain HTTP. Open it only from a trusted network."
