#!/usr/bin/env bash
set -euo pipefail

PKGS=$(cd "${1:?usage: build-repos.sh PACKAGE_DIR SITE_DIR}" && pwd)
SITE=${2:?usage: build-repos.sh PACKAGE_DIR SITE_DIR}
KEY=${GPG_FINGERPRINT:?set GPG_FINGERPRINT to the signing key}
URL=${REPO_URL:-https://gthamsrim1.github.io/kaiten}

mkdir -p "$SITE"
SITE=$(cd "$SITE" && pwd)
gpg --batch --yes --armor --export "$KEY" >"$SITE/kaiten.asc"

APT=$SITE/apt
rm -rf "$APT"
mkdir -p "$APT/pool/main"
cp "$PKGS"/*.deb "$APT/pool/main/"
cd "$APT"
for arch in amd64 arm64; do
	dir=dists/stable/main/binary-$arch
	mkdir -p "$dir"
	apt-ftparchive --arch "$arch" packages pool >"$dir/Packages"
	gzip -9kf "$dir/Packages"
done
apt-ftparchive \
	-o APT::FTPArchive::Release::Origin=kaiten \
	-o APT::FTPArchive::Release::Label=kaiten \
	-o APT::FTPArchive::Release::Suite=stable \
	-o APT::FTPArchive::Release::Codename=stable \
	-o APT::FTPArchive::Release::Components=main \
	-o "APT::FTPArchive::Release::Architectures=amd64 arm64" \
	release dists/stable >"$APT/Release.tmp"
rm -f dists/stable/InRelease dists/stable/Release.gpg
mv "$APT/Release.tmp" dists/stable/Release
gpg --batch --yes -u "$KEY" --clearsign -o dists/stable/InRelease dists/stable/Release
gpg --batch --yes -u "$KEY" -abs -o dists/stable/Release.gpg dists/stable/Release

if compgen -G "$PKGS/*.rpm" >/dev/null; then
	RPM=$SITE/rpm
	rm -rf "$RPM"
	mkdir -p "$RPM"
	cp "$PKGS"/*.rpm "$RPM/"
	createrepo_c --quiet "$RPM"
	gpg --batch --yes -u "$KEY" --armor --detach-sign "$RPM/repodata/repomd.xml"
	cat >"$SITE/kaiten.repo" <<EOF
[kaiten]
name=kaiten
baseurl=$URL/rpm
enabled=1
gpgcheck=1
repo_gpgcheck=1
gpgkey=$URL/kaiten.asc
EOF
fi

cat >"$SITE/index.html" <<EOF
<!doctype html>
<meta charset="utf-8">
<title>kaiten packages</title>
<h1>kaiten packages</h1>
<h2>Debian, Ubuntu</h2>
<pre>curl -fsSL $URL/kaiten.asc | sudo gpg --dearmor -o /etc/apt/keyrings/kaiten.gpg
echo "deb [signed-by=/etc/apt/keyrings/kaiten.gpg] $URL/apt stable main" | sudo tee /etc/apt/sources.list.d/kaiten.list
sudo apt update && sudo apt install kaiten</pre>
<h2>Fedora, RHEL, openSUSE</h2>
<pre>sudo curl -fsSL -o /etc/yum.repos.d/kaiten.repo $URL/kaiten.repo
sudo dnf install kaiten</pre>
<p><a href="https://github.com/Gthamsrim1/kaiten">github.com/Gthamsrim1/kaiten</a></p>
EOF
echo "repositories written to $SITE"
