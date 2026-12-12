package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/matteomeneghetti/windlock/container"
	"github.com/matteomeneghetti/windlock/internal/linuxbin"
	"github.com/matteomeneghetti/windlock/internal/rootlock"
	"github.com/matteomeneghetti/windlock/internal/tty"
	"github.com/matteomeneghetti/windlock/internal/ui"
	"github.com/matteomeneghetti/windlock/invoke"
	"github.com/matteomeneghetti/windlock/lockfile"
	"github.com/matteomeneghetti/windlock/setup"
	"github.com/matteomeneghetti/windlock/tools"
)

// routed commands run inside the container.
var routed = map[string]bool{
	"init": true, "sync": true, "build": true, "west": true, "shell": true, "target": true, "zephyr": true,
}

// routes reports whether a command runs in the container (including dev clangd).
func routes(name string, args []string) bool {
	return routed[name] || (name == "dev" && len(args) > 0 && args[0] == "clangd")
}

// dispatch runs cmd on the host or inside the container as needed.
func dispatch(name string, cmd func([]string, streams) error, args []string, s streams) error {
	if !routes(name, args) || container.Inside() {
		return cmd(args, s)
	}
	// The command checks its own arguments, then stops before doing anything.
	check := s
	check.routing = true
	if err := cmd(args, check); !errors.Is(err, errRouted) {
		return err
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	// The probe is on the host's USB, so these run on the host.
	if sub := invoke.WestSubcommand(args); name == "west" && hostWest[sub] {
		if sub == "debug" || sub == "attach" {
			return runHostDebug(wd, args, s)
		}
		return runHostWest(wd, args, s)
	}
	return runInContainer(wd, append([]string{name}, args...), containerOpts{lock: mutates(name, args)}, s)
}

// checkContainerMounts fails if the project directory wasn't shared into the container.
func checkContainerMounts() error {
	if !container.Inside() {
		return nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	return container.CheckMounts(wd)
}

// Overridden in tests.
var (
	linuxBinary  = linuxbin.Path
	ensureVolume = container.EnsureVolume
)

// mutates reports whether a command writes to the toolchain root and needs the lock.
func mutates(name string, args []string) bool {
	switch name {
	case "init", "sync":
		return true
	case "target", "zephyr":
		return len(args) > 0 && (args[0] == "add" || args[0] == "remove")
	}
	return false
}

type containerOpts struct {
	lock        bool
	hostNetwork bool
}

func runInContainer(project string, args []string, opts containerOpts, s streams) error {
	root, err := tools.Root()
	if err != nil {
		return err
	}
	engine, err := container.FindEngine()
	if err != nil {
		return err
	}
	triple, err := container.Triple(runtime.GOARCH)
	if err != nil {
		return err
	}
	binary, err := linuxBinary(filepath.Join(root, "container", "bin"))
	if err != nil {
		return err
	}
	if opts.lock {
		l, err := rootlock.Acquire(root, s.errOut)
		if err != nil {
			return err
		}
		defer l.Release()
	}
	installs := args[0] == "init" || args[0] == "sync"
	if s.verbose {
		args = append([]string{"-v"}, args...)
	}
	spec := container.Spec{
		Engine:         engine,
		Image:          projectImage(project),
		Platform:       "linux/" + runtime.GOARCH,
		Volume:         container.VolumeName(root, triple),
		ProjectEntries: container.CountEntries(project),
		Project:        project,
		Binary:         binary,
		Args:           args,
		TTY:            tty.Is(os.Stdin) && tty.Is(os.Stdout),
		UID:            os.Getuid(),
		GID:            os.Getgid(),
		Windows:        runtime.GOOS == "windows",
		HostNetwork:    opts.hostNetwork,
	}
	for _, key := range []string{"TERM", "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "CI"} {
		if v := os.Getenv(key); v != "" {
			spec.Env = append(spec.Env, key+"="+v)
		}
	}
	sp := ui.StartSpinnerDelayed(s.errOut, "preparing container environment", 150*time.Millisecond)
	err = ensureVolume(engine, spec.Image, spec.Platform, spec.Volume, spec.UID, spec.GID)
	sp.Clear()
	if err != nil {
		if down := container.CheckRunning(engine); down != nil {
			return down
		}
		return err
	}
	if installs {
		if info, err := container.GetInfo(engine); err == nil && info.SizeWarning() != "" {
			fmt.Fprintln(s.errOut, ui.For(s.errOut).Warning(info.SizeWarning()))
		}
	}
	cmd := container.Command(spec)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.in, s.out, s.errOut
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return &invoke.ExitError{Code: exit.ExitCode()}
	}
	return err
}

// projectImage returns the project's locked image, falling back to the default pin.
func projectImage(project string) string {
	lock, err := lockfile.ReadFile(filepath.Join(project, lockfile.Filename))
	if err == nil && lock.Container.Image != "" {
		return lock.Container.Image
	}
	return tools.ContainerImage
}

// holdRootLock serializes writes to root (including lazy SDK installs in the container).
func holdRootLock(root string, log io.Writer) (func(), error) {
	l, err := rootlock.Acquire(root, log)
	if err != nil {
		return nil, err
	}
	return func() { _ = l.Release() }, nil
}

func newInContainer(dir, name, board, revision string, s streams) error {
	initFn := func(appDir, revision string, _ io.Writer) error {
		args := []string{"init"}
		if revision != "" {
			args = append(args, "--zephyr", revision)
		}
		return runInContainer(appDir, args, containerOpts{lock: true}, s)
	}
	addFn := func(appDir, name, board, source string, opts setup.TargetOptions, _ io.Writer) error {
		args := []string{"target", "add", name, "--board", board, "--source", source}
		if opts.Default {
			args = append(args, "--default")
		}
		return runInContainer(appDir, args, containerOpts{lock: true}, s)
	}
	return setup.NewWith(dir, name, board, revision, s.errOut, initFn, addFn)
}
