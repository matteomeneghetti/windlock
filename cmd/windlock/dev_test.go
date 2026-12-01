package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRoutesDev(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"clangd"}, true},
		{[]string{"clangd", "--target", "app"}, true},
		{[]string{"setup", "vscode"}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := routes("dev", c.args); got != c.want {
			t.Errorf("routes(dev %q) = %v, want %v", c.args, got, c.want)
		}
	}
	if !routes("build", nil) || routes("doctor", nil) {
		t.Error("routing of build or doctor changed")
	}
}

func TestTargetFlag(t *testing.T) {
	cases := []struct {
		in     []string
		target string
		rest   []string
		bad    bool
	}{
		{nil, "", nil, false},
		{[]string{"--log=verbose"}, "", []string{"--log=verbose"}, false},
		{[]string{"--target", "hub", "--log=verbose"}, "hub", []string{"--log=verbose"}, false},
		{[]string{"--target=hub"}, "hub", []string{}, false},
		{[]string{"--target"}, "", nil, true},
		{[]string{"--target", "--log"}, "", nil, true},
		{[]string{"--target="}, "", nil, true},
	}
	for _, c := range cases {
		target, rest, err := targetFlag(c.in)
		if (err != nil) != c.bad {
			t.Errorf("%q: err %v", c.in, err)
			continue
		}
		if !c.bad && (target != c.target || !reflect.DeepEqual(rest, c.rest)) {
			t.Errorf("%q: got %q %q, want %q %q", c.in, target, rest, c.target, c.rest)
		}
	}
}

func TestCLIDevUsage(t *testing.T) {
	for _, args := range [][]string{{"dev"}, {"dev", "setup"}, {"dev", "setup", "--target", "x"}, {"dev", "setup", "vscode", "extra"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, nil, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "usage:") {
			t.Errorf("%q: exit %d stderr %q", args, code, stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"dev", "nope"}, nil, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "unknown dev command") {
		t.Errorf("exit %d stderr %q", code, stderr.String())
	}
}

func TestCLIDevSetupWritesProject(t *testing.T) {
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	var stdout, stderr bytes.Buffer
	if code := run([]string{"dev", "setup", "zed", "--target", "hub"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".zed", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"--target"`) || !strings.Contains(string(raw), `"hub"`) {
		t.Fatalf("settings %s", raw)
	}
	if stdout.Len() != 0 {
		t.Fatalf("setup wrote stdout: %s", stdout.String())
	}
}
