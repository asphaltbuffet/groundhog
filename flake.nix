{
  description = "groundhog - communicate with silhouette cutters";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable-small";
    flake-utils.url = "github:numtide/flake-utils";
    # nixpkgs has only the free goreleaser, and no coderabbit-cli
    nur.url = "github:nix-community/NUR";
    # README linter; keep this commit in step with .claude/settings.json
    awesome-readme = {
      url = "github:martybytes/awesome-github-readme/8e9914e5324720c95a81694c9ab20db335bfaabb";
      flake = false;
    };
  };

  outputs = {
    nixpkgs,
    flake-utils,
    nur,
    awesome-readme,
    ...
  }:
    flake-utils.lib.eachDefaultSystem (
      system: let
        pkgs = import nixpkgs {
          inherit system;
          overlays = [nur.overlays.default];
          config.allowUnfreePredicate = pkg:
            builtins.elem (nixpkgs.lib.getName pkg) ["goreleaser-pro" "coderabbit-cli"];
        };

        readme-lint = pkgs.writeShellScriptBin "readme-lint" ''
          exec ${pkgs.python3}/bin/python3 ${awesome-readme}/scripts/readme_lint.py "$@"
        '';
      in {
        formatter = pkgs.alejandra;

        devShells.default = pkgs.mkShell {
          packages = with pkgs; [
            actionlint
            alejandra
            changie
            fd
            gh
            gifsicle
            go
            golangci-lint
            gopls
            gotestsum
            gotools # stringer
            govulncheck
            jjui
            jujutsu
            just
            pkgs.nur.repos.goreleaser.goreleaser-pro
            pkgs.nur.repos.lmdevv.coderabbit-cli
            python3
            readme-lint
            ripgrep
            sd
            shellcheck # actionlint uses it too
            upx
            vhs
          ];
        };
      }
    );
}
