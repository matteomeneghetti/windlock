---
title: Getting Started
description: Install windlock and build, flash, and sync your first Zephyr project.
---

`windlock` manages everything a [Zephyr](https://zephyrproject.org) project needs from one lockfile (`windlock.lock.yml`). It installs nothing globally — everything stays inside your project, `~/.local/share/windlock` (override with `WINDLOCK_ROOT`), and your container engine's storage.

## Requirements

- **Container engine:** Docker, Podman, or nerdctl. On macOS, for example:
  ```sh
  brew install colima docker
  colima start --cpu 4 --memory 8
  ```
- **Disk space:** ~20 GB free for the first install (base image, Zephyr workspace, modules, and SDK).
- **Host C compiler & `make`:** Used to build `dfu-util` statically on the first flash (on macOS, install Xcode Command Line Tools with `xcode-select --install`).
- **Go 1.22+:** Only required if building `windlock` from source.

## Install

### Prebuilt binary (macOS & Linux)

Once a release is published on GitHub Releases:

```sh
curl -fsSL https://raw.githubusercontent.com/matteomeneghetti/windlock/main/scripts/install.sh | sh
```

The script detects your OS/CPU, verifies `SHA256SUMS`, and installs to `~/.local/bin/windlock`. Set `VERSION=v0.1.0` to pin a version or `PREFIX=/usr/local` to install elsewhere.

### From source

```sh
git clone https://github.com/matteomeneghetti/windlock.git
cd windlock
make install
```

This builds `bin/windlock` and copies it to `~/.local/bin` (override with `PREFIX=...`). Plain `go install` won't work outside Linux because `scripts/build.sh` embeds the Linux `windlock` binary used inside the container.

Verify your machine setup:

```sh
windlock doctor
```

## Create and build a project

```sh
windlock new blinky --board nucleo_f401re
cd blinky
windlock build
```

The first run takes several minutes while it pulls the container image and installs the build tools, Zephyr (`v4.4.2` by default; override with `--zephyr <rev>`), and SDK toolchain. Subsequent builds take seconds.

:::note
Keep your project in a directory shared with your container VM (by default, under your home directory). `windlock` checks mount visibility inside the container and fails clearly if the folder isn't shared.
:::

## Flash and debug

```sh
windlock flash -r openocd
windlock debug -r openocd
windlock attach -r openocd
```

See [Flashing & Debugging](/windlock/guides/flashing-and-debugging/) for runner options and probe setup.

## Join an existing project

When cloning a repo that already commits `windlock.yml` and `windlock.lock.yml`:

```sh
windlock sync
windlock build
```

`windlock sync` installs the exact locked tools, Zephyr revision, modules, Python packages, and SDK, and fails with a field diff if anything doesn't match `windlock.lock.yml`.

## Current status and limits

`windlock` is at an early stage. It has been tested on Apple Silicon macOS building, flashing, and debugging an STM32H7 board with OpenOCD and a J-Link; USB DFU hasn't been verified on real hardware yet.

- **Supported hosts:** macOS (`arm64`, `amd64`) and Linux (`arm64`, `amd64`).
- **Supported target architectures:** `arm`, `riscv`, `x86`, and `arm64`/`aarch64`.
- **Not yet supported:** Xtensa (most ESP32 chips), `native_sim`, Windows hosts, private git repositories, and manifests that import Zephyr indirectly (such as nRF Connect SDK).
