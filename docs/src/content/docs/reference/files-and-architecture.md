---
title: Files & Architecture
description: Project files, schemas, storage layout, reproducibility guarantees, and cleanup.
---

## Project files

`windlock` manages two YAML files in your project root. Both should be committed to git and include a `# yaml-language-server: $schema=...` header so editors with YAML language support validate them automatically.

### `windlock.yml` (schema v1)

Human-facing project declaration:

```yaml
schema: 1
zephyr:
  - v4.4.2
target: app
targets:
  app:
    board: nucleo_f401re
    source: apps/app
    sysbuild: false
```

- `zephyr` is omitted in projects that have a `west.yml`.
- Target names must be single safe path segments (`[A-Za-z0-9._-]+`, excluding `.` and `..`), since each builds into `build/<name>`.

### `windlock.lock.yml` (schema v1)

Everything above `platforms` is identical across all hosts; `platforms` records per-host archives (`macos-aarch64`, `macos-x86_64`, `linux-x86_64`, `linux-aarch64`):

- `west` — pinned `west` version.
- `container.image` — OCI image pinned by multi-arch digest (`ghcr.io/zephyrproject-rtos/ci-base@sha256:...`).
- `sources` — locked source tarballs (`m4`, `flex`, `bison` for `dtc`; `libusb` for `dfu-util`).
- `zephyr[]` — each revision's URL, ref, 40-char commit, `SDK_VERSION`, required GNU toolchains, `west manifest --freeze --active-only` hash and active module commits, and universal `uv` Python requirement pins.
- `platforms.<triple>` — `build_tools` (`cmake`, `ninja`, `python`, `uv`, `dtc`, `gperf`, Linux only), `flash_tools` (`python`, `uv`, `openocd`, `dfu-util`), and minimal Zephyr SDK bundle URLs + SHA-256s (Linux only).

Both files decode strictly (`KnownFields(true)`). See [`lockfile/SCHEMA.md`](https://github.com/matteomeneghetti/windlock/blob/main/lockfile/SCHEMA.md) for schema versioning rules and [`tools/PINS.md`](https://github.com/matteomeneghetti/windlock/blob/main/tools/PINS.md) for checksum provenance.

## Storage layout

Nothing is installed globally. `windlock` stores state in three places:

1. **Your project directory:** `windlock.yml`, `windlock.lock.yml`, `build/<target>/`, and optional editor config (`.vscode/settings.json` or `.zed/settings.json`).
2. **Host root (`~/.local/share/windlock`, or `$WINDLOCK_ROOT`):**
   - `container/bin/` — extracted Linux `windlock` binary mounted read-only into containers at `/usr/local/bin/windlock`.
   - `host/<id>/` — host flash tools (`python`, `uv`, `openocd`, `dfu-util`) keyed by archive SHA-256s and recipe revisions.
   - `flash/<commit>/` — lightweight host west workspace (Zephyr `scripts/`, `VERSION`, `.venv`) and isolated `flash/home/` for probe tool state.
   - `cache/` — verified download cache and source build prefixes.
   - `.lock` — advisory file lock serializing mutating host operations.
3. **Container engine named volume (`windlock-<triple>-<hash>`):**
   - Mounted at `/windlock/root` inside the container (using a named volume rather than a macOS virtiofs bind mount avoids GNU `tar` mode-000 extraction failures during SDK installs).
   - Holds Linux build tools (`host/<id>`), Zephyr workspaces (`workspaces/<commit>` or `workspaces/manifest/<hash>`), Zephyr SDKs (`sdk/<version>/<triple>`), caches (`pip`, `uv`, `ccache`, `clangd`), and setup logs (`logs/`).

## Reproducibility boundaries

- **Inside the container (firmware builds):** Every input is pinned by SHA-256 or git commit — container image digest, build tools, source build deps, Zephyr and module commits, SDK bundle, and universal Python pins.
- **On the host (flashing/debugging):** `python`, `uv`, `openocd`, `dfu-util`, `libusb`, and Python packages are pinned by the lockfile. The one unpinned host input is the C compiler used to compile `dfu-util`/`libusb` (e.g. macOS Xcode Command Line Tools `clang`), which `windlock doctor` records and displays.

## Cleaning up / uninstalling

To reclaim disk space or completely remove `windlock`:

```sh
# Remove the host root (flash tools, caches, host flash workspaces)
rm -rf ~/.local/share/windlock

# Remove the container toolchain volume(s)
docker volume ls -q --filter name=windlock- | xargs docker volume rm

# Remove the binary
rm -f ~/.local/bin/windlock
```
