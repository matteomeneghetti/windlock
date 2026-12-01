package invoke

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestClangdArgs(t *testing.T) {
	got := clangdArgs("/p/build/app/app", "/windlock/root/sdk/1.0.0/linux-aarch64/zephyr-sdk-1.0.0", []string{"--log=verbose"})
	want := []string{
		"--compile-commands-dir=/p/build/app/app",
		"--query-driver=/windlock/root/sdk/1.0.0/linux-aarch64/zephyr-sdk-1.0.0/**",
		"--background-index",
		"--header-insertion=never",
		"--log=verbose",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args %q, want %q", got, want)
	}
}

func noPath(string) (string, error) { return "", errors.New("not found") }

func TestFindClangdPrefersPATH(t *testing.T) {
	got, err := findClangd(func(name string) (string, error) { return "/usr/bin/" + name, nil }, "/nonexistent/*")
	if err != nil || got != "/usr/bin/clangd" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestFindClangdNewestLLVM(t *testing.T) {
	dir := t.TempDir()
	for _, v := range []string{"9", "20", "18"} {
		bin := filepath.Join(dir, "llvm-"+v, "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, "clangd"), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got, err := findClangd(noPath, filepath.Join(dir, "llvm-*", "bin", "clangd"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "llvm-20", "bin", "clangd"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFindClangdMissing(t *testing.T) {
	_, err := findClangd(noPath, filepath.Join(t.TempDir(), "llvm-*", "bin", "clangd"))
	if err == nil || !strings.Contains(err.Error(), "no clangd") {
		t.Fatalf("err %v", err)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "config.yaml")
	for _, content := range []string{"one\n", "two\n"} {
		if err := writeFileAtomic(path, content); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(path)
		if err != nil || string(raw) != content {
			t.Fatalf("read %q, %v", raw, err)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("left temp files: %v", entries)
	}
}

func TestClangdConfigKeepsImacros(t *testing.T) {
	// autoconf.h arrives through -imacros; removing it would break every file.
	if strings.Contains(clangdConfig, "imacros") {
		t.Fatal("clangd config removes -imacros")
	}
}
