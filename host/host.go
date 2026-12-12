// Package host maps the running GOOS/GOARCH to a Zephyr SDK host triple.
package host

import (
	"fmt"
	"runtime"
	"strings"
)

// Triples are the supported host triples (Linux builds in containers; macOS is host-only).
var Triples = []string{"macos-aarch64", "macos-x86_64", "linux-x86_64", "linux-aarch64"}

// Builds reports whether triple runs container builds and needs SDK bundles.
func Builds(triple string) bool { return strings.HasPrefix(triple, "linux-") }

// Detect maps a GOOS/GOARCH pair to one of Triples.
func Detect(goos, goarch string) (string, error) {
	osName, okOS := map[string]string{"darwin": "macos", "linux": "linux"}[goos]
	archName, okArch := map[string]string{"arm64": "aarch64", "amd64": "x86_64"}[goarch]
	if !okOS || !okArch {
		return "", fmt.Errorf("unsupported host: GOOS=%q GOARCH=%q", goos, goarch)
	}
	return osName + "-" + archName, nil
}

// Current returns the binary's host triple (darwin/amd64 reports macos-x86_64 even under Rosetta).
func Current() (string, error) {
	return Detect(runtime.GOOS, runtime.GOARCH)
}
