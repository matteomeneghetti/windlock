package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/matteomeneghetti/windlock/container"
	"github.com/matteomeneghetti/windlock/flash"
	"github.com/matteomeneghetti/windlock/host"
	"github.com/matteomeneghetti/windlock/internal/ui"
	"github.com/matteomeneghetti/windlock/invoke"
	"github.com/matteomeneghetti/windlock/lockfile"
	"github.com/matteomeneghetti/windlock/setup"
	"github.com/matteomeneghetti/windlock/tools"
)

// hostWest are the west commands that run on the host, where the probe is
// on USB; debug and attach also run gdb in the container.
var hostWest = map[string]bool{"flash": true, "debugserver": true, "rtt": true, "debug": true, "attach": true}

type hostFlash struct {
	root, project, defaultBuild string
	ws                          flash.Workspace
	tools                       flash.Tools
}

// Overridden in tests.
var (
	installFlash = tools.Install
	copyZephyr   = func(project string, entry lockfile.Zephyr, dst string) error {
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
		ws, err := setup.WorkspaceDir(container.RootPath, project, entry.Commit)
		if err != nil {
			return err
		}
		return container.CopyOut(engine, projectImage(project), "linux/"+runtime.GOARCH,
			container.VolumeName(root, triple), path.Join(filepath.ToSlash(ws), "zephyr"), dst, "scripts", "VERSION")
	}
	syncVenv = setup.SyncVenv
)

// prepareHostFlash installs flash tools and prepares the host workspace under root lock.
func prepareHostFlash(project string, s streams) (hostFlash, error) {
	root, err := tools.Root()
	if err != nil {
		return hostFlash{}, err
	}
	lock, err := lockfile.ReadFile(filepath.Join(project, lockfile.Filename))
	if err != nil {
		return hostFlash{}, fmt.Errorf("%w; run windlock init first", err)
	}
	entry, err := lock.DefaultEntry()
	if err != nil {
		return hostFlash{}, err
	}
	triple, err := host.Current()
	if err != nil {
		return hostFlash{}, err
	}
	set, err := setup.FlashSet(lock, triple)
	if err != nil {
		return hostFlash{}, err
	}
	release, err := holdRootLock(root, s.errOut)
	if err != nil {
		return hostFlash{}, err
	}
	defer release()
	// Only show the install log when it installed something or failed.
	var log bytes.Buffer
	var sp *ui.Spinner
	if !s.verbose {
		sp = ui.StartSpinnerDelayed(s.errOut, "preparing host flash tools", 150*time.Millisecond)
	}
	bin, err := installFlash(set, &log)
	installedTools := bytes.Contains(log.Bytes(), []byte(": installing"))
	switch {
	case err != nil:
		if sp != nil {
			sp.Fail("installing host flash tools")
		}
		_, _ = s.errOut.Write(log.Bytes())
		return hostFlash{}, err
	case installedTools && sp != nil && sp.Active():
		sp.Done("installed host flash tools")
	default:
		if sp != nil {
			sp.Clear()
		}
		if installedTools || s.verbose {
			_, _ = s.errOut.Write(log.Bytes())
		}
	}
	flashOut := setup.NewOutput(s.errOut, root, "flash", s.verbose)
	defer flashOut.Close()
	ws, err := flash.Ensure(root, entry, flash.Steps{
		CopyZephyr: func(dst string) error {
			var csp *ui.Spinner
			if !s.verbose {
				csp = ui.StartSpinnerDelayed(s.errOut, "copying zephyr scripts for host flash", 150*time.Millisecond)
			}
			err := copyZephyr(project, entry, dst)
			if csp != nil {
				if err != nil {
					csp.Fail("copying zephyr scripts for host flash")
				} else {
					csp.Done("copied zephyr scripts for host flash")
				}
			}
			return err
		},
		SyncVenv: func(venv string, pins []string) error {
			return syncVenv(bin, root, venv, pins, flashOut)
		},
	}, flashOut)
	if err != nil {
		return hostFlash{}, err
	}
	h := hostFlash{
		root: root, project: project, ws: ws,
		tools: flash.Tools{
			Bin:            bin,
			OpenOCDScripts: filepath.Join(filepath.Dir(bin), "openocd", "scripts"),
			LookPath:       exec.LookPath,
		},
	}
	if cfg, err := lockfile.ReadConfigFile(filepath.Join(project, lockfile.ConfigFilename)); err == nil {
		if t, err := cfg.TargetNamed(""); err == nil {
			h.defaultBuild = filepath.Join(project, "build", t.Name)
		}
	}
	return h, nil
}

