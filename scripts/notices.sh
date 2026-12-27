#!/usr/bin/env bash
# Writes THIRD_PARTY_NOTICES: the licenses of Go and of every module that is compiled into groundhog.
# A module may keep licenses beside its packages too, so those folders are searched as well.

set -euo pipefail
export LC_ALL=C

out=THIRD_PARTY_NOTICES

# The license files in one folder.
licenses() {
    find "$1" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'NOTICE*' -o -iname 'COPYING*' \) | sort
}

# Each linked package of another module, as: module, version, module folder, package folder.
packages=$(go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}} {{$.Dir}}{{end}}{{end}}' .)
[ -n "$packages" ] || { echo "notices: no modules found" >&2; exit 1; }

{
    echo "groundhog includes the following software."
    printf '\n==== Go %s: LICENSE ====\n\n' "$(go env GOVERSION)"
    cat "$(go env GOROOT)/LICENSE"

    # The Go fonts have their own license, which is only in this file.
    if grep -q '/font/gofont/' <<<"$packages"; then
        printf '\n==== Go fonts: README ====\n\n'
        cat "$(go list -m -f '{{.Dir}}' golang.org/x/image)/font/gofont/ttfs/README"
    fi

    # The folders from each package up to its module's root.
    while read -r module version root dir; do
        while [[ $dir == "$root"* ]]; do
            printf '%s %s %s %s\n' "$module" "$version" "$root" "$dir"
            dir=${dir%/*}
        done
    done <<<"$packages" | sort -u | {
        found=" "
        while read -r module version root dir; do
            files=$(licenses "$dir")
            [ -n "$files" ] || continue
            found+="$module "
            while read -r file; do
                printf '\n==== %s %s: %s ====\n\n' "$module" "$version" "${file#"$root"/}"
                cat "$file"
            done <<<"$files"
        done

        while read -r module _; do
            [[ $found == *" $module "* ]] || { echo "notices: no license found for $module" >&2; exit 1; }
        done <<<"$packages"
    }
} >"$out"
