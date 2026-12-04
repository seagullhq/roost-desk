#!/bin/sh
# Installs or upgrades roost-desk as a systemd service. The data in /var/lib/roost-desk
# is never touched.
#
#   sudo sh install.sh [path to the roost-desk binary]
#
# With a path it installs that binary as it is. Without one:
#   - in a source checkout, it builds the checkout;
#   - else it installs the binary next to this script;
#   - else it downloads the sources and builds them. The branch or tag is
#     ROOST_REF (default main), the repository is ROOST_REPO:
#       sudo ROOST_REF=<branch> sh install.sh
# A build installs the needed packages with apt, and downloads Go, Node.js and pnpm
# into /var/cache/roost-desk-build, without touching the ones of the system.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
binary=${1:-$here/roost-desk}
unit=$here/roost-desk.service
target=/opt/roost-desk/roost-desk
repo=${ROOST_REPO:-https://github.com/seagullhq/roost-desk.git}
ref=${ROOST_REF:-main}
work=/var/cache/roost-desk-build
# major versions
node_major=26
pnpm_major=12

fail() {
	echo "error: $*" >&2
	exit 1
}

download() {
	curl -fsSL --proto '=https' --retry 3 -o "$2" "$1" || fail "download failed: $1"
}

# stops unless the file $1 has the SHA-256 $2
verify() {
	echo "$2  $1" | sha256sum -c --status || fail "wrong checksum: $1"
}

install_packages() {
	command -v apt-get >/dev/null || fail "building needs Ubuntu or Debian: pass a built binary"
	apt-get update
	DEBIAN_FRONTEND=noninteractive apt-get install -y ca-certificates curl git xz-utils libatomic1
}

# the exact Go version of go.mod, from go.dev
install_go() {
	version=$(awk '$1 == "go" { print $2; exit }' "$src/go.mod" | tr -d '\r')
	dir=$work/tools/go-$version
	[ ! -x "$dir/bin/go" ] || return 0
	echo "downloading Go $version..."
	name=go$version.linux-$go_arch.tar.gz
	download "https://dl.google.com/go/$name" "$work/$name"
	download "https://dl.google.com/go/$name.sha256" "$work/$name.sha256"
	verify "$work/$name" "$(cat "$work/$name.sha256")"
	rm -rf "$dir" "$dir.new"
	mkdir -p "$dir.new"
	tar -xzf "$work/$name" -C "$dir.new" --strip-components=1
	mv "$dir.new" "$dir"
	rm -f "$work/$name" "$work/$name.sha256"
}

# the latest Node.js of the major version, from nodejs.org
install_node() {
	url=https://nodejs.org/dist/latest-v$node_major.x
	download "$url/SHASUMS256.txt" "$work/node.sums"
	name=$(awk -v end="-linux-$node_arch.tar.xz" \
		'substr($2, length($2) - length(end) + 1) == end { print $2; exit }' "$work/node.sums")
	[ -n "$name" ] || fail "no Node.js $node_major for $node_arch"
	dir=$work/tools/${name%.tar.xz}
	[ ! -x "$dir/bin/node" ] || return 0
	echo "downloading ${name%.tar.xz}..."
	download "$url/$name" "$work/$name"
	verify "$work/$name" "$(awk -v name="$name" '$2 == name { print $1 }' "$work/node.sums")"
	rm -rf "$dir" "$dir.new"
	mkdir -p "$dir.new"
	tar -xJf "$work/$name" -C "$dir.new" --strip-components=1
	mv "$dir.new" "$dir"
	rm -f "$work/$name"
}

# builds $work/roost-desk from the checkout next to this script, or from a download
build() {
	case $(uname -m) in
	x86_64) go_arch=amd64 node_arch=x64 ;;
	aarch64) go_arch=arm64 node_arch=arm64 ;;
	*) fail "unsupported processor: $(uname -m)" ;;
	esac
	install_packages
	mkdir -p "$work/tools" "$work/home"
	chmod 700 "$work"
	src=$work/src
	rm -rf "$src" "$work/roost-desk"
	if [ -f "$here/go.mod" ]; then
		# built from a copy: no root-owned files in the checkout
		mkdir -p "$src"
		tar -C "$here" --exclude=.git --exclude=node_modules --exclude=./web/dist \
			--exclude=./roost-desk -cf - . | tar -C "$src" -xf -
	else
		echo "downloading $repo ($ref)..."
		git clone --depth 1 --branch "$ref" -- "$repo" "$src" || fail "cannot download the sources"
	fi
	[ -f "$src/go.mod" ] || fail "no go.mod in the sources"
	install_go
	go_dir=$dir
	install_node
	node_dir=$dir

	echo "building roost-desk..."
	# not "( ... ) || fail": that would turn off "set -e" inside
	(
		export HOME="$work/home" GOPATH="$work/go" GOCACHE="$work/go-cache"
		export PATH="$go_dir/bin:$node_dir/bin:$PATH"
		# CI: pnpm must not stop to ask questions
		export CI=true
		[ -x "$node_dir/bin/pnpm" ] || npm install -g "pnpm@$pnpm_major"
		cd "$src/web"
		pnpm install --frozen-lockfile --store-dir "$work/pnpm-store"
		pnpm run build
		cd "$src"
		CGO_ENABLED=0 go build -tags embed -o "$work/roost-desk" ./cmd/roost-desk
	)
	binary=$work/roost-desk
	unit=$src/roost-desk.service
}

# the unit of roost-desk.service, for when that file is not next to this script:
# keep the two the same
default_unit() {
	cat <<'EOF'
[Unit]
Description=roost-desk
After=network.target

[Service]
WorkingDirectory=/opt/roost-desk
ExecStart=/opt/roost-desk/roost-desk
Restart=on-failure
# stop only the panel: Podman keeps a monitor process of every container in this
# unit, and killing the whole group would hang the stop and take the services down
KillMode=process
# root: the panel installs the container engine and manages containers
User=root
# database and service files, kept across deploys in /var/lib/roost-desk
StateDirectory=roost-desk
StateDirectoryMode=0700
# optional settings, e.g. ROOST_ROOTS
EnvironmentFile=-/etc/roost-desk.env

[Install]
WantedBy=multi-user.target
EOF
}

[ "$(id -u)" -eq 0 ] || fail "run as root: sudo sh install.sh"
[ -d /run/systemd/system ] || fail "systemd is required"
# a given path is installed as it is
if [ $# -eq 0 ] && { [ -f "$here/go.mod" ] || [ ! -f "$binary" ]; }; then
	build
fi
[ -f "$binary" ] || fail "missing $binary"
# a binary built on Windows or macOS without GOOS=linux would only fail at the start
[ "$(head -c 4 "$binary" | tail -c 3)" = ELF ] || fail "$binary is not a Linux binary"

mkdir -p /opt/roost-desk
# copied beside the target, then renamed: a running program can't be overwritten
install -m 0755 "$binary" "$target.new"
if [ -f "$target" ]; then
	cp -p "$target" "$target.old"
fi
mv -f "$target.new" "$target"
installed=/etc/systemd/system/roost-desk.service
if [ -f "$unit" ]; then
	install -m 0644 "$unit" "$installed"
elif [ ! -f "$installed" ]; then
	# an installed unit stays: it may have local changes
	default_unit >"$installed"
	chmod 0644 "$installed"
fi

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
