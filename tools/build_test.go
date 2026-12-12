package tools

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDTCMakeArgsSkipYAML(t *testing.T) {
	got := dtcMakeArgs(4, "/cache/build-tools/f/bin/flex", "/cache/build-tools/b/bin/bison")
	want := []string{
		"-j4",
		"dtc",
		"LEX=/cache/build-tools/f/bin/flex",
		"BISON=/cache/build-tools/b/bin/bison",
		"NO_YAML=1",
		"PKG_CONFIG=/usr/bin/false",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("make args %q, want %q", got, want)
	}
}

func TestBuildEnvKeepsNothingOfTheUsers(t *testing.T) {
	root := t.TempDir()
	for k, v := range map[string]string{
		"CC": "/opt/homebrew/bin/gcc-14", "CFLAGS": "-O3", "LDFLAGS": "-L/opt/homebrew/lib",
		"PKG_CONFIG_PATH": "/opt/homebrew/lib/pkgconfig", "TMPDIR": "/var/folders/x", "PATH": "/opt/homebrew/bin:/usr/bin",
		"DEVELOPER_DIR": "/Applications/Xcode.app/Contents/Developer",
	} {
		t.Setenv(k, v)
	}
	env := map[string]string{}
	for _, kv := range buildEnv(root, []string{"/root/cache/build-tools/k/bin"}) {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	for _, k := range []string{"CFLAGS", "LDFLAGS", "PKG_CONFIG_PATH"} {
		if _, ok := env[k]; ok {
			t.Errorf("%s leaked into the build", k)
		}
	}
	// On a Mac windlock names the developer tools' clang itself.
	if env["CC"] == "/opt/homebrew/bin/gcc-14" {
		t.Error("the user's CC leaked into the build")
	}
	path := strings.Split(env["PATH"], ":")
	if path[0] != "/root/cache/build-tools/k/bin" || strings.Join(path[len(path)-4:], ":") != "/usr/bin:/bin:/usr/sbin:/sbin" {
		t.Errorf("PATH %s", env["PATH"])
	}
	for _, dir := range path {
		if strings.HasPrefix(dir, "/opt/homebrew") {
			t.Errorf("PATH has the user's %s", dir)
		}
	}
	if !strings.HasPrefix(env["TMPDIR"], root) || !strings.HasPrefix(env["HOME"], root) {
		t.Errorf("TMPDIR %s HOME %s are outside the root", env["TMPDIR"], env["HOME"])
	}
	if env["DEVELOPER_DIR"] == "" || env["LC_ALL"] != "C" {
		t.Errorf("env %v", env)
	}
}

func TestExtractSourceFindsTopDirectory(t *testing.T) {
	root := t.TempDir()
	archive := tarGZ(t, map[string]string{"thing-2.1/configure": "#!/bin/sh\n"})
	src, err := extractSource(root, archive, strings.Repeat("a", 64))
	if err != nil || filepath.Base(src) != "thing-2.1" {
		t.Fatalf("src %s err %v", src, err)
	}
	flat := tarGZ(t, map[string]string{"a": "1", "b": "2"})
	if _, err := extractSource(root, flat, strings.Repeat("b", 64)); err == nil {
		t.Fatal("a tarball without one top directory was accepted")
	}
	if _, err := os.Stat(filepath.Join(root, "cache", "build", strings.Repeat("b", 64))); !os.IsNotExist(err) {
		t.Fatalf("failed extractSource left cache/build behind: %v", err)
	}
}

func TestBuildFromSourceCleansBuildDir(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make not on PATH")
	}
	root := t.TempDir()
	prefix := filepath.Join(root, "prefix")
	sum := strings.Repeat("c", 64)
	configure := "#!/bin/sh\n" +
		"prefix=\"${1#--prefix=}\"\n" +
		"cat > Makefile <<EOF\n" +
		"all:\n" +
		"\t@echo built > built.txt\n" +
		"install:\n" +
		"\tmkdir -p $prefix/bin\n" +
		"\tcp built.txt $prefix/bin/built.txt\n" +
		"EOF\n"
	archive := tarGZ(t, map[string]string{"fake-1.0/configure": configure})
	if err := buildFromSource(root, archive, sum, prefix, nil, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(prefix, "bin", "built.txt")); err != nil {
		t.Fatalf("product not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "cache", "build", sum)); !os.IsNotExist(err) {
		t.Fatalf("build directory was not removed after build: %v", err)
	}
}

func TestRunLoggedUsesBuildEnvPATH(t *testing.T) {
	envBin := t.TempDir()
	hostBin := t.TempDir()
	envTool := filepath.Join(envBin, "only-in-build-env")
	hostTool := filepath.Join(hostBin, "only-on-host-path")
	for _, p := range []string{envTool, hostTool} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", hostBin)
	env := []string{"PATH=" + envBin}

	// Must succeed even when the command is absent from the parent process's PATH.
	if err := runLogged(io.Discard, "", env, "only-in-build-env"); err != nil {
		t.Fatalf("command in env PATH failed: %v", err)
	}
	// Must fail rather than falling back to the parent process's PATH.
	if err := runLogged(io.Discard, "", env, "only-on-host-path"); err == nil {
		t.Fatal("leaked binary from parent process PATH")
	}
}
