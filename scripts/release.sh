#!/bin/sh
# Packages cross-platform release archives into dist/, generates SHA256SUMS
# and a Homebrew formula (dist/windlock.rb), and with --publish uploads them
# to GitHub Releases via the gh CLI.
#
# Usage:
#   scripts/release.sh                       # build archives into dist/
#   scripts/release.sh --publish v0.1.0      # check, build, and publish release
#   scripts/release.sh --publish --draft v0.1.0
set -eu

cd "$(dirname "$0")/.."

REPO=${REPO:-matteomeneghetti/windlock}
RELEASE_PLATFORMS=${RELEASE_PLATFORMS:-"darwin/arm64 darwin/amd64 linux/arm64 linux/amd64"}

publish=0
draft=0
version=${VERSION:-}

while [ $# -gt 0 ]; do
	case "$1" in
	--publish) publish=1 ;;
	--draft) draft=1 ;;
	-h|--help)
		sed -n '2,9p' "$0" | sed 's/^# \{0,1\}//'
		exit 0
		;;
	-*)
		echo "release.sh: unknown option: $1" >&2
		exit 1
		;;
	*)
		if [ -n "$version" ]; then
			echo "release.sh: unexpected argument: $1" >&2
			exit 1
		fi
		version=$1
		;;
	esac
	shift
done

if [ -z "$version" ]; then
	version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
fi

sha256_file() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{print $1}'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | awk '{print $1}'
	else
		echo "release.sh: need sha256sum or shasum" >&2
		exit 1
	fi
}

if [ "$publish" -eq 1 ]; then
	case "$version" in
	v[0-9]*.[0-9]*.[0-9]*) ;;
	*)
		echo "release.sh: --publish requires a semver tag like v0.1.0 (got: $version)" >&2
		exit 1
		;;
	esac
	if [ -n "$(git status --porcelain)" ]; then
		echo "release.sh: git working tree is dirty; commit or stash changes before publishing" >&2
		exit 1
	fi
	if ! command -v gh >/dev/null 2>&1; then
		echo "release.sh: gh CLI is required for --publish (https://cli.github.com)" >&2
		exit 1
	fi
	gh auth status >/dev/null
	make check
fi

rm -rf dist
mkdir -p dist

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

for p in $RELEASE_PLATFORMS; do
	os=${p%/*}
	arch=${p#*/}
	name="windlock-${version}-${os}-${arch}"
	stage="$tmp/$name"
	mkdir -p "$stage"
	VERSION="$version" GOOS="$os" GOARCH="$arch" OUT="$stage/windlock" scripts/build.sh
	cp LICENSE README.md "$stage/"
	tar -czf "dist/${name}.tar.gz" -C "$tmp" "$name"
	echo "packaged dist/${name}.tar.gz"
done

(
	cd dist
	: > SHA256SUMS
	for f in $(LC_ALL=C ls windlock-*.tar.gz); do
		printf '%s  %s\n' "$(sha256_file "$f")" "$f" >> SHA256SUMS
	done
)

# Generate a ready-to-use Homebrew formula when all 4 standard targets exist.
ver_bare=${version#v}
formula_sha() {
	awk -v f="$1" '$2 == f { print $1 }' dist/SHA256SUMS
}
sha_darwin_arm64=$(formula_sha "windlock-${version}-darwin-arm64.tar.gz")
sha_darwin_amd64=$(formula_sha "windlock-${version}-darwin-amd64.tar.gz")
sha_linux_arm64=$(formula_sha "windlock-${version}-linux-arm64.tar.gz")
sha_linux_amd64=$(formula_sha "windlock-${version}-linux-amd64.tar.gz")

if [ -n "$sha_darwin_arm64" ] && [ -n "$sha_darwin_amd64" ] && [ -n "$sha_linux_arm64" ] && [ -n "$sha_linux_amd64" ]; then
	base="https://github.com/${REPO}/releases/download/${version}"
	cat > dist/windlock.rb <<EOF
class Windlock < Formula
  desc "Reproducible Zephyr RTOS builds from one lockfile"
  homepage "https://github.com/${REPO}"
  version "${ver_bare}"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "${base}/windlock-${version}-darwin-arm64.tar.gz"
      sha256 "${sha_darwin_arm64}"
    else
      url "${base}/windlock-${version}-darwin-amd64.tar.gz"
      sha256 "${sha_darwin_amd64}"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "${base}/windlock-${version}-linux-arm64.tar.gz"
      sha256 "${sha_linux_arm64}"
    else
      url "${base}/windlock-${version}-linux-amd64.tar.gz"
      sha256 "${sha_linux_amd64}"
    end
  end

  def install
    bin.install "windlock"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/windlock --version")
  end
end
EOF
	echo "generated dist/windlock.rb"
fi

if [ "$publish" -eq 1 ]; then
	if ! git rev-parse -q --verify "refs/tags/${version}" >/dev/null; then
		git tag -a "$version" -m "Release $version"
	fi
	git push origin "$version"
	if [ "$draft" -eq 1 ]; then
		gh release create "$version" dist/windlock-*.tar.gz dist/SHA256SUMS --repo "$REPO" --title "$version" --generate-notes --draft
	else
		gh release create "$version" dist/windlock-*.tar.gz dist/SHA256SUMS --repo "$REPO" --title "$version" --generate-notes
	fi
	echo "published release $version to https://github.com/${REPO}/releases/tag/${version}"
fi
