#!/bin/sh
# Double-click this file in Finder. Terminal opens and stays open.
set -u

DIR=$(CDPATH= cd "$(dirname "$0")" && pwd)
cd "$DIR" || exit 1

printf '%s\n\n' 'gsbwifi-alive - macOS double-click launcher'
"$DIR/gsbwifi-alive"

printf '\nKapatmak için Enter...'
IFS= read -r _ || true
