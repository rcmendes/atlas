#!/bin/sh
# Build the release tarballs and checksums into ./dist.
#
#	sh scripts/build-release.sh
#
# Environment:
#   VERSION    release tag stamped into the binary (default: git describe)
#   COMMIT     commit stamped into the binary (default: git rev-parse HEAD)
#   PLATFORMS  space-separated os/arch list (default: the four release targets)
#   ATLAS_SRC  atlas module root to build from (default: this script's repo)
#
# Asset names carry no version so that the /releases/latest/download/ shortcut
# and pinned /releases/download/<tag>/ URLs serve the same file names.
set -eu

SRC="${ATLAS_SRC:-$(cd "$(dirname "$0")/.." && pwd)}"
VERSION="${VERSION:-$(git -C "$SRC" describe --tags 2>/dev/null || echo dev)}"
COMMIT="${COMMIT:-$(git -C "$SRC" rev-parse HEAD 2>/dev/null || echo none)}"
PLATFORMS="${PLATFORMS:-darwin/arm64 darwin/amd64 linux/arm64 linux/amd64}"

dist="$PWD/dist"
rm -rf "$dist"
mkdir -p "$dist"

# Without these tags gotreesitter embeds every bundled grammar (about 37 MB, not 16 MB).
tags="grammar_subset,grammar_subset_java"

ldflags="-s -w -X github.com/rcmendes/atlas/internal/buildinfo.Version=$VERSION -X github.com/rcmendes/atlas/internal/buildinfo.Commit=$COMMIT"

for platform in $PLATFORMS; do
	os="${platform%/*}"
	arch="${platform#*/}"
	echo "build-release: atlas_${os}_${arch} ($VERSION, $COMMIT)"
	stage=$(mktemp -d)
	(cd "$SRC" && CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -tags "$tags" -ldflags "$ldflags" -o "$stage/atlas" ./cmd/atlas)
	tar -czf "$dist/atlas_${os}_${arch}.tar.gz" -C "$stage" atlas
	rm -rf "$stage"
done

cd "$dist"
if command -v sha256sum >/dev/null 2>&1; then
	sha256sum atlas_*.tar.gz >checksums.txt
else
	shasum -a 256 atlas_*.tar.gz >checksums.txt
fi
echo "build-release: dist is ready"
ls "$dist"
