# windlock

Reproducible [Zephyr](https://zephyrproject.org) RTOS builds from one lockfile.

`windlock` builds firmware inside a pinned Linux container and flashes/debugs from your host machine (since containers on macOS can't reach USB probes). `windlock.lock.yml` pins the container image, build and flash tools, Zephyr SDK, Zephyr and module commits, and Python packages.

Nothing is installed globally: `windlock` only writes to your project, `~/.local/share/windlock` (override with `WINDLOCK_ROOT`), and your container engine's storage. `windlock sync` fails if the host doesn't reproduce the lockfile.

## Requirements

- Docker, Podman, or nerdctl (e.g. on macOS: `brew install colima docker && colima start --cpu 4 --memory 8`)
- ~20 GB free disk space for the first install
- A C compiler and `make` on the host (used to build `dfu-util` on first flash)
- [Go](https://go.dev) 1.22+ (only if building from source)

## Install

Once a release is published on GitHub Releases, install a prebuilt binary on macOS or Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/matteomeneghetti/windlock/main/scripts/install.sh | sh
```

Or build from source:

```sh
make install
```

This builds `bin/windlock` and installs it to `~/.local/bin` (set `PREFIX` to change it, or run `make` to build only). Note: plain `go install` won't work outside Linux because `scripts/build.sh` embeds the Linux binary run inside the container.

Run `windlock doctor` to verify your setup.

## Usage

Create a project and build it:

```sh
windlock new blinky --board nucleo_f401re
cd blinky
windlock build
```

The first run takes several minutes to pull the container image and install Zephyr and the SDK; subsequent builds take seconds. Keep the project in a folder shared with your container VM (typically under your home directory).

Flash and debug:

```sh
windlock flash -r openocd
windlock debug -r openocd
windlock attach -r openocd
```

Join an existing project:

```sh
windlock sync
windlock build
```

Add `windlock` to an existing Zephyr project:

```sh
windlock init
windlock target add app --board <board> --source <dir>
windlock build
```

Commit both `windlock.yml` and `windlock.lock.yml`, and avoid editing them by hand. Every tool comes from the lockfile; rerun `windlock init` to update a project to the tool versions your `windlock` ships with. Run `windlock --help` for the full command list.

## Editor support

Because Zephyr and SDK headers live inside the container, `windlock` proxies the container's `clangd` to your editor:

```sh
windlock build
windlock dev setup vscode   # or: windlock dev setup zed
```

This configures `.vscode/settings.json` (for the [clangd extension](https://marketplace.visualstudio.com/items?itemName=llvm-vs-code-extensions.vscode-clangd)) or `.zed/settings.json` to launch `windlock dev clangd`. Pass `--target <name>` for a non-default target. If the settings file isn't plain JSON (e.g. contains comments), `windlock` leaves it untouched and prints the snippet to add. Restart clangd after `windlock sync`.

## Status and limitations

Early stage. Tested on Apple Silicon macOS building, flashing, and debugging an STM32H7 board with OpenOCD and a J-Link; USB DFU hasn't been verified on real hardware yet.

Supports Arm, RISC-V, x86, and arm64 targets on macOS and Linux hosts. Not yet supported: Xtensa (most ESP32 chips), `native_sim`, Windows hosts, private repositories, and manifests that import Zephyr indirectly (such as nRF Connect SDK).

## Development

- `make check` — runs `gofmt`, `go vet`, and `go test ./...`
- `make build` (or `scripts/build.sh`) — builds `bin/windlock`
- `make release` — packages cross-platform `.tar.gz` archives, `SHA256SUMS`, and `dist/windlock.rb` into `dist/`
- `make publish VERSION=v0.1.0` — runs `make check`, tags the commit, and pushes the tag so GitHub Actions builds and publishes the release

## License

[Apache-2.0](LICENSE)
