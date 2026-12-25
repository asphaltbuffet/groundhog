#!/bin/bash
# Writes manpages/groundhog.1.gz. The optional argument is the version to print on the page.
set -euo pipefail

rm -rf manpages
mkdir manpages

go run -ldflags "-X github.com/asphaltbuffet/sealeye/version.Version=${1:-}" . man >manpages/groundhog.1
gzip -9 manpages/groundhog.1
