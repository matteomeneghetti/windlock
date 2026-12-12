package setup

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/matteomeneghetti/windlock/internal/ui"
	"github.com/matteomeneghetti/windlock/tools"
)

const keepLogs = 10

// Output writes progress to the terminal and child output to <root>/logs (or both if verbose).
type Output struct {
	progress io.Writer
	verbose  bool
	path     string

	mu      sync.Mutex
	file    *os.File
	err     error
	spinner *ui.Spinner
}

// NewOutput writes progress to w and child output to <root>/logs/<command>-<time>-<pid>.log.
func NewOutput(w io.Writer, root, command string, verbose bool) *Output {
	name := fmt.Sprintf("%s-%s-%d.log", command, time.Now().Format("20060102-150405"), os.Getpid())
	return &Output{progress: w, verbose: verbose, path: filepath.Join(root, "logs", name)}
}

// Write is a progress line: shown, and recorded in the log for context.
func (o *Output) Write(p []byte) (int, error) {
	o.mu.Lock()
	f := o.openLocked()
	sp := o.spinner
	o.mu.Unlock()

	if f != nil {
		_, _ = f.Write(p)
	}
	if sp != nil {
		var n int
		var err error
		sp.Suspend(func() {
			n, err = o.progress.Write(p)
		})
		return n, err
	}
	return o.progress.Write(p)
}

func (o *Output) logLine(line string) {
	o.mu.Lock()
	f := o.openLocked()
	o.mu.Unlock()
	if f != nil {
		_, _ = io.WriteString(f, line+"\n")
	}
}

func (o *Output) child() io.Writer {
	o.mu.Lock()
	f := o.openLocked()
	o.mu.Unlock()
	switch {
	case o.verbose && f != nil:
		return io.MultiWriter(o.progress, f)
	case o.verbose || f == nil:
		// Without a log file, hiding the output would lose it.
		return o.progress
	default:
		return f
	}
}

func (o *Output) openLocked() *os.File {
	if o.file != nil || o.err != nil {
		return o.file
	}
	if o.err = os.MkdirAll(filepath.Dir(o.path), 0o755); o.err != nil {
		return nil
	}
	o.file, o.err = os.Create(o.path)
	return o.file
}

// Close closes the log file and keeps only the newest logs.
func (o *Output) Close() error {
	o.mu.Lock()
	f := o.file
	o.file = nil
	sp := o.spinner
	o.spinner = nil
	o.mu.Unlock()

	if sp != nil {
		sp.Clear()
	}
	if f == nil {
		return nil
	}
	err := f.Close()
	pruneLogs(filepath.Dir(o.path), keepLogs)
	return err
}

func (o *Output) failure(name string, err error, text string) error {
	o.mu.Lock()
	hasFile := o.file != nil
	o.mu.Unlock()
	if o.verbose || !hasFile {
		return fmt.Errorf("%s: %w", name, err)
	}
	return fmt.Errorf("%s: %w\n%s\nfull output: %s", name, err, lastLines(text, 20), o.path)
}

// childLog returns the writer for verbose internal logs (log file in quiet mode,
// terminal+log in verbose mode, or log itself when it is not an Output).
func childLog(log io.Writer) io.Writer {
	if o, ok := log.(*Output); ok {
		return o.child()
	}
	return log
}

// logStyle returns the Style for terminal progress written through log.
func logStyle(log io.Writer) ui.Style {
	if o, ok := log.(*Output); ok {
		return ui.For(o.progress)
	}
	return ui.For(log)
}

// statusNote prints a concise completed note, styled with a checkmark on color terminals.
func statusNote(log io.Writer, msg string) {
	if o, ok := log.(*Output); ok {
		o.logLine(msg)
		st := ui.For(o.progress)
		line := st.InfoLine(msg) + "\n"
		o.mu.Lock()
		sp := o.spinner
		o.mu.Unlock()
		if sp != nil {
			sp.Suspend(func() { _, _ = io.WriteString(o.progress, line) })
			return
		}
		_, _ = io.WriteString(o.progress, line)
		return
	}
	st := ui.For(log)
	_, _ = io.WriteString(log, st.InfoLine(msg)+"\n")
}

