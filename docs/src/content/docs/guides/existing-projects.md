---
title: Existing Projects & Targets
description: Adopt windlock in existing Zephyr projects, manage multiple targets, custom boards, and side-by-side Zephyr versions.
---

## Adding windlock to an existing project

From your project root:

```sh
windlock init
windlock target add app --board nucleo_f401re --source apps/app
windlock build
```

Commit both `windlock.yml` and `windlock.lock.yml`, and avoid editing either file by hand. Rerun `windlock init` whenever you want to upgrade a project's locked tool pins to the defaults shipped by your current `windlock` binary.

### Upstream projects vs. `west.yml` manifests

`windlock` supports two project styles automatically:

- **No `west.yml`:** `windlock init` creates `windlock.yml` listing upstream Zephyr revisions (default `v4.4.2`, or `--zephyr <tag|branch>`). Upstream workspaces are shared across projects by Zephyr commit under `<root>/workspaces/<commit>`.
- **Existing `west.yml` in the project root:** `windlock` uses your `west.yml` as the manifest and creates an isolated workspace per project under `<root>/workspaces/manifest/<hash>`, symlinking your project at `manifest.self.path`.
  - Your `west.yml` must define a `zephyr` project and a relative `manifest.self.path` (not `.` or `..`).
  - Do not list `zephyr:` in `windlock.yml` when `west.yml` is present. To change Zephyr revisions, edit `west.yml` and rerun `windlock init`.

## Managing build targets

Each target in `windlock.yml` binds a name to a board, application source directory, and build directory (`build/<name>`):

```sh
windlock target add app --board nucleo_f401re --source apps/app --default
windlock target add sensor --board nrf52840dk/nrf52840 --source apps/sensor
windlock target list
windlock target default sensor
windlock target remove sensor
```

The first target added automatically becomes the default.

### Sysbuild and MCUboot

`windlock target add` checks the target's source directory for `sysbuild.conf`, `Kconfig.sysbuild`, or a `sysbuild/` directory. If any exists, `sysbuild: true` is recorded for that target and `windlock build` passes `--sysbuild` automatically.

Override detection with `--sysbuild` or `--no-sysbuild` on `target add`, or per invocation with `windlock build --no-sysbuild`.

### Passing extra west and CMake flags

`windlock build` accepts `[target]`, `west build` options, and CMake arguments after `--`:

```sh
windlock build -p always
windlock build app -p auto -- -DCONF_FILE=prj_debug.conf
```

`-b`/`--board`, `-d`/`--build-dir`, and `-s`/`--source-dir` are owned by the target definition; change them with `target remove` and `target add`.

## Custom out-of-tree boards

`windlock` searches for Hardware Model v2 (`board.yml`) boards in:

1. `<project>/boards`
2. `<workspace>/zephyr/boards`
3. Any module's `board_root` declared in `zephyr/module.yml`

To determine which Zephyr SDK toolchain to install and lock, `windlock` reads the target's `arch` from its Twister YAML file next to `board.yml`. If your custom board doesn't have one yet, add `<board_identifier>.yaml` (with `/` replaced by `_`) alongside `board.yml`:

```yaml
identifier: acme_board
name: acme_board
type: mcu
arch: arm
toolchain:
  - zephyr
```

## Side-by-side Zephyr versions

In upstream (non-`west.yml`) projects, you can install and switch between multiple Zephyr revisions:

```sh
windlock zephyr add v4.3.1
windlock zephyr list
windlock zephyr default v4.3.1
windlock zephyr remove v4.4.2
```

`zephyr add` checks that the added tree's CMake, Python, and `dtc` floors fit the project's locked build tools, installs its workspace and SDK alongside the existing one, and updates both `windlock.yml` and `windlock.lock.yml`.

## Using windlock in CI

On a Linux or macOS CI runner with Docker (or Podman):

```sh
windlock sync
windlock build
```

Because `windlock sync` verifies every locked commit, SDK bundle checksum, and Python pin, CI fails fast if the environment drifts from `windlock.lock.yml`.
