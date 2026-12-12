#!/bin/sh
# One-line installer for the atlas release binaries:
#
#	curl -fsSL https://raw.githubusercontent.com/rcmendes/atlas/main/install.sh | sh
#
# Environment:
#   ATLAS_VERSION  release tag to install (default: the latest release)
#   ATLAS_PREFIX   install directory for the binary (default: ~/.local/bin)
set -eu

REPO="rcmendes/atlas"
PREFIX="${ATLAS_PREFIX:-$HOME/.local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
machine=$(uname -m)
case "$machine" in
x86_64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) echo "install: unsupported architecture: $machine" >&2; exit 1 ;;
esac
case "$os" in
darwin | linux) platform="${os}_${arch}" ;;
*) echo "install: unsupported operating system: $os" >&2; exit 1 ;;
esac

asset="atlas_${platform}.tar.gz"
if [ -n "${ATLAS_VERSION:-}" ]; then
	base="https://github.com/${REPO}/releases/download/${ATLAS_VERSION}"
else
	base="https://github.com/${REPO}/releases/latest/download"
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "install: downloading $asset"
curl -fsSL -o "$tmp/$asset" "$base/$asset"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"

if command -v sha256sum >/dev/null 2>&1; then
	(cd "$tmp" && sha256sum -c checksums.txt --ignore-missing 2>/dev/null | grep -q "OK") ||
		{ echo "install: checksum verification failed for $asset" >&2; exit 1; }
elif command -v shasum >/dev/null 2>&1; then
	want=$(grep " $asset\$" "$tmp/checksums.txt" | awk '{print $1}')
	got=$(shasum -a 256 "$tmp/$asset" | awk '{print $1}')
	[ -n "$want" ] && [ "$want" = "$got" ] ||
		{ echo "install: checksum verification failed for $asset" >&2; exit 1; }
else
	echo "install: warning: no sha256sum or shasum found; skipping checksum verification" >&2
fi

tar -xzf "$tmp/$asset" -C "$tmp"
mkdir -p "$PREFIX"
cp "$tmp/atlas" "$PREFIX/atlas"
chmod +x "$PREFIX/atlas"

echo "install: atlas installed to $PREFIX/atlas"
"$PREFIX/atlas" version 2>/dev/null || true

# Refresh the skills an earlier atlas installed, so they match this binary. A v0.16
# Workspace-specific skill is left for `atlas setup` to migrate: overwriting it before the
# Workspace is listed would leave agents without a Map.
found="" v016=""
for f in "$HOME/.claude/skills/atlas/SKILL.md" "$HOME/.agents/skills/atlas/SKILL.md" "$HOME/.config/devin/skills/atlas/SKILL.md"; do
	[ -f "$f" ] || continue
	found=1
	if grep -q -- '- Workspace folder: `' "$f"; then v016=1; fi
done
if [ -n "$v016" ]; then
	echo "install: an atlas v0.16 Workspace-specific skill is installed; migrate with: atlas setup <folder of clones> --name <workspace>"
elif [ -n "$found" ]; then
	echo "install: refreshing the installed atlas skills"
	"$PREFIX/atlas" install || echo "install: warning: atlas install failed; run it yourself" >&2
fi

case ":$PATH:" in
*":$PREFIX:"*) ;;
*)
	# The same line atlas doctor prints: the profile file follows the login shell.
	case "${SHELL##*/}" in
	zsh) profile="$HOME/.zshrc" ;;
	bash) profile="$HOME/.bashrc" ;;
	*) profile="your shell profile" ;;
	esac
	echo "install: note: $PREFIX is not on PATH in this shell. Add it permanently with:"
	echo "install:   echo 'export PATH=\"$PREFIX:\$PATH\"' >> $profile"
	echo "install: then open a new shell and verify with: atlas doctor"
	;;
esac
