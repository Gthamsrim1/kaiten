# Packaging and releases

Pushing a `v*` tag runs `.github/workflows/release.yml`, which publishes every channel below. Channels whose secret or variable is not set are skipped, so they can be enabled one at a time. `.github/workflows/packaging.yml` builds an unsigned snapshot of everything on each pull request, so packaging problems show up before a tag.

## Updated automatically on every release

| Channel | Users install with | One-time setup |
|---|---|---|
| GitHub release: static binaries, `SHA256SUMS` + `SHA256SUMS.asc`, `.deb` `.rpm` `.apk` Arch packages | `install.sh`, `kaiten self-update` | secret `GPG_PRIVATE_KEY` (required for every release) |
| apt repository (Debian, Ubuntu, Kali, Mint, ...) | `apt install kaiten` | Settings → Pages → Source: **GitHub Actions** |
| dnf repository (Fedora, RHEL, Rocky, Alma, openSUSE) | `dnf install kaiten` | same Pages site |
| Homebrew tap | `brew install gthamsrim1/tap/kaiten` | public repo `Gthamsrim1/homebrew-tap`; fine-grained token with Contents: write on it as secret `HOMEBREW_TAP_TOKEN` |
| AUR `kaiten-bin` | `yay -S kaiten-bin` | AUR account with an SSH key; the private key as secret `AUR_KEY` |
| Fedora COPR | `dnf copr enable <user>/kaiten` | COPR project `kaiten` with Fedora 44+ chroots (Go 1.26); `~/.config/copr` from copr.fedorainfracloud.org/api as secret `COPR_CONFIG` |
| Ubuntu PPA | `add-apt-repository ppa:<user>/kaiten` | see below; variable `LAUNCHPAD_PPA` = `<user>/kaiten`, optional `UBUNTU_SERIES` (default `noble resolute`) |
| Nix flake | `nix run github:Gthamsrim1/kaiten` | none; the release job commits `nix/release.json` |
| Installer image | `docker run --rm -u $(id -u):$(id -g) -v ~/.local/bin:/out ghcr.io/gthamsrim1/kaiten` | after the first push, make the package public |
| Dev container feature | `"ghcr.io/gthamsrim1/kaiten/kaiten:1": {}` | after the first push, make the package public |
| GitHub Action | `uses: Gthamsrim1/kaiten@v0.4.0` | none; optionally list it on the Marketplace from a release |
| mise, eget, ubi, aqua | `mise use -g ubi:Gthamsrim1/kaiten` | none; they read the GitHub release assets |

### Signing key

`packaging/kaiten-release.asc` is the public release key (RSA 4096, fingerprint `8737 FEB3 5506 1BEF 39FA 23F3 E0EA 8117 7145 E908`). It signs `SHA256SUMS`, the `.deb` and `.rpm` packages, and the apt and dnf repository metadata. Keep an offline backup of the private key and its revocation certificate; losing it means every user has to import a new key.

### Ubuntu PPA

1. Create a Launchpad account and sign the Ubuntu Code of Conduct.
2. Launchpad only accepts keys whose user ID matches an email confirmed on the account: add one with `gpg --quick-add-uid 8737FEB355061BEF39FA23F3E0EA81177145E908 "Your Name <launchpad email>"`, update the `GPG_PRIVATE_KEY` secret, then `gpg --keyserver keyserver.ubuntu.com --send-keys 8737FEB355061BEF39FA23F3E0EA81177145E908` and import the fingerprint on Launchpad.
3. Create the PPA `kaiten`, and under *Edit PPA dependencies* add `ppa:longsleep/golang-backports`, which provides `golang-1.26-go` for the offline build.
4. Set the repository variable `LAUNCHPAD_PPA` to `<launchpad user>/kaiten`.

## Official distribution repositories

These accept packages through review by their maintainers, so they cannot be pushed from CI. After the first acceptance, most have bots or maintainers that follow GitHub releases.

| Distribution | How to submit | Start from | Updates after acceptance |
|---|---|---|---|
| Debian (then Ubuntu by sync) | file an ITP bug, upload to mentors.debian.net, find a sponsor; Go dependencies must be packaged separately instead of vendored | `packaging/debian/` | maintainer uploads, `uscan` watch |
| Fedora / EPEL | package review request in Bugzilla; generate the spec with `go2rpm` and `go-vendor-tools` | `packaging/rpm/kaiten.spec` | Fedora's release monitoring opens bugs on new tags |
| Arch Linux `extra` | needs a package maintainer to adopt it, usually after AUR popularity | `packaging/arch/PKGBUILD` (source build) | maintainer |
| Alpine `testing` | merge request to aports; add the `Maintainer:` line and run `abuild checksum` | `packaging/alpine/APKBUILD` | maintainer, aports bots |
| nixpkgs | pull request adding `pkgs/by-name/ka/kaiten/package.nix`; replace both `lib.fakeHash` values with the hashes nix reports | `packaging/nix/package.nix` | the r-ryantm bot opens update pull requests |
| openSUSE | create a package on build.opensuse.org and request inclusion in Factory | `packaging/rpm/kaiten.spec` | OBS source services |
| Gentoo | ebuild in the GURU overlay | | GURU contributors |

Snap and Flatpak are not offered: their sandboxes block creating user namespaces and FUSE mounts, which kaiten needs.

## Files

| Path | Used by |
|---|---|
| `.goreleaser.yaml` | binaries, archives, checksums, signatures, `.deb` `.rpm` `.apk` Arch packages, Homebrew, AUR |
| `packaging/build-repos.sh` | builds and signs the apt and dnf repositories for GitHub Pages |
| `packaging/source-tarball.sh` | source tarball with vendored modules, for offline builds (COPR, PPA, distributions) |
| `packaging/apparmor/kaiten` | AppArmor profile that allows user namespaces on Ubuntu 23.10+ |
| `packaging/postinstall.sh` | loads that profile after installing a package |
| `packaging/docker/Dockerfile` | installer image |
| `devcontainer-features/src/kaiten` | dev container feature |
| `action.yml` | GitHub Action |
| `flake.nix`, `nix/release.json` | Nix flake |
