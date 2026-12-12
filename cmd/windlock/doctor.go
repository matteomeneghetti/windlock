package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/matteomeneghetti/windlock/container"
	"github.com/matteomeneghetti/windlock/doctor"
	"github.com/matteomeneghetti/windlock/internal/ui"
	"github.com/matteomeneghetti/windlock/invoke"
	"github.com/matteomeneghetti/windlock/tools"
)

func cmdDoctor(args []string, s streams) error {
	if len(args) != 0 {
		return errUsage
	}
	if container.Inside() {
		return fmt.Errorf("doctor runs on the host")
	}
	project, err := os.Getwd()
	if err != nil {
		return err
	}
	root, err := tools.Root()
	if err != nil {
		return err
	}
	sp := ui.StartSpinnerDelayed(s.errOut, "checking environment", 150*time.Millisecond)
	results := doctor.Run(doctor.Default(project, root))
	sp.Clear()

	writeDoctor(s.out, results)
	if doctor.Failed(results) {
		return &invoke.ExitError{Code: 1}
	}
	return nil
}

func writeDoctor(w io.Writer, results []doctor.Result) {
	if !ui.IsTTY(w) && !ui.ColorEnabled(w) {
		for _, r := range results {
			line := fmt.Sprintf("%-5s %-9s %s", r.Status, r.Name, r.Detail)
			if r.Fix != "" {
				line += "; " + r.Fix
			}
			fmt.Fprintln(w, line)
		}
		return
	}

	st := ui.For(w)
	nameW := 9
	var warns, fails int
	for _, r := range results {
		nameW = max(nameW, len(r.Name))
		switch r.Status {
		case doctor.Warn:
			warns++
		case doctor.Fail:
			fails++
		}
	}
	indent := strings.Repeat(" ", 2+nameW+2)
	for _, r := range results {
		var icon, name, detail string
		switch r.Status {
		case doctor.OK:
			icon = st.Green("✓")
			name = st.Bold(r.Name)
			detail = r.Detail
		case doctor.Warn:
			icon = st.BoldYellow("!")
			name = st.Bold(r.Name)
			detail = r.Detail
		case doctor.Fail:
			icon = st.BoldRed("✗")
			name = st.Bold(r.Name)
			detail = r.Detail
		default:
			icon = st.Dim("-")
			name = st.Dim(r.Name)
			detail = st.Dim(r.Detail)
		}
		fmt.Fprintf(w, "%s %s  %s\n", icon, ui.PadRight(name, len(r.Name), nameW), detail)
		if r.Fix != "" {
			fmt.Fprintf(w, "%s%s %s\n", indent, st.Dim("→"), r.Fix)
		}
	}

	fmt.Fprintln(w)
	switch {
	case fails > 0:
		msg := plural(fails, "issue") + " found"
		if warns > 0 {
			msg += ", " + plural(warns, "warning")
		}
		fmt.Fprintln(w, st.BoldRed(msg))
	case warns > 0:
		fmt.Fprintln(w, st.BoldYellow("ready with "+plural(warns, "warning")))
	default:
		fmt.Fprintln(w, st.Green("✓ all checks passed"))
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
