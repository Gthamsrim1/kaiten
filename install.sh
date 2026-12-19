#!/usr/bin/env bash
set -euo pipefail

REPO=Gthamsrim1/kaiten
PREFIX=$HOME/.local/bin
VERSION=""
DEPS=1
YES=0
UNINSTALL=0

usage() {
	cat <<EOF
Usage: install.sh [options]
  --system           install to /usr/local/bin instead of ~/.local/bin
  --prefix DIR       install to DIR
  --version vX.Y.Z   install this release instead of the newest
  --no-deps          do not install uidmap, passt or util-linux
  -y, --yes          run sudo steps without asking
  --uninstall        remove kaiten (images and containers are kept)
EOF
	exit "${1:-0}"
}
while [ $# -gt 0 ]; do
	case $1 in
	--system) PREFIX=/usr/local/bin ;;
	--prefix) PREFIX=$2; shift ;;
	--version) VERSION=$2; shift ;;
	--no-deps) DEPS=0 ;;
	-y | --yes) YES=1 ;;
	--uninstall) UNINSTALL=1 ;;
	-h | --help) usage ;;
	*) echo "unknown option $1" >&2; usage 1 ;;
	esac
	shift
done

if [ -t 1 ]; then B=$'\e[1m' G=$'\e[32m' Y=$'\e[33m' R=$'\e[31m' N=$'\e[0m'; else B="" G="" Y="" R="" N=""; fi
step() { echo "${B}==>${N} $*"; }
ok() { echo "  ${G}✓${N} $*"; }
warn() { echo "  ${Y}!${N} $*"; }
die() { echo "${R}error:${N} $*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

SUDO=""
[ "$(id -u)" -ne 0 ] && SUDO=sudo
asroot() {
	echo "  ${B}\$ ${SUDO:+sudo }$*${N}"
	if [ "$YES" = 0 ] && [ -r /dev/tty ]; then
		read -r -p "  run it? [Y/n] " a </dev/tty || a=n
		case $a in [nN]*) warn "skipped"; return 1 ;; esac
	fi
	$SUDO "$@"
}

BIN=$PREFIX/kaiten
if [ "$UNINSTALL" = 1 ]; then
	step "removing $BIN"
	[ -x "$BIN" ] && [ -f "${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/kaiten-boot.service" ] && { "$BIN" system boot --disable || true; }
	if [ -w "$PREFIX" ]; then rm -f "$BIN"; else asroot rm -f "$BIN"; fi
	[ -f /etc/apparmor.d/kaiten ] && asroot sh -c 'apparmor_parser -R /etc/apparmor.d/kaiten; rm -f /etc/apparmor.d/kaiten' || true
	echo "Images and containers are kept in ${XDG_DATA_HOME:-$HOME/.local/share}/kaiten; delete that directory to remove them."
	exit 0
fi

step "checking this machine"
[ "$(uname -s)" = Linux ] || die "kaiten runs on Linux only"
case $(uname -m) in
x86_64 | amd64) ARCH=amd64 ;;
aarch64 | arm64) ARCH=arm64 ;;
*) die "no kaiten build for $(uname -m); build from source with Go" ;;
esac
read -r KMAJ KMIN _ <<<"$(uname -r | tr '.-' '  ')"
if [ "$KMAJ" -lt 5 ] || { [ "$KMAJ" -eq 5 ] && [ "$KMIN" -lt 11 ]; }; then
	die "kernel $(uname -r) is too old: kaiten needs 5.11+ for rootless overlayfs"
fi
ok "Linux $(uname -r), $ARCH"

fetch() { if have curl; then curl -fsSL "$@"; else wget -qO- "$@"; fi; }
if [ -z "$VERSION" ]; then
	VERSION=$(fetch "https://api.github.com/repos/$REPO/releases/latest" |
		sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p') || true
	[ -n "$VERSION" ] || die "could not find the latest release; pass --version"
fi
step "installing kaiten $VERSION to $BIN"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
URL=https://github.com/$REPO/releases/download/$VERSION
if fetch "$URL/kaiten-linux-$ARCH" >"$TMP/kaiten" 2>/dev/null && fetch "$URL/SHA256SUMS" >"$TMP/SHA256SUMS" 2>/dev/null; then
	(cd "$TMP" && grep " kaiten-linux-$ARCH\$" SHA256SUMS | sed "s/kaiten-linux-$ARCH/kaiten/" | sha256sum -c --quiet) ||
		die "checksum mismatch for kaiten-linux-$ARCH"
	ok "downloaded and verified the release binary"
elif have go; then
	warn "release $VERSION has no prebuilt binary; building it with $(go version | cut -d' ' -f3)"
	GOBIN=$TMP CGO_ENABLED=0 GOFLAGS=-trimpath go install -ldflags="-s -w" "github.com/$REPO/cmd/kaiten@$VERSION"
	ok "built from source"
else
	die "release $VERSION has no binary for $ARCH and Go is not installed (https://go.dev/dl)"
fi
chmod 755 "$TMP/kaiten"
if mkdir -p "$PREFIX" 2>/dev/null && [ -w "$PREFIX" ]; then
	mv "$TMP/kaiten" "$BIN"
else
	asroot install -m 755 "$TMP/kaiten" "$BIN" || die "could not write $BIN"
fi
ok "$("$BIN" version | head -1)"
case ":$PATH:" in *":$PREFIX:"*) ;; *) warn "$PREFIX is not on your PATH; add: export PATH=\"$PREFIX:\$PATH\"" ;; esac

