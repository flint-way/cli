package cli

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

type cliSpinner struct {
	out     io.Writer
	printMu *sync.Mutex
	enabled bool

	mu      sync.Mutex
	running bool
	label   string
	stopCh  chan struct{}
	doneCh  chan struct{}
}

func newCLISpinner(out io.Writer, printMu *sync.Mutex, enabled bool) *cliSpinner {
	return &cliSpinner{
		out:     out,
		printMu: printMu,
		enabled: enabled,
	}
}

func isTTYWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func (s *cliSpinner) Start(label string) {
	if s == nil || !s.enabled {
		return
	}
	s.mu.Lock()
	if s.running {
		s.label = label
		s.mu.Unlock()
		return
	}
	s.running = true
	s.label = label
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	s.stopCh = stopCh
	s.doneCh = doneCh
	s.mu.Unlock()

	go func() {
		defer close(doneCh)
		ticker := time.NewTicker(80 * time.Millisecond)
		defer ticker.Stop()
		idx := 0
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				s.mu.Lock()
				lbl := s.label
				s.mu.Unlock()
				frame := spinnerFrames[idx%len(spinnerFrames)]
				idx++
				if s.printMu.TryLock() {
					select {
					case <-stopCh:
						s.printMu.Unlock()
						return
					default:
						fmt.Fprintf(s.out, "\r\x1b[2K\x1b[90m%s %s\x1b[0m", frame, lbl)
					}
					s.printMu.Unlock()
				}
			}
		}
	}()
}

func (s *cliSpinner) Update(label string) {
	if s == nil || !s.enabled {
		return
	}
	s.mu.Lock()
	s.label = label
	s.mu.Unlock()
}

// StopAndClearLocked 停止动画并擦除当前行。调用方必须已持有 printMu。
func (s *cliSpinner) StopAndClearLocked() {
	if s == nil || !s.enabled {
		return
	}
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	stopCh := s.stopCh
	doneCh := s.doneCh
	s.running = false
	s.stopCh = nil
	s.doneCh = nil
	s.mu.Unlock()

	close(stopCh)
	<-doneCh
	fmt.Fprint(s.out, "\r\x1b[2K")
}
