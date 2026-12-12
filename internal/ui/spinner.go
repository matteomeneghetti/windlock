package ui

import (
	"fmt"
	"io"
	"sync"
	"time"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const (
	spinnerInterval   = 80 * time.Millisecond
	spinnerElapsedMin = 2 * time.Second
)

// Spinner renders a single-line animated status indicator on interactive
// terminals. On non-interactive writers it is a no-op until stopped.
type Spinner struct {
	w       io.Writer
	style   Style
	active  bool
	mu      sync.Mutex
	msg     string
	started time.Time
	delay   time.Duration
	drawn   bool
	frame   int
	stopped bool
	stopCh  chan struct{}
	doneCh  chan struct{}
}

// StartSpinner begins spinning on w if w is interactive. Callers must call
// Done, Fail, or Clear to stop the goroutine and finalize the line.
func StartSpinner(w io.Writer, msg string) *Spinner {
	return StartSpinnerDelayed(w, msg, 0)
}

// StartSpinnerDelayed starts a spinner that waits delay before drawing its
// first frame, avoiding flicker on fast operations.
func StartSpinnerDelayed(w io.Writer, msg string, delay time.Duration) *Spinner {
	sp := &Spinner{
		w:       w,
		style:   For(w),
		active:  Interactive(w),
		msg:     msg,
		started: time.Now(),
		delay:   delay,
	}
	if !sp.active {
		return sp
	}
	sp.stopCh = make(chan struct{})
	sp.doneCh = make(chan struct{})
	if delay <= 0 {
		sp.drawLocked()
	}
	go sp.loop()
	return sp
}

// Active reports whether the spinner is animating on an interactive terminal.
func (s *Spinner) Active() bool { return s.active }

// Update changes the displayed message while the spinner runs.
func (s *Spinner) Update(msg string) {
	if !s.active {
		return
	}
	s.mu.Lock()
	s.msg = msg
	if !s.stopped && s.drawn {
		s.drawLocked()
	}
	s.mu.Unlock()
}

// Suspend clears the current spinner line so fn can write cleanly to w,
// then redraws the spinner on the next line.
func (s *Spinner) Suspend(fn func()) {
	if !s.active {
		fn()
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	wasDrawn := s.drawn
	if !s.stopped && wasDrawn {
		_, _ = io.WriteString(s.w, "\r\x1b[2K")
	}
	fn()
	if !s.stopped && wasDrawn {
		s.drawLocked()
	}
}

// Done stops the spinner and prints a completed summary line. If summary is
// empty, the current spinner message is used.
func (s *Spinner) Done(summary string) {
	s.finish(summary, true)
}

// Fail stops the spinner and prints a failed summary line. If summary is
// empty, the current spinner message is used.
func (s *Spinner) Fail(summary string) {
	s.finish(summary, false)
}

// Clear stops the spinner and erases its line without printing a summary.
func (s *Spinner) Clear() {
	if !s.stop() || !s.active {
		return
	}
	s.mu.Lock()
	if s.drawn {
		_, _ = io.WriteString(s.w, "\r\x1b[2K")
	}
	s.mu.Unlock()
}

func (s *Spinner) finish(summary string, ok bool) {
	if !s.stop() || !s.active {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if summary == "" {
		summary = s.msg
	}
	d := time.Since(s.started)
	var line string
	if ok {
		line = s.style.DoneLine(summary, d)
	} else {
		line = s.style.FailLine(summary, d)
	}
	if s.drawn {
		_, _ = fmt.Fprintf(s.w, "\r\x1b[2K%s\n", line)
	} else {
		_, _ = fmt.Fprintf(s.w, "%s\n", line)
	}
}

func (s *Spinner) stop() bool {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return false
	}
	s.stopped = true
	active := s.active
	if active {
		close(s.stopCh)
	}
	s.mu.Unlock()
	if active {
		<-s.doneCh
	}
	return true
}

func (s *Spinner) loop() {
	defer close(s.doneCh)
	if s.delay > 0 {
		timer := time.NewTimer(s.delay)
		select {
		case <-s.stopCh:
			timer.Stop()
			return
		case <-timer.C:
		}
		s.mu.Lock()
		if !s.stopped {
			s.drawLocked()
		}
		s.mu.Unlock()
	}
	t := time.NewTicker(spinnerInterval)
	defer t.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-t.C:
			s.mu.Lock()
			if !s.stopped {
				s.frame = (s.frame + 1) % len(spinnerFrames)
				s.drawLocked()
			}
			s.mu.Unlock()
		}
	}
}

func (s *Spinner) drawLocked() {
	s.drawn = true
	glyph := s.style.Cyan(spinnerFrames[s.frame])
	line := glyph + " " + s.msg
	if elapsed := time.Since(s.started); elapsed >= spinnerElapsedMin {
		if dur := FormatDuration(elapsed); dur != "" {
			line += " " + s.style.Dim(dur)
		}
	}
	_, _ = io.WriteString(s.w, "\r\x1b[2K"+line)
}
