package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/matteomeneghetti/windlock/doctor"
	"github.com/matteomeneghetti/windlock/host"
	"github.com/matteomeneghetti/windlock/invoke"
	"github.com/matteomeneghetti/windlock/lockfile"
	"github.com/matteomeneghetti/windlock/tools"
)

func TestCLIHost(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"host"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	want, err := host.Current()
	if err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != want+"\n" {
		t.Fatalf("host printed %q, want %q", got, want+"\n")
	}
}

func TestCLIRejectsRun(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"run"}, nil, &stdout, &stderr); code == 0 {
		t.Fatal("run was accepted")
	}
	if !strings.Contains(stderr.String(), "unknown command \"run\"") {
		t.Fatalf("stderr %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("run wrote stdout: %s", stdout.String())
	}
}

func TestCLIRemovedCommands(t *testing.T) {
	for _, name := range []string{"env", "tools", "backend"} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{name}, nil, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "unknown command") {
			t.Fatalf("%s: exit %d stderr %q", name, code, stderr.String())
		}
	}
}

func TestCLIRejectsContainer(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"container"}, nil, &stdout, &stderr); code == 0 {
		t.Fatal("container was accepted")
	}
	if !strings.Contains(stderr.String(), "unknown command \"container\"") {
		t.Fatalf("stderr %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("container wrote stdout: %s", stdout.String())
	}
}

func TestCLILockRoundTrip(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "lockfile", "testdata", "windlock.lock.yml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, lockfile.Filename)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"write", path}, bytes.NewReader(raw), &stdout, &stderr); code != 0 {
		t.Fatalf("write exit %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"read", path}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("read exit %d: %s", code, stderr.String())
	}
	got, err := lockfile.Read(&stdout)
	if err != nil {
		t.Fatal(err)
	}
	want, err := lockfile.Read(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("cli round trip mismatch\nwant %#v\ngot  %#v", want, got)
	}
}

func TestCLIUsageErrors(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"add", "v4.3.1"}, `unknown command "add"`},
		{[]string{"target"}, "usage:"},
		{[]string{"target", "add", "app"}, "usage:"},
		{[]string{"target", "add", "app", "--board", "acme_board"}, "usage:"},
		{[]string{"target", "add", "--board", "acme_board", "--source", "apps/app"}, "usage:"},
		{[]string{"target", "add", "app", "--bord", "x", "--source", "y"}, "flag provided but not defined: -bord"},
		{[]string{"target", "rename", "app"}, `unknown target command "rename"`},
		{[]string{"target", "remove"}, "usage:"},
		{[]string{"zephyr", "upgrade", "v4.4.2"}, `unknown zephyr command "upgrade"`},
		{[]string{"zephyr", "add"}, "usage:"},
		{[]string{"init", "extra"}, "usage:"},
		{[]string{"build", ""}, "usage:"},
		{[]string{"west"}, "usage:"},
		{[]string{"new"}, "usage:"},
		{[]string{"target", "add", "app", "--board", "b", "--source", "s", "--sysbuild", "--no-sysbuild"}, "usage:"},
		{[]string{"new", "--board", "x"}, "usage:"},
		{[]string{"new", "demo", "--bord", "x"}, "flag provided but not defined: -bord"},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		if code := run(c.args, nil, &stdout, &stderr); code != 1 {
			t.Fatalf("%v: exit %d", c.args, code)
		}
		if !strings.Contains(stderr.String(), c.want) {
			t.Fatalf("%v: stderr %q lacks %q", c.args, stderr.String(), c.want)
		}
		if stdout.Len() != 0 {
			t.Fatalf("%v wrote stdout: %s", c.args, stdout.String())
		}
	}
}

func TestCLIProjectCommandsNeedInit(t *testing.T) {
	t.Setenv(tools.RootEnv, t.TempDir())
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	for _, args := range [][]string{{"target", "list"}, {"zephyr", "list"}, {"target", "default", "app"}, {"zephyr", "remove", "v4.3.1"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, nil, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "windlock init first") {
			t.Fatalf("%v: exit %d stderr %q", args, code, stderr.String())
		}
	}
}