missing=()
have newuidmap || missing+=(uidmap)
have pasta || missing+=(passt)
have nsenter || missing+=(nsenter)
pkg() {
	case $1:$2 in
	apt-get:uidmap) echo uidmap ;;
	dnf:uidmap) echo shadow-utils ;;
	apk:uidmap) echo shadow-uidmap ;;
	*:uidmap) echo shadow ;;
	apk:nsenter) echo util-linux-misc ;;
	*:nsenter) echo util-linux ;;
	*) echo "$2" ;;
	esac
}
if [ "${#missing[@]}" -gt 0 ] && [ "$DEPS" = 1 ]; then
	step "installing what is missing: ${missing[*]}"
	mgr=""
	for m in apt-get dnf pacman zypper apk; do have "$m" && { mgr=$m; break; }; done
	pkgs=()
	for d in "${missing[@]}"; do pkgs+=("$(pkg "$mgr" "$d")"); done
	case $mgr in
	apt-get) asroot sh -c "apt-get update -qq && apt-get install -y ${pkgs[*]}" ;;
	dnf) asroot dnf install -y "${pkgs[@]}" ;;
	pacman) asroot pacman -S --needed --noconfirm "${pkgs[@]}" ;;
	zypper) asroot zypper --non-interactive install "${pkgs[@]}" ;;
	apk) asroot apk add "${pkgs[@]}" ;;
	*) warn "unknown package manager: install ${missing[*]} yourself" ;;
	esac || warn "could not install ${pkgs[*]}; kaiten works without them, with limits (see kaiten info)"
fi

step "checking rootless container support"
user=$(id -un)
if ! grep -qE "^($user|$(id -u)):" /etc/subuid 2>/dev/null || ! grep -qE "^($user|$(id -u)):" /etc/subgid 2>/dev/null; then
	start=$(cat /etc/subuid /etc/subgid 2>/dev/null | awk -F: 'BEGIN {m = 100000} {e = $2 + $3; if (e > m) m = e} END {print m}')
	warn "no subordinate uid/gid range for $user"
	asroot usermod --add-subuids "$start-$((start + 65535))" --add-subgids "$start-$((start + 65535))" "$user" &&
		ok "gave $user uids and gids $start-$((start + 65535))"
else
	ok "subordinate uids and gids for $user"
fi

if [ "$(cat /proc/sys/kernel/apparmor_restrict_unprivileged_userns 2>/dev/null)" = 1 ]; then
	warn "AppArmor restricts user namespaces; adding a profile for $BIN"
	profile="abi <abi/4.0>,
include <tunables/global>

profile kaiten $BIN flags=(unconfined) {
  userns,
  include if exists <local/kaiten>
}"
	asroot sh -c 'printf "%s\n" "$1" > /etc/apparmor.d/kaiten && apparmor_parser -r /etc/apparmor.d/kaiten' sh "$profile" &&
		ok "AppArmor profile /etc/apparmor.d/kaiten"
fi
if [ "$(cat /proc/sys/kernel/unprivileged_userns_clone 2>/dev/null || echo 1)" = 0 ]; then
	warn "unprivileged user namespaces are off: sudo sysctl -w kernel.unprivileged_userns_clone=1"
fi
if [ "$(cat /proc/sys/user/max_user_namespaces 2>/dev/null || echo 1)" = 0 ]; then
	warn "user.max_user_namespaces is 0: sudo sysctl -w user.max_user_namespaces=15000"
fi
[ -e /dev/fuse ] && ok "/dev/fuse" || warn "/dev/fuse is missing: sudo modprobe fuse"
if have systemctl && systemctl --user show-environment >/dev/null 2>&1; then
	ok "systemd user session (for --memory, --cpus, --pids-limit, pause and stats)"
else
	warn "no systemd user session: resource limits, pause, stats and starting containers at boot will not work"
fi

step "done"
"$BIN" doctor 2>/dev/null || "$BIN" info 2>/dev/null || true
echo "Try: ${B}kaiten run --rm alpine echo hello${N}"
echo "To start containers with --restart always or unless-stopped at boot: ${B}kaiten system boot --enable${N}"
