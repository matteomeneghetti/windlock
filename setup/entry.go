package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/matteomeneghetti/windlock/lockfile"
	"github.com/matteomeneghetti/windlock/tools"
)

type hostEnv struct {
	root, triple, hostBin string
	log                   io.Writer
}

func (h hostEnv) python() string { return filepath.Join(h.hostBin, "python3") }

func (h hostEnv) sdkDirs(version string) (installBase, sdkDir string) {
	installBase = filepath.Join(h.root, "sdk", version, h.triple)
	return installBase, filepath.Join(installBase, "zephyr-sdk-"+version)
}

func (h hostEnv) env(w workspace) []string { return childEnv(h.hostBin, w.venv, h.root, "") }

type workspace struct{ dir, venv, west string }

func newWorkspace(dir string) workspace {
	venv := filepath.Join(dir, ".venv")
	return workspace{dir: dir, venv: venv, west: filepath.Join(venv, "bin", "west")}
}

type entrySpec struct {
	name, url, revision, commit string
	manifest                    bool
	checkTree                   func(zephyrDir string) error // runs after workspace init, before Python/SDK setup
	pythonInputs                string
	pythonPins                  []string
	resolvePython               bool
}

// prepareEntry brings one workspace in line with spec and returns its locked entry and west version.
func prepareEntry(h hostEnv, appDir string, spec entrySpec, westSpec string, boards []string) (lockfile.Zephyr, string, error) {
	bootWest, err := bootstrapWest(h, westSpec)
	if err != nil {
		return lockfile.Zephyr{}, "", err
	}
	w, err := ensureWorkspace(h, appDir, spec, bootWest)
	if err != nil {
		return lockfile.Zephyr{}, "", err
	}
	zephyrDir := filepath.Join(w.dir, "zephyr")
	if spec.checkTree != nil {
		if err := spec.checkTree(zephyrDir); err != nil {
			return lockfile.Zephyr{}, "", err
		}
	}
	westVersion, pyInputs, pyPins, err := setupPython(h, w, appDir, spec, westSpec)
	if err != nil {
		return lockfile.Zephyr{}, "", err
	}
	commit, err := revParse(zephyrDir)
	if err != nil {
		return lockfile.Zephyr{}, "", err
	}
	if spec.commit != "" && commit != spec.commit {
		return lockfile.Zephyr{}, "", fmt.Errorf("zephyr %s commit is %s, want %s", spec.name, commit, spec.commit)
	}
	fmt.Fprintf(childLog(h.log), "%s: zephyr commit %s\n", spec.name, commit)
	sdk, err := readSDKVersion(zephyrDir)
	if err != nil {
		return lockfile.Zephyr{}, "", err
	}
	// The freeze comes before the toolchains because module board roots come from it.
	var freeze string
	var projects []lockfile.Project
	err = runStep(h.log, fmt.Sprintf("freezing zephyr %s manifest", spec.name), func(func(string)) (string, error) {
		var ferr error
		freeze, projects, ferr = freezeManifest(h, w)
		if ferr != nil {
			return "", ferr
		}
		return fmt.Sprintf("froze zephyr %s manifest (%d projects)", spec.name, len(projects)), nil
	})
	if err != nil {
		return lockfile.Zephyr{}, "", err
	}
	toolchains, err := toolchainsForBoards(boardRoots(appDir, w.dir, projects), boards)
	if err != nil {
		return lockfile.Zephyr{}, "", err
	}
	fmt.Fprintf(childLog(h.log), "%s: SDK_VERSION %s, toolchains %v\n", spec.name, sdk, toolchains)
	if err := installSDK(h, w, sdk, toolchains); err != nil {
		return lockfile.Zephyr{}, "", err
	}
	if installBase, sdkDir := h.sdkDirs(sdk); !SDKInstalled(sdkDir, sdk) {
		_ = removeIncompleteSDK(installBase, sdk)
		return lockfile.Zephyr{}, "", fmt.Errorf("%s does not hold SDK %s after install", sdkDir, sdk)
	}
	sum := sha256.Sum256([]byte(freeze))
	return lockfile.Zephyr{
		Name:           spec.name,
		URL:            spec.url,
		Revision:       spec.revision,
		Commit:         commit,
		SDK:            sdk,
		Toolchains:     toolchains,
		ManifestSHA256: hex.EncodeToString(sum[:]),
		Projects:       projects,

		PythonInputsSHA256: pyInputs,
		PythonRequirements: pyPins,
	}, westVersion, nil
}

