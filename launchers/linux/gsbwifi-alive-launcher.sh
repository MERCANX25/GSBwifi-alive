#!/bin/sh
# Run from a terminal or via gsbwifi-alive.desktop (Terminal=true).
set -u

DIR=$(CDPATH= cd "$(dirname "$0")" && pwd)
cd "$DIR" || exit 1

printf '%s\n\n' 'gsbwifi-alive - Linux double-click launcher'
"$DIR/gsbwifi-alive"

printf '\nKapatmak için Enter...'
IFS= read -r _ || true
