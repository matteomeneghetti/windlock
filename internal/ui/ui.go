// Package ui formats terminal output with TTY-gated ANSI styling and spinners.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/matteomeneghetti/windlock/internal/tty"
)

// ttyWriter allows tests or wrapper writers to advertise TTY status.
type ttyWriter interface {
	IsTTY() bool
}

// IsTTY reports whether w writes to an interactive terminal.
func IsTTY(w io.Writer) bool {
	if w == nil {
		return false
	}
	if tw, ok := w.(ttyWriter); ok {
		return tw.IsTTY()
	}
	f, ok := w.(*os.File)
	return ok && tty.Is(f)
}

// ColorEnabled reports whether ANSI color codes should be emitted to w.
// Respects NO_COLOR, CLICOLOR_FORCE (on real files), CLICOLOR=0, and TERM=dumb.
func ColorEnabled(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if v := os.Getenv("CLICOLOR_FORCE"); v != "" && v != "0" {
		// Only honor CLICOLOR_FORCE on real files or explicit ttyWriters so
		// unit tests writing to bytes.Buffer stay unaffected by the caller's env.
		if _, ok := w.(*os.File); ok {
			return true
		}
		if _, ok := w.(ttyWriter); ok {
			return true
		}
		return false
	}
	if os.Getenv("CLICOLOR") == "0" || os.Getenv("TERM") == "dumb" {
		return false
	}
	return IsTTY(w)
}

// Interactive reports whether w supports in-place cursor updates (spinners).
func Interactive(w io.Writer) bool {
	if !IsTTY(w) {
		return false
	}
	if os.Getenv("TERM") == "dumb" || os.Getenv("CI") != "" {
		return false
	}
	return true
}

// Style wraps strings with ANSI escape sequences when color is enabled.
type Style struct {
	color bool
}

// For returns a Style configured for w.
func For(w io.Writer) Style { return Style{color: ColorEnabled(w)} }

// Plain returns a Style that emits no ANSI codes.
func Plain() Style { return Style{color: false} }

// Color returns a Style that always emits ANSI codes.
func Color() Style { return Style{color: true} }

// Enabled reports whether ANSI styling is active.
func (s Style) Enabled() bool { return s.color }

func (s Style) wrap(code, text string) string {
	if !s.color || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s Style) Bold(text string) string       { return s.wrap("1", text) }
func (s Style) Dim(text string) string        { return s.wrap("2", text) }
func (s Style) Red(text string) string        { return s.wrap("31", text) }
func (s Style) Green(text string) string      { return s.wrap("32", text) }
func (s Style) Yellow(text string) string     { return s.wrap("33", text) }
func (s Style) Cyan(text string) string       { return s.wrap("36", text) }
func (s Style) BoldRed(text string) string    { return s.wrap("1;31", text) }
func (s Style) BoldGreen(text string) string  { return s.wrap("1;32", text) }
func (s Style) BoldYellow(text string) string { return s.wrap("1;33", text) }
func (s Style) BoldCyan(text string) string   { return s.wrap("1;36", text) }

// Error formats an error line with a red "error:" prefix on color terminals.
func (s Style) Error(msg string) string {
	if !s.color {
		return "windlock: " + msg
	}
	return s.BoldRed("error:") + " " + msg
}

// Warning formats a warning line with a yellow "warning:" prefix on color terminals.
func (s Style) Warning(msg string) string {
	if !s.color {
		return "windlock: warning: " + msg
	}
	return s.BoldYellow("warning:") + " " + msg
}

// DoneLine formats a completed step line ("✓ <label> <duration>").
func (s Style) DoneLine(label string, d time.Duration) string {
	line := s.Green("✓") + " " + label
	if dur := FormatDuration(d); dur != "" {
		line += " " + s.Dim(dur)
	}
	return line
}

// FailLine formats a failed step line ("✗ <label> <duration>").
func (s Style) FailLine(label string, d time.Duration) string {
	line := s.Red("✗") + " " + label
	if dur := FormatDuration(d); dur != "" {
		line += " " + s.Dim(dur)
	}
	return line
}

// InfoLine formats a concise status note ("✓ <msg>").
func (s Style) InfoLine(msg string) string {
	if !s.color {
		return msg
	}
	return s.Green("✓") + " " + msg
}

// FormatDuration formats d for inline step timings; sub-100ms durations return "".
func FormatDuration(d time.Duration) string {
	if d < 100*time.Millisecond {
		return ""
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < 10*time.Second {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	secs := int(d.Round(time.Second).Seconds())
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	return fmt.Sprintf("%dm %02ds", secs/60, secs%60)
}

// PadRight pads visible text with spaces to width, accounting for ANSI escapes.
func PadRight(styled string, visibleLen, width int) string {
	if visibleLen >= width {
		return styled
	}
	return styled + strings.Repeat(" ", width-visibleLen)
}
