---
title: Editor Support (clangd)
description: Configure VS Code or Zed to run clangd inside the windlock container.
---

Because Zephyr sources and the Zephyr SDK toolchain live inside the container volume, a host-installed `clangd` cannot resolve SDK or Zephyr headers. `windlock` solves this by proxying the container image's `clangd` over stdio to your editor.

## Setup

First build your target so CMake generates `compile_commands.json`:

```sh
windlock build
```

Then configure your editor:

```sh
# VS Code (requires the llvm-vs-code-extensions.vscode-clangd extension)
windlock dev setup vscode

# Zed
windlock dev setup zed
```

To point `clangd` at a non-default target, pass `--target`:

```sh
windlock dev setup vscode --target sensor
```

## What `windlock dev setup` writes

- **VS Code (`.vscode/settings.json`):** Sets `clangd.path`, `clangd.arguments`, `clangd.checkUpdates: false`, and `C_Cpp.intelliSenseEngine: "disabled"` (so Microsoft's C/C++ IntelliSense doesn't conflict with `clangd`).
- **Zed (`.zed/settings.json`):** Sets `lsp.clangd.binary.path` and `lsp.clangd.binary.arguments`, preserving sibling keys (such as `env`) and existing key ordering.

If `windlock` is on your `PATH`, the settings file records `"windlock"` so it stays portable across teammates. If not, `windlock` writes its absolute path and prints a warning.

If your existing settings file contains comments or trailing commas (JSONC), `windlock` leaves it untouched and prints the exact JSON snippet to merge manually.

## How `windlock dev clangd` works

Your editor starts `windlock dev clangd [--target <name>]` in the background (don't run it interactively in a terminal). Inside the container, `windlock`:

1. Locates `compile_commands.json` in the target's build directory (or its default sysbuild domain).
2. Passes `--compile-commands-dir`, `--query-driver=<ZEPHYR_SDK_INSTALL_DIR>/**`, `--background-index`, and `--header-insertion=never`.
3. Writes a small `clangd` user config under `<root>/dev/xdg/clangd/config.yaml` to strip GCC-specific flags that `clangd` rejects (such as `-fno-reorder-functions`, `-fno-tree-*`, `-specs=*`), while keeping `-imacros` (for `autoconf.h`) and respecting any project-level `.clangd`.

:::tip
Restart the `clangd` language server in your editor after running `windlock sync` or switching targets/Zephyr versions.
:::
