---
title: Flashing & Debugging
description: Flash firmware and run GDB sessions against target boards from your host machine.
---

Because containers on macOS can't access USB debug probes, `windlock` splits build and hardware operations cleanly:

- **Builds** run inside the Linux container.
- **`flash`, `debugserver`, and `rtt`** run on your host machine using a lightweight per-commit west workspace (`<root>/flash/<commit>`), the lockfile's exact Python pins, and pinned host flash tools.
- **`debug` and `attach`** start the debug server on your host, wait until it is ready, and launch the Zephyr SDK's `gdb` inside the container connected to the host debug server over TCP (`host.docker.internal` / `host.containers.internal` on macOS, `127.0.0.1` via `--network=host` on Linux).

## Flashing

```sh
# Build the default target, then flash with its default runner
windlock flash

# Flash a specific target without rebuilding, selecting a runner
windlock flash app --no-build -r openocd

# Pass west / runner options after --
windlock flash -r openocd -- -- --config custom.cfg
```

### Supported runners

- **Pinned and installed by `windlock` (on first flash):**
  - `openocd` — xPack OpenOCD (ST-Link, J-Link, CMSIS-DAP)
  - `dfu-util` — built statically against pinned `libusb` (automatically scoped to the default sysbuild domain so it doesn't overwrite MCUboot unless `--domain` is passed)
- **Host-installed vendor tools** (detected on `PATH`; `windlock doctor` and `windlock flash` report where to get them if missing):
  - `jlink` (`JLinkExe`, `JLinkGDBServerCLExe`)
  - `stm32cubeprogrammer` (`STM32_Programmer_CLI`)
- Other runners supported by `west` (e.g. `pyocd`) work via `-r <runner>` when available in the venv or on `PATH`.

## Debugging and attaching

```sh
# Build, start host debug server, load firmware, and open container GDB
windlock debug -r openocd

# Attach to a running target without rebuilding or resetting/loading
windlock attach -r openocd
```

Supported debug runners:

| Runner | Default GDB port | Notes |
| --- | --- | --- |
| `openocd` | `3333` | Uses pinned xPack OpenOCD; `attach` passes `--cmd-reset-halt halt` |
| `jlink` | `2331` | Requires `JLinkGDBServerCLExe` on `PATH` |
| `pyocd` | `3333` | Uses `pyocd` from the venv or `PATH` |

To use a custom GDB port, pass `--gdb-port` through `--`:

```sh
windlock debug --no-build -r openocd -- --gdb-port 4444
```

You can also invoke host `west` commands directly:

```sh
windlock west flash -d build/app -r openocd
windlock west debugserver -d build/app -r openocd
windlock west rtt -d build/app -r jlink
```

## Diagnostics and troubleshooting

Run `windlock doctor` inside your project to check your machine and project without modifying anything:

```sh
windlock doctor
```

It checks container engine availability, VM CPU/RAM sizing (recommends at least 4 CPUs and 8 GB RAM), free disk space before first install, host C compiler/make for `dfu-util`, lockfile validity, container image/volume/project mount visibility, flash tool pins, and default runner prerequisites.

### Common issues

- **Project appears empty inside the container:** Move the project under a directory shared with your container VM (typically `$HOME`), or configure mounts in Colima (`~/.colima/default/colima.yaml`) / Docker Desktop (**Settings → Resources → File sharing**).
- **Linux USB permission errors:** Ensure your user has udev rules / group access (`plugdev` / `dialout`) for your ST-Link, J-Link, or CMSIS-DAP probe.
- **macOS `dfu-util` build fails:** Install Xcode Command Line Tools with `xcode-select --install`.
- **Stale build directory from a non-container build:** `windlock build` marks container-configured build directories with `.windlock-container` and automatically removes pre-existing host-configured `CMakeCache.txt` build directories before running `west build`.
- **Verbose logs:** Pass `-v` before any command (`windlock -v sync`) to stream child tool output to stderr. Otherwise, setup commands write logs to `<root>/logs/` (keeping the 10 most recent logs) and show the last 20 lines on failure.
