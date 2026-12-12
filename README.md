# windlock

**Reproducible [Zephyr](https://zephyrproject.org) RTOS builds from one lockfile.**

[Documentation](https://matteomeneghetti.github.io/windlock/) · [Getting Started](https://matteomeneghetti.github.io/windlock/getting-started/) · [CLI Reference](https://matteomeneghetti.github.io/windlock/reference/commands/)

---

Setting up Zephyr by hand means juggling system packages, Python virtual environments, `west` and the Zephyr SDK, while keeping them identical across laptops and CI.

`windlock` pins the entire stack in `windlock.lock.yml` (container image, build tools, SDK, Zephyr and module commits, Python packages, and flash tools). Builds run in a pinned Linux container, while flashing and debugging run natively on your host.

## Quick start

```sh
# Create a new project and build it
windlock new blinky --board nucleo_f401re
cd blinky
windlock build

# Flash and debug over USB from your host
windlock flash -r openocd
windlock debug -r openocd
```

Warning: the first run takes a few minutes to pull the base image and install Zephyr and the SDK.

## Requirements

- **Container engine:** Docker, Podman, or nerdctl (on macOS, e.g. `brew install colima docker && colima start --cpu 4 --memory 8`)
- **Disk space:** ~20 GB free for the first install
- **Host C compiler and `make`:** needed to build `dfu-util` on first flash (on macOS: `xcode-select --install`)
- **Go 1.22+:** only if building `windlock` from source

## Install

### Homebrew (macOS & Linux)

```sh
brew install matteomeneghetti/tap/windlock
```

### Prebuilt binary (macOS & Linux)

```sh
curl -fsSL https://raw.githubusercontent.com/matteomeneghetti/windlock/main/scripts/install.sh | sh
```

Installs to `~/.local/bin/windlock`.

### Build from source

```sh
make install
```

Builds `bin/windlock` and installs it to `~/.local/bin` (set `PREFIX=...` to change it, or run `make` to build only). Plain `go install` won't work outside Linux because `scripts/build.sh` embeds the Linux binary used inside the container.

After installing, check that everything is ready:

```sh
windlock doctor
```

## Common workflows

**Join a project that already uses `windlock`:**

```sh
windlock sync   # installs the exact locked setup and verifies it matches
windlock build
```

**Add `windlock` to an existing Zephyr project:**

```sh
windlock init
windlock target add app --board <board> --source <dir>
windlock build
```

Commit both `windlock.yml` and `windlock.lock.yml` (and let `windlock` manage them).

**Set up VS Code or Zed (`clangd`):**

```sh
windlock build
windlock dev setup vscode   # or: windlock dev setup zed
```

This configures your editor to run `clangd` inside the container so Zephyr and SDK headers resolve automatically.

## Documentation

Full guides and reference at **[matteomeneghetti.github.io/windlock](https://matteomeneghetti.github.io/windlock/)**:

- [Getting Started](https://matteomeneghetti.github.io/windlock/getting-started/)
- [Existing Projects & Targets](https://matteomeneghetti.github.io/windlock/guides/existing-projects/) — `west.yml` manifests, custom boards, sysbuild/MCUboot, side-by-side Zephyr versions, CI
- [Flashing & Debugging](https://matteomeneghetti.github.io/windlock/guides/flashing-and-debugging/) — OpenOCD, J-Link, DFU, `attach`, troubleshooting
- [Editor Support (clangd)](https://matteomeneghetti.github.io/windlock/guides/editor-support/)
- [Supported Hardware](https://matteomeneghetti.github.io/windlock/reference/supported-hardware/) — architectures, probes, runners, and host platforms
- [CLI Commands](https://matteomeneghetti.github.io/windlock/reference/commands/)
- [Files & Architecture](https://matteomeneghetti.github.io/windlock/reference/files-and-architecture/)

## Supported hardware

| Category | Supported | Not yet supported |
| --- | --- | --- |
| **Target architectures** | `arm`, `riscv`, `x86`, `arm64` | `xtensa` (ESP32/S2/S3), `native_sim` (`posix`) |
| **Flashing & debugging** | `openocd` (pinned), `dfu-util` (pinned), `jlink`, `stm32cubeprogrammer`, `pyocd` | `esp32` (`esptool` / `openocd-esp32`) |
| **Host OS** | macOS (`arm64`, `amd64`), Linux (`arm64`, `amd64`) | Native Windows (use WSL2) |

Other current limits: private git repositories and manifests that import Zephyr indirectly (such as nRF Connect SDK). See [Supported Hardware](https://matteomeneghetti.github.io/windlock/reference/supported-hardware/) for details, [tools/pins.go](tools/pins.go) for current default pins, and [GitHub Releases](https://github.com/matteomeneghetti/windlock/releases) for each release's default Zephyr and tool stack.

## Development

- `make check` — formatting check, `go vet`, and unit tests
- `make build` — build `bin/windlock`
- `make release` — package cross-platform archives, `SHA256SUMS`, and `dist/windlock.rb`
- `make publish VERSION=v0.1.0` — check, tag, and push to trigger GitHub Actions release
- `npm --prefix docs run dev` — preview the documentation site locally

## License

[Apache-2.0](LICENSE)
