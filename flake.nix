{
  description = "kaiten, a daemonless rootless container engine";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      release = builtins.fromJSON (builtins.readFile ./nix/release.json);
      arches = { x86_64-linux = "amd64"; aarch64-linux = "arm64"; };
      forAll = f: nixpkgs.lib.genAttrs (builtins.attrNames arches) (system: f system nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAll (system: pkgs: rec {
        kaiten = pkgs.stdenvNoCC.mkDerivation {
          pname = "kaiten";
          inherit (release) version;
          src = pkgs.fetchurl {
            url = "https://github.com/Gthamsrim1/kaiten/releases/download/v${release.version}/kaiten-linux-${arches.${system}}";
            sha256 = release.sha256.${arches.${system}};
          };
          dontUnpack = true;
          nativeBuildInputs = [ pkgs.makeWrapper ];
          installPhase = ''
            install -Dm755 $src $out/bin/kaiten
            wrapProgram $out/bin/kaiten --suffix PATH : ${pkgs.lib.makeBinPath [ pkgs.passt pkgs.util-linux ]}
          '';
          meta = {
            description = "Daemonless, rootless container engine that runs Docker images";
            homepage = "https://github.com/Gthamsrim1/kaiten";
            license = pkgs.lib.licenses.bsd3;
            platforms = builtins.attrNames arches;
            mainProgram = "kaiten";
          };
        };
        default = kaiten;
      });

      apps = forAll (system: pkgs: {
        default = { type = "app"; program = "${self.packages.${system}.kaiten}/bin/kaiten"; };
      });
    };
}
