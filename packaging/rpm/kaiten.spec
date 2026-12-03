Name:           kaiten
Version:        0.0.0
Release:        1%{?dist}
Summary:        Daemonless, rootless container engine that runs Docker images
License:        BSD-3-Clause
URL:            https://github.com/Gthamsrim1/kaiten
Source0:        %{url}/releases/download/v%{version}/kaiten-%{version}.tar.gz

BuildRequires:  golang >= 1.26
BuildRequires:  systemd-rpm-macros
Requires:       shadow-utils
Requires:       passt
Requires:       util-linux
ExclusiveArch:  x86_64 aarch64

%global debug_package %{nil}

%description
Kaiten runs Docker images without a daemon or root. Images live in a
deduplicated, compressed chunk store served over FUSE, with overlayfs for
writes, so the same images take much less disk than in Docker.

%prep
%autosetup -n kaiten-%{version}

%build
export CGO_ENABLED=0 GOFLAGS="-mod=vendor -trimpath" GOTOOLCHAIN=local
go build -ldflags "-s -w -X main.version=%{version}" -o kaiten ./cmd/kaiten

%install
install -Dm755 kaiten %{buildroot}%{_bindir}/kaiten
install -Dm644 packaging/systemd/kaiten-boot.service %{buildroot}%{_userunitdir}/kaiten-boot.service

%files
%license LICENSE
%doc README.md
%{_bindir}/kaiten
%{_userunitdir}/kaiten-boot.service

%changelog
* Wed Dec 02 2026 Gautham Sriram <Gthamsrim1@users.noreply.github.com> - 0.0.0-1
- Packaged from upstream
