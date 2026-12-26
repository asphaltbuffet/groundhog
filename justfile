# Tools come from flake.nix. just only runs tasks.

set shell := ["bash", "-euo", "pipefail", "-c"]

# List the recipes
[private]
default:
    @just --list

# Run the linters, then the tests
[group('check')]
dev: lint test

# Generate code
[group('build')]
generate:
    go generate ./...

# Build groundhog into bin/
[group('build')]
build: generate
    go build -o bin/groundhog .

# Re-record the README demo
[group('build')]
demo: build
    PATH="$PWD/bin:$PATH" vhs docs/demo.tape
    gifsicle -O3 --batch docs/demo.gif

# Build a release snapshot for this machine; needs GORELEASER_KEY
[group('build')]
snapshot:
    goreleaser build --clean --single-target --snapshot

# Remove build output
[group('build')]
clean:
    rm -rf bin dist completions manpages THIRD_PARTY_NOTICES

# Run the tests with the race detector
[group('check')]
test: generate
    mkdir -p bin
    gotestsum -- -race -covermode=atomic -coverprofile=bin/coverage.out ./...

# Run the tests, then show the coverage
[group('check')]
cover: test
    go tool cover -html=bin/coverage.out -o bin/coverage.html
    go tool cover -func=bin/coverage.out

# Run the linters and format checks; changes no tracked files
[group('check')]
lint: generate
    golangci-lint config verify
    golangci-lint run
    actionlint
    shellcheck scripts/*.sh
    go mod tidy -diff
    alejandra --check --quiet flake.nix
    just --fmt --check
    readme-lint README.md --no-colour --min-score 90

# Fix what the Go linters can fix
[group('change')]
lint-fix: generate
    golangci-lint run --fix

# Format Go, Nix and this file
[group('change')]
fmt:
    golangci-lint fmt
    alejandra --quiet flake.nix
    just --fmt

# Tidy go.mod and go.sum
[group('change')]
mod-tidy:
    go mod tidy

# Update the Go dependencies
[group('change')]
update-deps:
    go get -u -t ./...
    go mod tidy

# Collect the release notes; bump is major, minor or patch
[group('release')]
pre-release bump:
    scripts/pre-release.sh {{ quote(bump) }}

# Tag and publish the prepared version
[group('release')]
release:
    scripts/release.sh
