---
title: CLI Commands
description: Complete reference for windlock commands, options, and environment variables.
---

```text
windlock [-v] <command> [arguments]
```

Run project commands from the project root directory.

## Project commands

| Command | Description |
| --- | --- |
| `windlock new <dir> [--name <app>] [--board <board>] [--zephyr <rev>]` | Create a new project in an empty or new directory. With `--board`, also runs `init` and adds the app as the default target. Default Zephyr is `v4.4.2`. |
| `windlock init [--zephyr <rev>]` | Install tools, Zephyr workspace, Python packages, and SDK for `windlock.yml` (or `west.yml`), and write `windlock.lock.yml`. |
| `windlock sync` | Install everything recorded in `windlock.lock.yml` and fail with a field diff if the host doesn't reproduce it. |

## Build, hardware, and diagnostics

| Command | Description |
| --- | --- |
| `windlock build [name] [west options] [-- cmake args]` | Build a target in the container into `build/<name>`. |
| `windlock flash [name] [--no-build] [-r <runner>] [-- west options]` | Build in container (unless `--no-build`), then flash from the host. |
| `windlock debug [name] [--no-build] [-r <runner>] [-- west options]` | Build in container, start host debug server, load firmware, and launch container GDB. |
| `windlock attach [name] [-r <runner>] [-- west options]` | Attach container GDB to a running target via the host debug server without building or loading. |
| `windlock west <args>` | Run any other `west` command (`flash`, `debugserver`, `rtt`, `debug`, `attach` route to the host; others run in the container). |
| `windlock shell [args]` | Open `$SHELL` (or `/bin/sh`) inside the container's isolated build environment. |
| `windlock doctor` | Check host machine and project readiness without modifying host state. |

### Guarded `west` subcommands

`windlock west` refuses subcommands that write outside the toolchain root or drift away from `windlock.lock.yml`:

- `west zephyr-export` — unnecessary because `windlock` sets `ZEPHYR_BASE`.
- `west sdk` — managed by `windlock sync` / `windlock init`.
- `west init` — managed by `windlock init` / `windlock zephyr add`.
- `west update` — managed by `windlock sync`.

## Editor commands

| Command | Description |
| --- | --- |
| `windlock dev setup vscode\|zed [--target <name>]` | Configure VS Code or Zed to launch `windlock dev clangd`. |

## Target and Zephyr management

| Command | Description |
| --- | --- |
| `windlock target add <name> --board <board> --source <dir> [--default] [--sysbuild\|--no-sysbuild]` | Add a target to `windlock.yml` and lock/install its board's SDK toolchain. |
| `windlock target remove <name>` | Remove a target and update the lockfile. |
| `windlock target default <name>` | Set the default target used when `build`/`flash`/`debug` omits a name. |
| `windlock target list` | List targets (default marked with `*`). |
| `windlock zephyr add <rev>` | Install another Zephyr tag or branch side-by-side (non-`west.yml` projects). |
| `windlock zephyr remove <rev>` | Remove a non-default Zephyr revision from `windlock.yml` and the lockfile. |
| `windlock zephyr default <rev>` | Switch the active default Zephyr revision. |
| `windlock zephyr list` | List locked Zephyr revisions with commits and SDK versions. |

## Global options & environment variables

- `-v`, `--verbose` — Stream child tool output to stderr instead of only logging to `<root>/logs/`.
- `-h`, `--help` — Print usage summary.
- `--version` — Print the `windlock` version.
- `WINDLOCK_ROOT` — Override the toolchain root directory (default `~/.local/share/windlock`).
- `WINDLOCK_ENGINE` — Override container CLI selection (`docker`, `podman`, or `nerdctl`; default is first found on `PATH`).
