---
title: Supported Hardware
description: Target architectures, host platforms, debug probes, and flash runners.
---

`windlock` works with standard Zephyr Hardware Model v2 (`board.yml`) boards — both upstream boards in Zephyr and custom out-of-tree boards under `boards/`. See [GitHub Releases](https://github.com/matteomeneghetti/windlock/releases) for each release's default Zephyr and tool stack.

## Target architectures

`windlock` maps each board's architecture (from its Twister YAML) to the matching Zephyr SDK GNU toolchain:

| Architecture | Zephyr SDK toolchain | Examples | Status |
| --- | --- | --- | --- |
| `arm` | `arm-zephyr-eabi` | STM32, nRF52/53/54, RP2040, NXP i.MX RT / LPC, SAMD | Supported |
| `riscv` | `riscv64-zephyr-elf` | SiFive, GD32VF, RP2350 (RISC-V), QEMU RISC-V | Supported (builds; ESP32 RISC-V flashing/blobs not yet wired) |
| `x86` | `x86_64-zephyr-elf` | QEMU x86, x86 boards | Supported |
| `arm64` / `aarch64` | `aarch64-zephyr-elf` | 64-bit Arm Cortex-A / QEMU | Supported |
| `xtensa` | per-SoC (`xtensa-espressif_*`) | ESP32, ESP32-S2, ESP32-S3 | Not yet supported |
| `posix` | host compiler | `native_sim` | Not yet supported |

## Probes and flash/debug runners

Flashing and debugging run natively on the host machine so USB probes work without container USB passthrough.

| Runner (`-r`) | Tool source | Operations | Probes / targets | Status |
| --- | --- | --- | --- | --- |
| `openocd` | Pinned & installed by `windlock` (xPack OpenOCD) | `flash`, `debug`, `attach`, `debugserver` | ST-Link, J-Link, CMSIS-DAP | Supported |
| `dfu-util` | Pinned & built from source by `windlock` (static `libusb`) | `flash` | USB DFU bootloaders (STM32, MCUboot DFU) | Supported |
| `jlink` | Host-installed ([SEGGER J-Link](https://www.segger.com/downloads/jlink/)) | `flash`, `debug`, `attach`, `debugserver`, `rtt` | SEGGER J-Link | Supported |
| `stm32cubeprogrammer` | Host-installed ([ST](https://www.st.com/en/development-tools/stm32cubeprog.html)) | `flash` | ST-Link, STM32 USB/UART bootloaders | Supported |
| `pyocd` | Installed in venv or on `PATH` | `flash`, `debug`, `attach`, `debugserver` | CMSIS-DAP / DAPLink | Supported |
| `esp32` / `openocd-esp32` | — | — | ESP32 UART / USB-Serial-JTAG | Not yet supported |

## Host platforms

| Host | Triple | Builds | Flashing & debugging | Status |
| --- | --- | --- | --- | --- |
| macOS (Apple Silicon) | `macos-aarch64` | Linux `arm64` container | Native host | Supported |
| macOS (Intel) | `macos-x86_64` | Linux `amd64` container | Native host | Supported |
| Linux (`x86_64`) | `linux-x86_64` | Linux `amd64` container | Native host | Supported |
| Linux (`arm64`) | `linux-aarch64` | Linux `arm64` container | Native host | Supported |
| Windows | — | Via WSL2 (`linux-x86_64`) | Not ported natively | Not yet supported natively |

## Other current limitations

- Private git repositories (SSH/token auth inside containers) are not yet supported.
- Manifests that import Zephyr indirectly through another repository (such as nRF Connect SDK) are not yet supported — `west.yml` must declare a `zephyr` project directly.
