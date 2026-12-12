package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// script writes an executable shell script and returns its path.
func script(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "child")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOutputQuietKeepsChildOutputInTheLog(t *testing.T) {
	root := t.TempDir()
	var term bytes.Buffer
	o := NewOutput(&term, root, "sync", false)
	fmt.Fprintf(o, "app: west update\n")
	if err := runStreaming(o, "", nil, script(t, "echo cloning module; echo more\n")); err != nil {
		t.Fatal(err)
	}
	if err := o.Close(); err != nil {
		t.Fatal(err)
	}
	if term.String() != "app: west update\n" {
		t.Fatalf("terminal %q", term.String())
	}
	logs, _ := filepath.Glob(filepath.Join(root, "logs", "sync-*.log"))
	if len(logs) != 1 {
		t.Fatalf("logs %v", logs)
	}
	raw, _ := os.ReadFile(logs[0])
	for _, want := range []string{"app: west update\n", "$ ", "cloning module\nmore\n"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("log lacks %q:\n%s", want, raw)
		}
	}
}

func TestOutputQuietFailureShowsTailAndPath(t *testing.T) {
	root := t.TempDir()
	var term bytes.Buffer
	o := NewOutput(&term, root, "init", false)
	body := ""
	for i := 1; i <= 30; i++ {
		body += fmt.Sprintf("echo line%d\n", i)
	}
	err := runStreaming(o, "", nil, script(t, body+"exit 2\n"))
	_ = o.Close()
	if err == nil {
		t.Fatal("failure not reported")
	}
	msg := err.Error()
	if !strings.Contains(msg, "line30") || !strings.Contains(msg, "line11") || strings.Contains(msg, "line10\n") {
		t.Fatalf("want the last 20 lines:\n%s", msg)
	}
	if !strings.Contains(msg, "full output: "+filepath.Join(root, "logs", "init-")) {
		t.Fatalf("no log path:\n%s", msg)
	}
	if term.Len() != 0 {
		t.Fatalf("child output reached the terminal: %q", term.String())
	}
}

func TestOutputVerboseStreams(t *testing.T) {
	root := t.TempDir()
	var term bytes.Buffer
	o := NewOutput(&term, root, "sync", true)
	err := runStreaming(o, "", nil, script(t, "echo visible; exit 1\n"))
	_ = o.Close()
	if !strings.Contains(term.String(), "visible") {
		t.Fatalf("verbose hid the output: %q", term.String())
	}
	if err == nil || strings.Contains(err.Error(), "full output") {
		t.Fatalf("verbose err %v", err)
	}
}

func TestPruneLogsKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	// Older stamps on one command, newer on another: pruning goes by time.
	for i := 0; i < 12; i++ {
		cmd := "sync"
		if i%2 == 1 {
			cmd = "target-add"
		}
		name := fmt.Sprintf("%s-20261026-1200%02d-%d.log", cmd, i, 4000+i)
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pruneLogs(dir, 10)
	entries, _ := os.ReadDir(dir)
	if len(entries) != 10 {
		t.Fatalf("%d logs left", len(entries))
	}
	for _, gone := range []string{"sync-20261026-120000-4000.log", "target-add-20261026-120001-4001.log"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Fatalf("%s kept", gone)
		}
	}
}

func TestRunCaptureConcurrentStdoutStderr(t *testing.T) {
	// Exercises concurrent stdout/stderr writes under -race.
	body := "(i=0; while [ $i -lt 50 ]; do echo out$i; i=$((i+1)); done) &\n" +
		"(i=0; while [ $i -lt 50 ]; do echo err$i >&2; i=$((i+1)); done) &\nwait\n"
	var log bytes.Buffer
	out, err := runCapture(&log, "", nil, script(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "out49") || !strings.Contains(out, "err49") {
		t.Fatalf("missing output: %q", out)
	}
}

func TestRunStdoutSeparatesStderr(t *testing.T) {
	out, err := runStdout(&bytes.Buffer{}, "", nil, script(t, "echo warning >&2\necho payload\n"))
	if err != nil {
		t.Fatal(err)
	}
	if out != "payload\n" {
		t.Fatalf("stdout %q, want %q", out, "payload\n")
	}
	_, err = runStdout(io.Discard, "", nil, script(t, "echo boom >&2\nexit 3\n"))
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("stderr lost on failure: %v", err)
	}
}

func TestOutputCloseIdempotent(t *testing.T) {
	o := NewOutput(&bytes.Buffer{}, t.TempDir(), "sync", false)
	fmt.Fprintf(o, "hi\n")
	if err := o.Close(); err != nil {
		t.Fatal(err)
	}
	if err := o.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

type fakeTTY struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (f *fakeTTY) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.buf.Write(p)
}

func (f *fakeTTY) String() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.buf.String()
}

func (f *fakeTTY) IsTTY() bool { return true }

func TestRunStepInteractiveAndVerbose(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CI", "")

	root := t.TempDir()
	ttyOut := &fakeTTY{}
	o := NewOutput(ttyOut, root, "init", false)
	defer o.Close()

	err := runStep(o, "installing build tools", func(update func(string)) (string, error) {
		update("installing build tools (cmake)")
		return "installed build tools (cmake)", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := ttyOut.String()
	for _, want := range []string{"installing build tools", "(cmake)", "✓", "installed build tools (cmake)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("interactive step output lacks %q:\n%q", want, got)
		}
	}

	failErr := runSimpleStep(o, "failing step", "done", func() error { return errors.New("boom") })
	if failErr == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(ttyOut.String(), "✗") {
		t.Fatalf("failed step lacks ✗:\n%q", ttyOut.String())
	}

	// Verbose mode should never emit spinner cursor control sequences.
	vTTY := &fakeTTY{}
	vo := NewOutput(vTTY, t.TempDir(), "init", true)
	defer vo.Close()
	if err := runSimpleStep(vo, "updating modules", "updated modules", func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(vTTY.String(), "\x1b[2K") {
		t.Fatalf("verbose mode emitted spinner clear sequence: %q", vTTY.String())
	}
}

func TestToolProgressWriterUpdatesLines(t *testing.T) {
	var dst bytes.Buffer
	var lines []string
	w := &toolProgressWriter{
		dst:    &dst,
		onLine: func(line string) { lines = append(lines, line) },
	}
	_, _ = w.Write([]byte("cmake: checking "))
	_, _ = w.Write([]byte("cache\ncmake: installing\n"))
	w.flush()
	if dst.String() != "cmake: checking cache\ncmake: installing\n" {
		t.Fatalf("dst = %q", dst.String())
	}
	if len(lines) != 2 || lines[0] != "cmake: checking cache" || lines[1] != "cmake: installing" {
		t.Fatalf("lines = %q", lines)
	}
}
