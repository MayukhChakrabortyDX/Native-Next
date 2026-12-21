// Package progress provides a lightweight, non-blocking, fixed-memory
// producer-consumer terminal spinner reporter.
//
// Producers (compiler stages) update at most MaxSlots (5) active entries in O(1)
// without performing any terminal I/O or blocking on slow console writes.
// A dedicated consumer goroutine renders snapshots in place using ANSI escape
// codes when writing to an interactive terminal, and clears them on Stop().
package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// MaxSlots is the hard upper bound on simultaneously tracked/displayed spinners.
const MaxSlots = 5

var spinnerFrames = [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

type slot struct {
	stage   string
	label   string
	active  bool
	updated uint64
}

// Reporter receives non-blocking progress updates and renders up to MaxSlots
// active spinners on a background goroutine.
type Reporter struct {
	out     io.Writer
	tty     bool
	mu      sync.Mutex
	slots   [MaxSlots]slot
	seq     uint64
	notify  chan struct{}
	stopCh  chan struct{}
	doneCh  chan struct{}
	stopped bool
	drawn   int // number of lines currently rendered on screen
}

// New creates and starts a background spinner Reporter writing to out.
// When out is not an interactive terminal, the consumer stays quiet so piped
// output and tests are never polluted with ANSI escape sequences.
func New(out io.Writer) *Reporter {
	if out == nil {
		out = io.Discard
	}
	r := &Reporter{
		out:    out,
		tty:    isTerminal(out),
		notify: make(chan struct{}, 1),
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	go r.run()
	return r
}

// Start marks (stage, label) as active in one of the fixed MaxSlots slots.
// If all slots are occupied, the oldest slot is overwritten in place (O(1) memory).
// Never blocks on console I/O.
func (r *Reporter) Start(stage, label string) {
	if r == nil {
		return
	}
	r.update(stage, label, true)
}

// Done marks (stage, label) inactive and frees its slot.
// Never blocks on console I/O.
func (r *Reporter) Done(stage, label string) {
	if r == nil {
		return
	}
	r.update(stage, label, false)
}

// Report is a convenience adapter matching func(stage, label string, done bool).
func (r *Reporter) Report(stage, label string, done bool) {
	if r == nil {
		return
	}
	r.update(stage, label, !done)
}

// ActiveCount returns the number of currently active spinner slots (0..MaxSlots).
func (r *Reporter) ActiveCount() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for i := range r.slots {
		if r.slots[i].active {
			n++
		}
	}
	return n
}

// Stop shuts down the consumer goroutine and clears any rendered spinner lines.
func (r *Reporter) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return
	}
	r.stopped = true
	r.mu.Unlock()

	close(r.stopCh)
	<-r.doneCh
}

func (r *Reporter) update(stage, label string, active bool) {
	label = truncateLabel(label, 68)

	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return
	}
	r.seq++
	seq := r.seq

	// 1. Update matching slot if already present.
	match := -1
	free := -1
	oldest := 0
	for i := range r.slots {
		s := &r.slots[i]
		if s.stage == stage && s.label == label {
			match = i
			break
		}
		if !s.active && free == -1 {
			free = i
		}
		if s.updated < r.slots[oldest].updated {
			oldest = i
		}
	}

	if active {
		idx := match
		if idx == -1 {
			if free != -1 {
				idx = free
			} else {
				idx = oldest
			}
		}
		r.slots[idx] = slot{stage: stage, label: label, active: true, updated: seq}
	} else if match != -1 {
		r.slots[match].active = false
		r.slots[match].updated = seq
	}
	r.mu.Unlock()

	// Non-blocking wake so write priority stays strictly above console rendering.
	select {
	case r.notify <- struct{}{}:
	default:
	}
}

func (r *Reporter) run() {
	defer close(r.doneCh)
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	frame := 0
	for {
		select {
		case <-r.stopCh:
			r.clear()
			return
		case <-ticker.C:
			frame = (frame + 1) % len(spinnerFrames)
			r.render(frame)
		case <-r.notify:
			r.render(frame)
		}
	}
}

func (r *Reporter) render(frame int) {
	if !r.tty {
		return
	}

	// Copy snapshot quickly and release lock before doing any I/O.
	var snap [MaxSlots]slot
	count := 0
	r.mu.Lock()
	for i := range r.slots {
		if r.slots[i].active {
			snap[count] = r.slots[i]
			count++
		}
	}
	r.mu.Unlock()

	var buf strings.Builder
	// Move cursor back to top of previous block.
	if r.drawn > 0 {
		fmt.Fprintf(&buf, "\x1b[%dA", r.drawn)
	}
	spin := spinnerFrames[frame]
	for i := 0; i < count; i++ {
		fmt.Fprintf(&buf, "\r\x1b[2K%s [%s] %s\n", spin, snap[i].stage, snap[i].label)
	}
	// Clear any leftover lines if active count shrank.
	for i := count; i < r.drawn; i++ {
		buf.WriteString("\r\x1b[2K\n")
	}
	if r.drawn > count {
		fmt.Fprintf(&buf, "\x1b[%dA", r.drawn-count)
	}
	r.drawn = count

	if buf.Len() > 0 {
		_, _ = io.WriteString(r.out, buf.String())
	}
}

func (r *Reporter) clear() {
	if !r.tty || r.drawn == 0 {
		return
	}
	var buf strings.Builder
	fmt.Fprintf(&buf, "\x1b[%dA", r.drawn)
	for i := 0; i < r.drawn; i++ {
		buf.WriteString("\r\x1b[2K\n")
	}
	fmt.Fprintf(&buf, "\x1b[%dA", r.drawn)
	r.drawn = 0
	_, _ = io.WriteString(r.out, buf.String())
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func truncateLabel(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return "..." + s[len(s)-(max-3):]
}