func runHostWest(project string, args []string, s streams) error {
	global, rest := splitWestGlobal(args)
	h, err := prepareHostFlash(project, s)
	if err != nil {
		return err
	}
	westArgs, _, err := flash.Args(flash.Request{Project: project, DefaultBuild: h.defaultBuild, Args: rest}, h.tools)
	if err != nil {
		return err
	}
	cmd, err := flash.Command(h.ws, h.root, h.tools, append(global, westArgs...))
	if err != nil {
		return err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.in, s.out, s.errOut
	return exitError(cmd.Run())
}

// runHostDebug starts the debug server on the host and connects container gdb over TCP.
func runHostDebug(project string, args []string, s streams) error {
	engine, err := container.FindEngine()
	if err != nil {
		return err
	}
	hostAddr, hostNet := container.HostAddress(engine, runtime.GOOS)
	global, rest := splitWestGlobal(args)
	sub, opts := rest[0], rest[1:]
	h, err := prepareHostFlash(project, s)
	if err != nil {
		return err
	}
	westArgs, runner, err := flash.Args(flash.Request{
		Project:      project,
		DefaultBuild: h.defaultBuild,
		Args:         append([]string{"debugserver"}, opts...),
		Attach:       sub == "attach",
	}, h.tools)
	if err != nil {
		return err
	}
	debug, ok := flash.DebugRunners[runner]
	if !ok {
		return fmt.Errorf("runner %s has no debug server windlock can reach from the container; use -r openocd, -r jlink or -r pyocd", runner)
	}
	port := flash.OptionValue(opts, "--gdb-port", "--gdb-port")
	if port == "" {
		port = debug.Port
	}
	domain, err := flash.DomainDir(flash.BuildDir(westArgs[1:], project, h.defaultBuild))
	if err != nil {
		return err
	}
	cmd, err := flash.Command(h.ws, h.root, h.tools, append(global, westArgs...))
	if err != nil {
		return err
	}
	server, err := startDebugServer(cmd, debug.Ready, s.verbose, s.errOut)
	if err != nil {
		return err
	}
	defer server.stop()
	defer server.stopOnSignal()()
	if err := server.waitReady(30 * time.Second); err != nil {
		return err
	}
	inner := []string{"gdb-remote", "--runner", runner, "--remote", hostAddr + ":" + port, "--build-dir", domain}
	if sub == "debug" {
		inner = append(inner, "--load")
	}
	return runInContainer(project, inner, containerOpts{hostNetwork: hostNet}, s)
}

func splitWestGlobal(args []string) (global, rest []string) {
	for i, a := range args {
		if !strings.HasPrefix(a, "-") {
			return args[:i], args[i:]
		}
	}
	return args, nil
}

func exitError(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return &invoke.ExitError{Code: exit.ExitCode()}
	}
	return err
}

// cmdGDBRemote connects container gdb to the host debug server.
func cmdGDBRemote(args []string, s streams) error {
	if !container.Inside() {
		return fmt.Errorf("gdb-remote runs inside the container; use windlock west debug")
	}
	fs := newFlags("gdb-remote", s)
	runner := fs.String("runner", "", "")
	remote := fs.String("remote", "", "")
	buildDir := fs.String("build-dir", "", "")
	load := fs.Bool("load", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *runner == "" || *remote == "" || *buildDir == "" {
		return errUsage
	}
	gdb, gdbArgs, err := flash.GDBArgs(*buildDir, *runner, *remote, *load)
	if err != nil {
		return err
	}
	cmd := exec.Command(gdb, gdbArgs...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.in, s.out, s.errOut
	return exitError(cmd.Run())
}

// cmdProbe handles flash, debug, and attach: build in container (except attach),
// then run west on the host.
func cmdProbe(sub string) func([]string, streams) error {
	return func(args []string, s streams) error {
		if container.Inside() {
			return fmt.Errorf("%s runs on the host, where the probe is", sub)
		}
		name, rest := "", args
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			name, rest = args[0], args[1:]
		}
		ours, passthrough := rest, []string(nil)
		for i, a := range rest {
			if a == "--" {
				ours, passthrough = rest[:i], rest[i+1:]
				break
			}
		}
		fs := newFlags(sub, s)
		noBuild := fs.Bool("no-build", sub == "attach", "do not build the target first")
		var runner string
		fs.StringVar(&runner, "r", "", "west runner, e.g. openocd, jlink, dfu-util")
		fs.StringVar(&runner, "runner", "", "west runner")
		if err := fs.Parse(ours); err != nil || fs.NArg() != 0 || name == "" && len(args) > 0 && args[0] == "" {
			return errUsage
		}
		project, err := os.Getwd()
		if err != nil {
			return err
		}
		cfg, err := lockfile.ReadConfigFile(filepath.Join(project, lockfile.ConfigFilename))
		if err != nil {
			return fmt.Errorf("%w; run windlock init first", err)
		}
		target, err := cfg.TargetNamed(name)
		if err != nil {
			return err
		}
		if !*noBuild {
			if err := runInContainer(project, []string{"build", target.Name}, containerOpts{}, s); err != nil {
				return err
			}
		}
		west := []string{sub, "-d", filepath.Join(project, "build", target.Name)}
		if runner != "" {
			west = append(west, "-r", runner)
		}
		west = append(west, passthrough...)
		if sub == "flash" {
			return runHostWest(project, west, s)
		}
		return runHostDebug(project, west, s)
	}
}
