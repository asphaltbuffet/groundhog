#!/bin/bash
# Writes manpages/ohm.1.gz. The optional argument is the version to print on the page.
set -euo pipefail

rm -rf manpages
mkdir manpages

go run -ldflags "-X github.com/asphaltbuffet/sealeye/version.Version=${1:-}" . man >manpages/ohm.1
gzip -9 manpages/ohm.1
