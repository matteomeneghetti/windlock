#!/bin/sh
# Installs a windlock release binary from GitHub Releases and verifies its
# SHA-256 checksum against SHA256SUMS before installing.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/matteomeneghetti/windlock/main/scripts/install.sh | sh
#
# Environment:
#   VERSION   release tag to install, e.g. v0.1.0 (default: latest release)
#   PREFIX    install prefix (default: ~/.local; binary goes to $PREFIX/bin/windlock)
#   REPO      GitHub repository (default: matteomeneghetti/windlock)
set -eu

REPO=${REPO:-matteomeneghetti/windlock}
PREFIX=${PREFIX:-"$HOME/.local"}
VERSION=${VERSION:-}

case "$(uname -s)" in
Darwin) os=darwin ;;
Linux) os=linux ;;
*)
	echo "install.sh: unsupported OS: $(uname -s)" >&2
	exit 1
	;;
esac

case "$(uname -m)" in
arm64|aarch64) arch=arm64 ;;
x86_64|amd64) arch=amd64 ;;
*)
	echo "install.sh: unsupported architecture: $(uname -m)" >&2
	exit 1
	;;
esac

if ! command -v curl >/dev/null 2>&1; then
	echo "install.sh: curl is required" >&2
	exit 1
fi

if [ -z "$VERSION" ]; then
	# Resolve the latest release tag via HTTP redirect (avoids GitHub API rate limits).
	latest_url=$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest")
	VERSION=${latest_url##*/}
	case "$VERSION" in
	v*) ;;
	*)
		echo "install.sh: could not determine latest release tag from $latest_url (set VERSION=vX.Y.Z)" >&2
		exit 1
		;;
	esac
fi

archive="windlock-${VERSION}-${os}-${arch}.tar.gz"
base="https://github.com/${REPO}/releases/download/${VERSION}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "downloading ${archive}..."
curl -fsSL -o "$tmp/$archive" "${base}/${archive}"
curl -fsSL -o "$tmp/SHA256SUMS" "${base}/SHA256SUMS"

expected=$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/SHA256SUMS")
if [ -z "$expected" ]; then
	echo "install.sh: $archive not listed in SHA256SUMS" >&2
	exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$tmp/$archive" | awk '{print $1}')
elif command -v shasum >/dev/null 2>&1; then
	actual=$(shasum -a 256 "$tmp/$archive" | awk '{print $1}')
else
	echo "install.sh: need sha256sum or shasum to verify download" >&2
	exit 1
fi

if [ "$actual" != "$expected" ]; then
	echo "install.sh: SHA-256 mismatch for $archive (got $actual, want $expected)" >&2
	exit 1
fi

tar -xzf "$tmp/$archive" -C "$tmp"
bindir="${PREFIX}/bin"
mkdir -p "$bindir"
install -m 0755 "$tmp/windlock-${VERSION}-${os}-${arch}/windlock" "${bindir}/windlock"

echo "installed ${bindir}/windlock ($("${bindir}/windlock" --version))"
case ":${PATH}:" in
*":${bindir}:"*) ;;
*)
	echo "note: ${bindir} is not on your PATH; add it to your shell profile."
	;;
esac
