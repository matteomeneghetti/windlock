package ui

import (
	"bytes"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeTTY struct {
	mu  sync.Mutex
	buf bytes.Buffer
	tty bool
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

func (f *fakeTTY) IsTTY() bool { return f.tty }

func TestColorEnabled(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	t.Setenv("TERM", "xterm-256color")

	if ColorEnabled(&bytes.Buffer{}) {
		t.Fatal("bytes.Buffer should not enable color")
	}
	if !ColorEnabled(&fakeTTY{tty: true}) {
		t.Fatal("tty writer should enable color")
	}
	if ColorEnabled(&fakeTTY{tty: false}) {
		t.Fatal("non-tty writer should not enable color")
	}

	t.Setenv("NO_COLOR", "1")
	if ColorEnabled(&fakeTTY{tty: true}) {
		t.Fatal("NO_COLOR should disable color")
	}
	t.Setenv("NO_COLOR", "")

	t.Setenv("TERM", "dumb")
	if ColorEnabled(&fakeTTY{tty: true}) {
		t.Fatal("TERM=dumb should disable color")
	}
	t.Setenv("TERM", "xterm-256color")

	t.Setenv("CLICOLOR", "0")
	if ColorEnabled(&fakeTTY{tty: true}) {
		t.Fatal("CLICOLOR=0 should disable color")
	}
	t.Setenv("CLICOLOR", "")

	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("TERM", "dumb")
	if ColorEnabled(&bytes.Buffer{}) {
		t.Fatal("CLICOLOR_FORCE should not affect plain bytes.Buffer")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if !ColorEnabled(w) {
		t.Fatal("CLICOLOR_FORCE should enable color on os.File pipe even under TERM=dumb")
	}
	if Interactive(w) {
		t.Fatal("pipe should never be interactive")
	}
	t.Setenv("NO_COLOR", "1")
	if ColorEnabled(w) {
		t.Fatal("NO_COLOR should take precedence over CLICOLOR_FORCE")
	}
}

func TestInteractiveRespectsCIAndDumbTerm(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CI", "")
	if !Interactive(&fakeTTY{tty: true}) {
		t.Fatal("expected interactive")
	}
	t.Setenv("CI", "true")
	if Interactive(&fakeTTY{tty: true}) {
		t.Fatal("CI should disable interactive spinners")
	}
	t.Setenv("CI", "")
	t.Setenv("TERM", "dumb")
	if Interactive(&fakeTTY{tty: true}) {
		t.Fatal("TERM=dumb should disable interactive spinners")
	}
}

func TestStylePlainVsColor(t *testing.T) {
	plain := Plain()
	if got := plain.Bold("hi"); got != "hi" {
		t.Fatalf("plain bold = %q", got)
	}
	if got := plain.Error("boom"); got != "windlock: boom" {
		t.Fatalf("plain error = %q", got)
	}
	if got := plain.Warning("careful"); got != "windlock: warning: careful" {
		t.Fatalf("plain warning = %q", got)
	}

	col := Color()
	if got := col.Error("boom"); !strings.Contains(got, "\x1b[1;31merror:\x1b[0m boom") {
		t.Fatalf("color error = %q", got)
	}
	if got := col.Warning("careful"); !strings.Contains(got, "\x1b[1;33mwarning:\x1b[0m careful") {
		t.Fatalf("color warning = %q", got)
	}
	if got := col.DoneLine("synced", 1500*time.Millisecond); !strings.Contains(got, "✓") || !strings.Contains(got, "1.5s") {
		t.Fatalf("done line = %q", got)
	}
	if got := col.FailLine("synced", 20*time.Second); !strings.Contains(got, "✗") || !strings.Contains(got, "20s") {
		t.Fatalf("fail line = %q", got)
	}
}

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{50 * time.Millisecond, ""},
		{250 * time.Millisecond, "250ms"},
		{1500 * time.Millisecond, "1.5s"},
		{12 * time.Second, "12s"},
		{75 * time.Second, "1m 15s"},
	}
	for _, c := range cases {
		if got := FormatDuration(c.d); got != c.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestSpinnerInteractiveAndIdempotent(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CI", "")

	out := &fakeTTY{tty: true}
	sp := StartSpinner(out, "working")
	if !sp.Active() {
		t.Fatal("expected active spinner")
	}
	time.Sleep(100 * time.Millisecond)
	sp.Update("still working")
	sp.Suspend(func() {
		_, _ = out.Write([]byte("note\n"))
	})
	sp.Done("finished")
	sp.Done("ignored")
	sp.Clear()

	got := out.String()
	for _, want := range []string{"working", "still working", "note\n", "✓", "finished"} {
		if !strings.Contains(got, want) {
			t.Fatalf("spinner output lacks %q:\n%q", want, got)
		}
	}
	if strings.Contains(got, "ignored") {
		t.Fatalf("second Done should be ignored:\n%q", got)
	}

	failOut := &fakeTTY{tty: true}
	fsp := StartSpinner(failOut, "breaking")
	fsp.Fail("")
	if !strings.Contains(failOut.String(), "✗") || !strings.Contains(failOut.String(), "breaking") {
		t.Fatalf("fail output = %q", failOut.String())
	}

	clearOut := &fakeTTY{tty: true}
	csp := StartSpinner(clearOut, "transient")
	csp.Clear()
	if strings.Contains(clearOut.String(), "\n") {
		t.Fatalf("clear should not print newline: %q", clearOut.String())
	}
}

func TestSpinnerDelayedSkipsFastOps(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CI", "")

	fast := &fakeTTY{tty: true}
	sp := StartSpinnerDelayed(fast, "quick", 200*time.Millisecond)
	sp.Clear()
	if fast.String() != "" {
		t.Fatalf("delayed spinner drew before delay: %q", fast.String())
	}

	slow := &fakeTTY{tty: true}
	sp2 := StartSpinnerDelayed(slow, "slow", 20*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	sp2.Done("completed")
	got := slow.String()
	if !strings.Contains(got, "slow") || !strings.Contains(got, "✓") || !strings.Contains(got, "completed") {
		t.Fatalf("delayed spinner output = %q", got)
	}
}

func TestPadRight(t *testing.T) {
	styled := Color().Cyan("app")
	got := PadRight(styled, len("app"), 6)
	if got != styled+"   " {
		t.Fatalf("PadRight = %q", got)
	}
	if got := PadRight(styled, 6, 3); got != styled {
		t.Fatalf("PadRight wider than width = %q", got)
	}
}

func TestSpinnerNonInteractiveIsNoop(t *testing.T) {
	var buf bytes.Buffer
	sp := StartSpinner(&buf, "working")
	if sp.Active() {
		t.Fatal("non-tty spinner should not be active")
	}
	sp.Update("more")
	sp.Done("done")
	if buf.Len() != 0 {
		t.Fatalf("non-tty spinner wrote %q", buf.String())
	}
}
