{ lib, buildGoModule, fetchFromGitHub, makeWrapper, passt, util-linux }:

buildGoModule rec {
  pname = "kaiten";
  version = "0.0.0";

  src = fetchFromGitHub {
    owner = "Gthamsrim1";
    repo = "kaiten";
    rev = "v${version}";
    hash = lib.fakeHash;
  };

  vendorHash = lib.fakeHash;
  subPackages = [ "cmd/kaiten" ];
  env.CGO_ENABLED = 0;
  ldflags = [ "-s" "-w" "-X main.version=${version}" ];
  doCheck = false;

  nativeBuildInputs = [ makeWrapper ];
  postInstall = ''
    wrapProgram $out/bin/kaiten --suffix PATH : ${lib.makeBinPath [ passt util-linux ]}
  '';

  meta = {
    description = "Daemonless, rootless container engine that runs Docker images";
    homepage = "https://github.com/Gthamsrim1/kaiten";
    license = lib.licenses.bsd3;
    platforms = [ "x86_64-linux" "aarch64-linux" ];
    mainProgram = "kaiten";
  };
}
