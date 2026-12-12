# Default tool pins

`pins.go` is the single source of truth for the default Zephyr tag, container image, and tool archives that `windlock init` writes into a new lockfile. Every checksum was verified against both the publisher's checksum (where available) and a fresh download.

After `init`, the lockfile is authoritative: `sync` and `flash` install what the lockfile pins (`build` checks build tools are present and installs missing SDK toolchains), and mutating commands preserve existing pins. Rerun `windlock init` to adopt this binary's defaults.

## Install recipes

Recipe metadata lives in `recipes.go`; install and build logic is in `install.go`, `build.go`, `flashtools.go`, and `archive.go`.

| Tool | Recipe | Source deps (`sources`) |
| --- | --- | --- |
| cmake, python, openocd | unpack archive and merge prefix | |
| ninja, uv | copy binary | |
| gperf | configure, make, make install | |
| dtc | make with flex and bison | flex, bison, m4 |
| dfu-util | configure against static libusb | libusb |

Note: `checkFloors` currently requires CPython 3.12 (`tools/version.go`).

Source deps build into `cache/build-tools/<key>`, and tool sets install into `host/<id>`. Keys hash every archive SHA-256, source dependency, and recipe `revision`, so changing any input or bumping `revision` creates a fresh directory.

Source builds run in a stripped environment (`buildEnv`): isolated `PATH`, `HOME`, and `TMPDIR` under the root, `LANG=C`, `LC_ALL=C`, `SOURCE_DATE_EPOCH=0`, and no user compiler/linker flags. Container builds use the image's compiler; macOS host builds use Xcode Command Line Tools `clang` directly (bypassing `/usr/bin` `xcrun` shims). `windlock doctor` reports which compiler built host tools.

## Checksum sources

Current versions, URLs, and SHA-256 digests live in [pins.go](pins.go) (and in each release's notes on GitHub Releases). Publisher verification sources:

| Tool | Checksum source |
| --- | --- |
| CMake | Kitware `cmake-<ver>-SHA-256.txt` |
| Ninja | GitHub release asset digest |
| CPython | astral-sh `python-build-standalone` `SHA256SUMS` |
| dtc | kernel.org `sha256sums.asc` |
| gperf | GNU release announcement |
| OpenOCD | xPack `.sha` asset and GitHub digest |
| dfu-util | SourceForge signed MD5 + fresh download (matches Homebrew) |
| uv | Release `.sha256` asset and GitHub digest |
| `m4`, `flex`, `bison`, `libusb` | Publisher tarballs verified against upstream digests / Homebrew |

Version notes:
- **CMake 3.31:** Last 3.x release; CMake 4 rejects `cmake_minimum_required` below 3.5 (Zephyr v4.4.2 uses 3.20.0).
- **CPython (`python-build-standalone`):** Relocatable Linux archives (python.org doesn't publish them).
- **uv:** `uv pip compile --universal` produces one cross-platform lock set.

## Platform split

- **linux-x86_64 / linux-aarch64:** Container build tools (`cmake`, `ninja`, `python`, `uv`, `dtc`, `gperf`), Linux SDK bundles, and host flash tools (`python`, `uv`, `openocd`, `dfu-util`).
- **macos-aarch64 / macos-x86_64:** Host flash tools only (`python`, `uv`, `openocd`, `dfu-util`); firmware builds run inside the Linux container.
- **Windows:** No pins yet; host probe support is not ported.

## Container image and SDKs

`ContainerImage` is `ghcr.io/zephyrproject-rtos/ci-base` v0.29.4 pinned by its multi-arch OCI index digest (`linux/amd64`, `linux/arm64`, ~2.3 GB compressed on arm64). It provides base OS utilities (`git`, `make`, C compiler, `clangd`); pinned build tools are installed inside the volume.

Zephyr SDK minimal bundles are resolved from each SDK release's `sha256.sum` when writing the lockfile.

Checked:
- Linux and macOS archives: 22 Oct 2026
- `uv`, `linux-aarch64` build tools, OpenOCD, `dfu-util`, `libusb`: 29 Oct 2026

## Updating a pin

1. Download the archive, compute its SHA-256, and verify against the publisher's checksum.
2. Update `Version`, `URL`, and `SHA256` in `pins.go`. If install behavior changes, update the recipe and bump its `revision` in `recipes.go`.
3. Regenerate the golden lockfile: `go test ./setup -run IsIdentical -update`.
4. Run `make check`.
