package invoke

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/matteomeneghetti/windlock/flash"
	"github.com/matteomeneghetti/windlock/internal/envvar"
	"github.com/matteomeneghetti/windlock/lockfile"
	"github.com/matteomeneghetti/windlock/tools"
)

// llvmClangd is where Ubuntu's versioned LLVM packages put clangd.
const llvmClangd = "/usr/lib/llvm-*/bin/clangd"

// clangdConfig is clangd's user config. It removes the GCC flags in Zephyr's
// compile commands that clang rejects; a project's own .clangd still applies
// on top of it.
const clangdConfig = `# Written by windlock dev clangd; changes are overwritten.
CompileFlags:
  Remove:
    - -fno-reorder-functions
    - -fno-defer-pop
    - -fno-printf-return-value
    - -fno-tree-*
    - -fno-ipa-*
    - -fstrict-volatile-bitfields
    - -mfp16-format=*
    - -specs=*
    - --specs=*
    - --param=*
`

// Clangd runs clangd as a language server for the named windlock.yml
// target, or the default one, on the caller's streams. Stdout carries the
// protocol, so only clangd writes to it.
func Clangd(appDir, targetName string, extra []string, s Streams) error {
	cfg, err := lockfile.ReadConfigFile(filepath.Join(appDir, lockfile.ConfigFilename))
	if err != nil {
		return err
	}
	target, err := cfg.TargetNamed(targetName)
	if err != nil {
		return err
	}
	cmd, err := environment(appDir)
	if err != nil {
		return err
	}
	root, err := tools.Root()
	if err != nil {
		return err
	}
	clangd, err := findClangd(exec.LookPath, llvmClangd)
	if err != nil {
		return err
	}
	compileDir, err := flash.DomainDir(filepath.Join(appDir, "build", target.Name))
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(compileDir, "compile_commands.json")); err != nil {
		fmt.Fprintf(s.ErrOut, "windlock: %s has no compile_commands.json yet; run windlock build %s, then restart clangd\n", compileDir, target.Name)
	}
	xdgConfig := filepath.Join(root, "dev", "xdg")
	if err := writeFileAtomic(filepath.Join(xdgConfig, "clangd", "config.yaml"), clangdConfig); err != nil {
		return err
	}
	cmd.Env = envvar.Set(cmd.Env, "XDG_CONFIG_HOME", xdgConfig)
	cmd.Env = envvar.Set(cmd.Env, "XDG_CACHE_HOME", filepath.Join(root, "cache", "clangd"))
	args := clangdArgs(compileDir, envvar.Get(cmd.Env, "ZEPHYR_SDK_INSTALL_DIR"), extra)
	return start(cmd, clangd, args, s)
}

func clangdArgs(compileDir, sdkDir string, extra []string) []string {
	args := []string{
		"--compile-commands-dir=" + compileDir,
		"--query-driver=" + sdkDir + "/**",
		"--background-index",
		"--header-insertion=never",
	}
	return append(args, extra...)
}

// findClangd is clangd on PATH, else the newest versioned LLVM clangd that
// pattern matches.
func findClangd(lookPath func(string) (string, error), pattern string) (string, error) {
	if p, err := lookPath("clangd"); err == nil {
		return p, nil
	}
	matches, _ := filepath.Glob(pattern)
	if len(matches) == 0 {
		return "", fmt.Errorf("the container image has no clangd (not on PATH or at %s)", pattern)
	}
	sort.Slice(matches, func(i, j int) bool { return llvmVersion(matches[i]) < llvmVersion(matches[j]) })
	return matches[len(matches)-1], nil
}

// llvmVersion is N in .../llvm-N/bin/clangd, or -1.
func llvmVersion(path string) int {
	dir := filepath.Base(filepath.Dir(filepath.Dir(path)))
	n, err := strconv.Atoi(strings.TrimPrefix(dir, "llvm-"))
	if err != nil {
		return -1
	}
	return n
}

func writeFileAtomic(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
