package invoke

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const containerMarker = ".windlock-container"

// removeStaleBuild removes buildDir if its CMake cache wasn't created by the
// container (west -p always fails when cached Zephyr paths don't exist here).
func removeStaleBuild(buildDir string, log io.Writer) error {
	if _, err := os.Stat(filepath.Join(buildDir, "CMakeCache.txt")); err != nil {
		return nil
	}
	if _, err := os.Stat(filepath.Join(buildDir, containerMarker)); err == nil {
		return nil
	}
	fmt.Fprintf(log, "removing %s: it was not configured by this windlock's container\n", buildDir)
	return os.RemoveAll(buildDir)
}

// recordContainer writes containerMarker after a build (pristine builds wipe the dir first).
func recordContainer(buildDir string) error {
	if _, err := os.Stat(buildDir); err != nil {
		return nil
	}
	return os.WriteFile(filepath.Join(buildDir, containerMarker), nil, 0o644)
}