func TestCLIPassesChildExitCode(t *testing.T) {
	commands["test-exit"] = func([]string, streams) error { return &invoke.ExitError{Code: 7} }
	t.Cleanup(func() { delete(commands, "test-exit") })
	var stdout, stderr bytes.Buffer
	if code := run([]string{"test-exit"}, nil, &stdout, &stderr); code != 7 {
		t.Fatalf("exit %d, want 7", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("windlock added output to the child's error: %q", stderr.String())
	}
}

func TestCLIWrappedExitErrorPrintsMessage(t *testing.T) {
	commands["test-wrapped-exit"] = func([]string, streams) error {
		return fmt.Errorf("target was not added: %w\nfix the board", &invoke.ExitError{Code: 7})
	}
	t.Cleanup(func() { delete(commands, "test-wrapped-exit") })
	var stdout, stderr bytes.Buffer
	if code := run([]string{"test-wrapped-exit"}, nil, &stdout, &stderr); code != 7 {
		t.Fatalf("exit %d, want 7", code)
	}
	if !strings.Contains(stderr.String(), "fix the board") {
		t.Fatalf("wrapped ExitError guidance swallowed: %q", stderr.String())
	}
}

func TestCLIVerboseFlag(t *testing.T) {
	for _, flag := range []string{"-v", "--verbose"} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{flag, "host"}, nil, &stdout, &stderr); code != 0 || stdout.Len() == 0 {
			t.Fatalf("%s host: exit %d stdout %q stderr %q", flag, code, stdout.String(), stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-v"}, nil, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("-v alone: exit %d stderr %q", code, stderr.String())
	}
}

func TestCLIVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if got, want := stdout.String(), "windlock "+version+"\n"; got != want {
		t.Fatalf("printed %q, want %q", got, want)
	}
}

func TestCLIHelp(t *testing.T) {
	for _, arg := range []string{"-h", "--help", "help"} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{arg}, nil, &stdout, &stderr); code != 0 {
			t.Fatalf("%s: exit %d", arg, code)
		}
		if !strings.Contains(stdout.String(), "usage:") || stderr.Len() != 0 {
			t.Fatalf("%s: stdout %q stderr %q", arg, stdout.String(), stderr.String())
		}
	}
}

func TestCLIDoctorRunsOnTheHost(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"doctor"}, nil, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "runs on the host") {
		t.Fatalf("exit %d stderr %q", code, stderr.String())
	}
}

type ttyBuf struct{ bytes.Buffer }

func (*ttyBuf) IsTTY() bool { return true }

func TestWriteDoctorTTYFormatting(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	results := []doctor.Result{
		{Status: doctor.OK, Name: "engine", Detail: "docker"},
		{Status: doctor.Warn, Name: "disk", Detail: "10 GiB free", Fix: "free up space"},
		{Status: doctor.Fail, Name: "running", Detail: "not responding", Fix: "colima start"},
		{Status: doctor.Skip, Name: "project", Detail: "engine down"},
	}

	var ttyOut ttyBuf
	writeDoctor(&ttyOut, results)
	got := ttyOut.String()
	for _, want := range []string{"✓", "!", "✗", "-", "→", "free up space", "colima start", "1 issue found, 1 warning"} {
		if !strings.Contains(got, want) {
			t.Fatalf("doctor tty output lacks %q:\n%s", want, got)
		}
	}

	var okOut ttyBuf
	writeDoctor(&okOut, []doctor.Result{{Status: doctor.OK, Name: "engine", Detail: "docker"}})
	if !strings.Contains(okOut.String(), "all checks passed") {
		t.Fatalf("doctor ok summary missing:\n%s", okOut.String())
	}

	var plainOut bytes.Buffer
	writeDoctor(&plainOut, results)
	if strings.Contains(plainOut.String(), "\x1b[") {
		t.Fatalf("plain doctor contained ANSI escapes:\n%q", plainOut.String())
	}
	if !strings.Contains(plainOut.String(), "fail  running   not responding; colima start") {
		t.Fatalf("plain doctor format changed:\n%q", plainOut.String())
	}
}

func TestUsageTTYVsPlain(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	var plain bytes.Buffer
	usage(&plain)
	if strings.Contains(plain.String(), "\x1b[") {
		t.Fatalf("plain usage contained ANSI escapes:\n%q", plain.String())
	}
	if !strings.Contains(plain.String(), "usage: windlock") {
		t.Fatalf("plain usage missing header:\n%q", plain.String())
	}

	var styled ttyBuf
	usage(&styled)
	if !strings.Contains(styled.String(), "\x1b[") || !strings.Contains(styled.String(), "usage:") {
		t.Fatalf("tty usage missing ANSI styling:\n%q", styled.String())
	}
}
