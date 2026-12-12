package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/matteomeneghetti/windlock/tools"
)

func TestWriteNotesIncludesDefaultStack(t *testing.T) {
	var buf bytes.Buffer
	if err := writeNotes(&buf); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{
		"### Default stack",
		"`" + tools.DefaultZephyr + "`",
		"Lockfile schema:",
		"CMake",
		"Python",
		"OpenOCD",
		"dfu-util",
		"`" + tools.ContainerImage + "`",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("release notes missing %q:\n%s", want, got)
		}
	}
	// Flash tools line should not repeat Python/uv already listed under Build tools.
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "**Flash tools:**") && strings.Contains(line, "Python") {
			t.Fatalf("flash tools repeated build tools: %q", line)
		}
	}
}
