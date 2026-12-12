package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/matteomeneghetti/windlock/container"
	"github.com/matteomeneghetti/windlock/editor"
	"github.com/matteomeneghetti/windlock/internal/tty"
	"github.com/matteomeneghetti/windlock/internal/ui"
	"github.com/matteomeneghetti/windlock/invoke"
)

func cmdDev(args []string, s streams) error {
	if len(args) == 0 {
		return errUsage
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "setup":
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			return errUsage
		}
		name, flags := rest[0], rest[1:]
		target, extra, err := targetFlag(flags)
		if err != nil || len(extra) != 0 {
			return errUsage
		}
		return s.inHost(func(wd string) error { return devSetup(wd, name, target, s) })
	case "clangd":
		target, extra, err := targetFlag(rest)
		if err != nil {
			return err
		}
		if !container.Inside() && tty.Is(os.Stdin) {
			return errors.New("dev clangd is started by your editor, not typed; run windlock dev setup vscode (or zed) to configure it")
		}
		return s.inProject(func(wd string) error { return invoke.Clangd(wd, target, extra, s.child()) })
	default:
		return fmt.Errorf("unknown dev command %q; use setup", sub)
	}
}

func targetFlag(args []string) (target string, rest []string, err error) {
	if len(args) == 0 {
		return "", args, nil
	}
	switch a := args[0]; {
	case a == "--target":
		if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
			return "", nil, errUsage
		}
		return args[1], args[2:], nil
	case strings.HasPrefix(a, "--target="):
		if a == "--target=" {
			return "", nil, errUsage
		}
		return strings.TrimPrefix(a, "--target="), args[1:], nil
	}
	return "", args, nil
}

func (s streams) inHost(fn func(wd string) error) error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	return fn(wd)
}

func devSetup(wd, name, target string, s streams) error {
	command, portable := editorCommand()
	args := []string{"dev", "clangd"}
	if target != "" {
		args = append(args, "--target", target)
	}
	res, err := editor.Setup(wd, name, command, args)
	if err != nil {
		return err
	}
	st := ui.For(s.errOut)
	if res.Changed {
		fmt.Fprintln(s.errOut, st.InfoLine(fmt.Sprintf("wrote %s: clangd now runs through windlock dev clangd", res.Path)))
	} else {
		fmt.Fprintln(s.errOut, st.InfoLine(fmt.Sprintf("%s is already set up", res.Path)))
	}
	if !portable {
		fmt.Fprintln(s.errOut, st.Warning(fmt.Sprintf("windlock is not on PATH, so %s names %s; it only works on this machine", res.Path, command)))
	}
	fmt.Fprintln(s.errOut, st.Dim("Run windlock build first, so clangd has compile commands, and restart clangd after windlock sync."))
	return nil
}

// editorCommand returns "windlock" if PATH resolves to this binary, else its path.
func editorCommand() (command string, portable bool) {
	self, err := os.Executable()
	if err != nil {
		return "windlock", true
	}
	if found, err := exec.LookPath("windlock"); err == nil && samePath(found, self) {
		return "windlock", true
	}
	return self, false
}

func samePath(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}
