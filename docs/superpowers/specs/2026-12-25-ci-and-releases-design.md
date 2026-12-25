# Design: CI and releases

Date: 2026-12-25. Status: approved.

## Intent

Check every pull request and `main` automatically, and publish releases from a tag, in the same way as `ohm` and
`sealeye`. The owner then has one process to remember for all three projects.

## Approaches

| Approach | Trade-off |
|---|---|
| Checks only | Smallest, with nothing to publish by accident. Releases would need a second change |
| **Checks and releases, based on `ohm` (chosen by the owner)** | `scripts/`, `justfile` and `flake.nix` already expect this setup. Needs a GoReleaser Pro key |
| Checks and releases, based on `sealeye` | No key needed, but it publishes only notes: `sealeye` is a library, groundhog is a program |

## Workflows

Actions are pinned to the same commits as in `ohm`.

| File | What it does | Difference from `ohm` |
|---|---|---|
| `.github/workflows/ci.yml` | `just test`, `just lint`, a snapshot build if release files changed, and a final `ci` job | Linux only |
| `.github/workflows/security.yml` | govulncheck and CodeQL, on changes and weekly. Doesn't block merging | None |
| `.github/workflows/release.yml` | On a `v*` tag, publishes with GoReleaser and changie's notes | None |
| `.github/dependabot.yml` | One grouped pull request a week each for Go, Actions and Nix | None |

The file name `ci.yml` matters: `scripts/release.sh` looks it up before it allows a release.

## Release files

- `.goreleaser.yml`: from `ohm`, for **Linux on amd64 only** (owner's decision). Archives, checksums, and apk, deb and rpm packages with completions and the manual page.
  License: `GPL-3.0-or-later`.
- `.changie.yaml`, `.changes/`: from `ohm`, with groundhog's links, and a first fragment for `status` and `udev-rule`.
- `scripts/completions.sh`, `scripts/manpages.sh`: write `groundhog` file names instead of `ohm`.
- `codecov.yml`: from `ohm`: 80% target, 5% threshold. Coverage is 80.6% today.

## Non-goals

- Publishing a release. The owner does that with `just pre-release minor` and `just release`.
- Installing the udev rule from the packages. Useful, but it deserves its own issue.
- README install and usage sections, and the missing `docs/demo.tape`.

## For the owner

1. Done: the `GORELEASER_KEY` and `CODECOV_TOKEN` secrets.
2. After the first run, make `ci` a required check for `main`.

## Verification

- `just lint` passes, including `actionlint`.
- `goreleaser check` passes, and a local `goreleaser release --clean --snapshot` builds everything without publishing.
- The snapshot binary runs and shows its version, and a package holds the completions and the manual page.
- The pull request's own `ci` run is green.
