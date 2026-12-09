#!/bin/sh
# Build reproducible project-local release artifacts into ./dist.
# Usage: VERSION=v0.1.1 sh scripts/build.sh
set -eu

VERSION=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
DIST="$ROOT/dist"
PROJECT=gsbwifi-alive

cd "$ROOT"
rm -rf "$DIST"
mkdir -p "$DIST"

TARGETS='
linux/amd64
linux/arm64
windows/amd64
darwin/amd64
darwin/arm64
'

for target in $TARGETS; do
	os=${target%/*}
	arch=${target#*/}
	name="${PROJECT}_${VERSION}_${os}_${arch}"
	pkg="$DIST/$name"
	mkdir -p "$pkg"

	bin="$pkg/$PROJECT"
	if [ "$os" = windows ]; then
		bin="$bin.exe"
	fi

	echo "building $name"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch \
		go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
		-o "$bin" ./cmd/gsbwifi-alive

	case "$os" in
	windows)
		cp "$ROOT/launchers/gsbwifi-alive.cmd" "$pkg/gsbwifi-alive.cmd"
		;;
	darwin)
		cp "$ROOT/launchers/gsbwifi-alive.command" "$pkg/gsbwifi-alive.command"
		chmod +x "$pkg/gsbwifi-alive.command"
		;;
	linux)
		cp "$ROOT/launchers/gsbwifi-alive.desktop" "$pkg/gsbwifi-alive.desktop"
		cp "$ROOT/launchers/gsbwifi-alive-launcher.sh" "$pkg/gsbwifi-alive-launcher.sh"
		chmod +x "$pkg/gsbwifi-alive-launcher.sh"
		chmod +x "$pkg/gsbwifi-alive.desktop"
		;;
	esac

	if [ "$os" = windows ]; then
		archive="$name.zip"
		if command -v zip >/dev/null 2>&1; then
			(cd "$pkg" && zip -q -r "$DIST/$archive" .)
		else
			echo "zip is required to package $name" >&2
			exit 1
		fi
	else
		archive="$name.tar.gz"
		tar -C "$pkg" -czf "$DIST/$archive" .
	fi
done

# Keep a current-platform convenience binary in the project root (gitignored).
host_os=$(go env GOOS)
host_arch=$(go env GOARCH)
host_name="${PROJECT}_${VERSION}_${host_os}_${host_arch}"
if [ "$host_os" = windows ]; then
	cp "$DIST/$host_name/$PROJECT.exe" "$ROOT/$PROJECT.exe"
else
	cp "$DIST/$host_name/$PROJECT" "$ROOT/$PROJECT"
fi

checksums="$DIST/checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
	find "$DIST" -maxdepth 1 -type f \( -name '*.tar.gz' -o -name '*.zip' \) -print0 |
		sort -z | xargs -0 sha256sum >"$checksums"
elif command -v shasum >/dev/null 2>&1; then
	find "$DIST" -maxdepth 1 -type f \( -name '*.tar.gz' -o -name '*.zip' \) -print |
		sort | xargs shasum -a 256 >"$checksums"
else
	echo "sha256sum or shasum is required" >&2
	exit 1
fi

# Strip leading ./ and absolute dirs for portable checksum verification.
if command -v sed >/dev/null 2>&1; then
	tmp="$checksums.tmp"
	sed 's#  .*/#  #' "$checksums" >"$tmp"
	mv "$tmp" "$checksums"
fi

echo "artifacts: $DIST"
