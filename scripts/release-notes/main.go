// Command release-notes prints the default stack summary prepended to GitHub Release notes.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/matteomeneghetti/windlock/lockfile"
	"github.com/matteomeneghetti/windlock/tools"
)

var displayNames = map[string]string{
	"cmake":    "CMake",
	"ninja":    "Ninja",
	"python":   "Python",
	"uv":       "uv",
	"dtc":      "dtc",
	"gperf":    "gperf",
	"openocd":  "OpenOCD",
	"dfu-util": "dfu-util",
}

func main() {
	if err := writeNotes(os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "release-notes: %v\n", err)
		os.Exit(1)
	}
}

func writeNotes(w io.Writer) error {
	buildTools, err := tools.DefaultBuildTools("linux-x86_64")
	if err != nil {
		return err
	}
	flashTools, err := tools.DefaultFlashTools("linux-x86_64")
	if err != nil {
		return err
	}

	buildSet := map[string]bool{}
	for _, t := range buildTools {
		buildSet[t.Name] = true
	}
	var flashOnly []tools.Tool
	for _, t := range flashTools {
		if !buildSet[t.Name] {
			flashOnly = append(flashOnly, t)
		}
	}

	schema := fmt.Sprintf("`v%d`", lockfile.Schema)
	if lockfile.MinSchema < lockfile.Schema {
		schema = fmt.Sprintf("`v%d`–`v%d` (writes `v%d`)", lockfile.MinSchema, lockfile.Schema, lockfile.Schema)
	}

	fmt.Fprintln(w, "### Default stack")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- **Zephyr:** defaults to `%s` (via `windlock init`)\n", tools.DefaultZephyr)
	fmt.Fprintf(w, "- **Lockfile schema:** %s\n", schema)
	fmt.Fprintf(w, "- **Build tools:** %s\n", formatTools(buildTools))
	fmt.Fprintf(w, "- **Flash tools:** %s\n", formatTools(flashOnly))
	fmt.Fprintf(w, "- **Container image:** `%s`\n", tools.ContainerImage)
	return nil
}

func formatTools(list []tools.Tool) string {
	parts := make([]string, 0, len(list))
	for _, t := range list {
		name := displayNames[t.Name]
		if name == "" {
			name = t.Name
		}
		parts = append(parts, fmt.Sprintf("%s `%s`", name, t.Version))
	}
	return strings.Join(parts, ", ")
}