// runStep executes fn while displaying a spinner on interactive quiet terminals,
// or a plain progress header in verbose/non-interactive mode.
func runStep(log io.Writer, label string, fn func(update func(string)) (doneLabel string, err error)) error {
	o, isOut := log.(*Output)
	if isOut && !o.verbose && ui.Interactive(o.progress) {
		o.logLine(label)
		sp := ui.StartSpinner(o.progress, label)
		o.mu.Lock()
		o.spinner = sp
		o.mu.Unlock()

		doneLabel, err := fn(sp.Update)

		o.mu.Lock()
		if o.spinner == sp {
			o.spinner = nil
		}
		o.mu.Unlock()

		if err != nil {
			sp.Fail(label)
			return err
		}
		if doneLabel == "" {
			doneLabel = label
		}
		sp.Done(doneLabel)
		return nil
	}

	if isOut {
		o.logLine(label)
		st := ui.For(o.progress)
		if st.Enabled() {
			_, _ = fmt.Fprintf(o.progress, "%s %s\n", st.Cyan("▸"), st.Bold(label))
		} else {
			_, _ = fmt.Fprintf(o.progress, "%s\n", label)
		}
	} else {
		_, _ = fmt.Fprintf(log, "%s\n", label)
	}
	_, err := fn(func(string) {})
	return err
}

func runSimpleStep(log io.Writer, label, doneLabel string, fn func() error) error {
	return runStep(log, label, func(func(string)) (string, error) {
		return doneLabel, fn()
	})
}

// installBuildTools runs tools.Install inside a single clean step, routing
// per-tool chatter to the log file while updating the spinner with each tool.
func installBuildTools(set tools.Set, log io.Writer) (string, error) {
	var bin string
	err := runStep(log, "installing build tools", func(update func(string)) (string, error) {
		var installed []string
		obs := &toolProgressWriter{
			dst: childLog(log),
			onLine: func(line string) {
				if name, ok := strings.CutSuffix(line, ": checking cache"); ok {
					update("installing build tools (" + name + ")")
				} else if name, ok := strings.CutSuffix(line, ": installing"); ok {
					installed = append(installed, name)
					update("installing build tools (" + name + ")")
				}
			},
		}
		var err error
		bin, err = tools.Install(set, obs)
		obs.flush()
		if err != nil {
			return "", err
		}
		if len(installed) > 0 {
			return "installed build tools (" + strings.Join(installed, ", ") + ")", nil
		}
		return "build tools ready", nil
	})
	return bin, err
}

// toolProgressWriter forwards writes to dst while scanning complete lines.
type toolProgressWriter struct {
	dst    io.Writer
	buf    bytes.Buffer
	onLine func(string)
}

func (w *toolProgressWriter) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	w.buf.Write(p[:n])
	for {
		b := w.buf.Bytes()
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			break
		}
		line := strings.TrimSpace(string(b[:i]))
		w.buf.Next(i + 1)
		if line != "" {
			w.onLine(line)
		}
	}
	return n, err
}

func (w *toolProgressWriter) flush() {
	if line := strings.TrimSpace(w.buf.String()); line != "" {
		w.onLine(line)
	}
	w.buf.Reset()
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func pruneLogs(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var logs []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".log") {
			logs = append(logs, e.Name())
		}
	}
	// Sort by embedded timestamp rather than command name.
	sort.Slice(logs, func(i, j int) bool { return stamp(logs[i]) < stamp(logs[j]) })
	for len(logs) > keep {
		_ = os.Remove(filepath.Join(dir, logs[0]))
		logs = logs[1:]
	}
}

var stampRE = regexp.MustCompile(`\d{8}-\d{6}`)

func stamp(name string) string {
	return stampRE.FindString(name)
}
