{
  description = "Compose Git repositories and changes as ordered layers";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    flake-parts.url = "github:hercules-ci/flake-parts";
    flake-parts.inputs.nixpkgs-lib.follows = "nixpkgs";
  };

  outputs = inputs@{ self, nixpkgs, flake-parts, ... }:
    flake-parts.lib.mkFlake { inherit inputs; } {
      systems = nixpkgs.lib.systems.flakeExposed;

      perSystem = { config, pkgs, ... }: {
        packages.layerctl = pkgs.callPackage ./nix/package.nix {
          revision = self.rev or "unknown";
        };
        packages.default = config.packages.layerctl;
        checks.package = config.packages.layerctl;
      };
    };
}