func bootstrapWest(h hostEnv, westSpec string) (string, error) {
	bootstrap := filepath.Join(h.root, "cache", "bootstrap-venv")
	if err := os.MkdirAll(filepath.Join(h.root, "cache", "pip"), 0o755); err != nil {
		return "", err
	}
	west := filepath.Join(bootstrap, "bin", "west")
	if _, err := os.Stat(filepath.Join(bootstrap, "bin", "python")); err == nil {
		if want, ok := strings.CutPrefix(westSpec, "west=="); ok {
			if got, err := readWestVersion(west, childEnv(h.hostBin, bootstrap, h.root, "")); err == nil && got == want {
				return west, nil
			}
		}
	}
	err := runSimpleStep(h.log, "bootstrapping west", "bootstrapped west", func() error {
		if err := ensureVenv(h.python(), bootstrap, h.root, h.log); err != nil {
			return err
		}
		return pipInstall(bootstrap, h.root, westSpec, h.log)
	})
	if err != nil {
		return "", err
	}
	return west, nil
}

func ensureWorkspace(h hostEnv, appDir string, spec entrySpec, bootWest string) (workspace, error) {
	if spec.manifest {
		plan, err := planWorkspace(h.root, appDir)
		if err != nil {
			return workspace{}, err
		}
		return newWorkspace(plan.dir), ensureManifestWorkspace(h, plan, appDir, bootWest)
	}
	dir := filepath.Join(h.root, "workspaces", spec.commit)
	return newWorkspace(dir), ensureWestWorkspace(h, dir, spec, bootWest)
}

func setupPython(h hostEnv, w workspace, appDir string, spec entrySpec, westSpec string) (westVersion, inputs string, pins []string, err error) {
	env := h.env(w)
	err = runStep(h.log, fmt.Sprintf("preparing zephyr %s Python environment", spec.name), func(func(string)) (string, error) {
		if err := ensureVenv(h.python(), w.venv, h.root, h.log); err != nil {
			return "", err
		}
		if _, err := h.uvRun(w, "pip", "install", "--python", filepath.Join(w.venv, "bin", "python"), westSpec); err != nil {
			return "", fmt.Errorf("uv pip install %s: %w", westSpec, err)
		}
		var rerr error
		westVersion, rerr = readWestVersion(w.west, env)
		if rerr != nil {
			return "", rerr
		}
		return fmt.Sprintf("prepared zephyr %s Python environment (west %s)", spec.name, westVersion), nil
	})
	if err != nil {
		return "", "", nil, err
	}
	err = runSimpleStep(h.log,
		fmt.Sprintf("updating zephyr %s modules", spec.name),
		fmt.Sprintf("updated zephyr %s modules", spec.name),
		func() error {
			if err := runStreaming(h.log, w.dir, env, w.west, "update"); err != nil {
				return fmt.Errorf("west update: %w", err)
			}
			return nil
		},
	)
	if err != nil {
		return "", "", nil, err
	}
	inputs, pins, err = pythonPins(h, w, appDir, spec, westVersion)
	if err != nil {
		return "", "", nil, err
	}
	if err := syncPins(h, w, pins); err != nil {
		return "", "", nil, err
	}
	return westVersion, inputs, pins, nil
}

// freezeManifest returns west manifest --freeze --active-only and its projects;
// inactive projects such as canopennode are not cloned and cannot be frozen.
func freezeManifest(h hostEnv, w workspace) (string, []lockfile.Project, error) {
	freeze, err := runStdout(io.Discard, w.dir, h.env(w), w.west, "manifest", "--freeze", "--active-only")
	if err != nil {
		return "", nil, fmt.Errorf("west manifest --freeze: %w", err)
	}
	projects, err := parseFreeze(freeze)
	return freeze, projects, err
}

// parseFreeze returns the projects in west manifest --freeze output, in
// manifest order. A project without a path lives at its name.
func parseFreeze(text string) ([]lockfile.Project, error) {
	var doc struct {
		Manifest struct {
			Projects []struct {
				Name     string `yaml:"name"`
				Path     string `yaml:"path"`
				Revision string `yaml:"revision"`
			} `yaml:"projects"`
		} `yaml:"manifest"`
	}
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, fmt.Errorf("west manifest --freeze: %w", err)
	}
	out := []lockfile.Project{}
	for _, p := range doc.Manifest.Projects {
		if !isHex(p.Revision, 40) {
			return nil, fmt.Errorf("west manifest --freeze: project %s revision %q is not a commit", p.Name, p.Revision)
		}
		path := p.Path
		if path == "" {
			path = p.Name
		}
		out = append(out, lockfile.Project{Name: p.Name, Path: path, Revision: p.Revision})
	}
	return out, nil
}

// Overridden in tests to avoid network fetches.
var fetchSums = fetchReleaseSums

func fetchReleaseSums(versions []string, log io.Writer) (map[string]string, error) {
	out := map[string]string{}
	for _, version := range versions {
		var text string
		err := runSimpleStep(log,
			fmt.Sprintf("fetching SDK %s checksums", version),
			fmt.Sprintf("fetched SDK %s checksums", version),
			func() error {
				var ferr error
				text, ferr = tools.FetchText(sdkReleaseURL(version, "sha256.sum"), 2<<20)
				return ferr
			},
		)
		if err != nil {
			return nil, err
		}
		out[version] = text
	}
	return out, nil
}

func shortCommit(commit string) string {
	if len(commit) > 8 {
		return commit[:8]
	}
	return commit
}
