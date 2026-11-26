{
  description = "Compose Git repositories and changes as ordered layers";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs = { self, nixpkgs, ... }:
    let
      inherit (nixpkgs) lib;
      forAllSystems = f: lib.genAttrs lib.systems.flakeExposed (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAllSystems (pkgs: {
        default = pkgs.callPackage ./nix/package.nix { revision = self.rev or "unknown"; };
        layerctl = pkgs.callPackage ./nix/package.nix { revision = self.rev or "unknown"; };
      });
      checks = forAllSystems (pkgs: {
        package = pkgs.callPackage ./nix/package.nix { revision = self.rev or "unknown"; };
      });
    };
}
