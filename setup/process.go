package setup

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/matteomeneghetti/windlock/internal/envvar"
)

func childEnv(hostBin, venv, root, tmp string) []string {
	path := hostBin
	if venv != "" {
		path = filepath.Join(venv, "bin") + string(os.PathListSeparator) + hostBin
	}
	if cur := os.Getenv("PATH"); cur != "" {
		path += string(os.PathListSeparator) + cur
	}
	env := Isolate(os.Environ(), root)
	env = envvar.Set(env, "PATH", path)
	env = envvar.Set(env, "GIT_TERMINAL_PROMPT", "0")
	// west sdk runs CMake, whose FindZephyr-sdk.cmake (v4.4.1) aborts when
	// ZEPHYR_TOOLCHAIN_VARIANT is unset: it tests the variable unquoted.
	env = envvar.Set(env, "ZEPHYR_TOOLCHAIN_VARIANT", "zephyr")
	env = envvar.Unset(env, "ZEPHYR_SDK_INSTALL_DIR")
	if venv != "" {
		env = envvar.Set(env, "VIRTUAL_ENV", venv)
		base := filepath.Join(filepath.Dir(venv), "zephyr")
		if info, err := os.Stat(base); err == nil && info.IsDir() {
			env = envvar.Set(env, "ZEPHYR_BASE", base)
		} else {
			env = envvar.Unset(env, "ZEPHYR_BASE")
		}
	} else {
		env = envvar.Unset(env, "VIRTUAL_ENV")
		env = envvar.Unset(env, "ZEPHYR_BASE")
	}
	if tmp != "" {
		env = envvar.Set(env, "TMPDIR", tmp)
	}
	return env
}

func runStreaming(log io.Writer, dir string, env []string, name string, args ...string) error {
	_, err := runCapture(log, dir, env, name, args...)
	return err
}

func runCapture(log io.Writer, dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if env != nil {
		cmd.Env = env
	}
	out, o, logged := childWriter(log, name, args)
	var buf bytes.Buffer
	// Single shared writer so os/exec uses one pipe and avoids concurrent writes to buf.
	w := io.MultiWriter(out, &buf)
	cmd.Stdout = w
	cmd.Stderr = w
	if err := cmd.Run(); err != nil {
		return buf.String(), commandError(name, err, buf.String(), o, logged)
	}
	return buf.String(), nil
}

// runStdout captures stdout separately from stderr so warnings cannot corrupt parsed output.
func runStdout(log io.Writer, dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if env != nil {
		cmd.Env = env
	}
	out, o, logged := childWriter(log, name, args)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.MultiWriter(out, &stderr)
	if err := cmd.Run(); err != nil {
		diag := stderr.String()
		if strings.TrimSpace(diag) == "" {
			diag = stdout.String()
		}
		return stdout.String(), commandError(name, err, diag, o, logged)
	}
	return stdout.String(), nil
}

func childWriter(log io.Writer, name string, args []string) (io.Writer, *Output, bool) {
	o, logged := log.(*Output)
	if !logged {
		return log, nil, false
	}
	out := o.child()
	if o.file != nil {
		fmt.Fprintf(o.file, "$ %s %s\n", name, strings.Join(args, " "))
	}
	return out, o, true
}

func commandError(name string, err error, diag string, o *Output, logged bool) error {
	if logged {
		return o.failure(name, err, diag)
	}
	if msg := strings.TrimSpace(diag); msg != "" {
		return fmt.Errorf("%s: %w\n%s", name, err, msg)
	}
	return fmt.Errorf("%s: %w", name, err)
}
