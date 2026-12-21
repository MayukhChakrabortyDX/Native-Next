package progress

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestMaxSlotsAndEviction(t *testing.T) {
	r := New(&bytes.Buffer{})
	defer r.Stop()

	for i := 0; i < 50; i++ {
		r.Start("transform", fmt.Sprintf("src/file_%d.tsx", i))
		if got := r.ActiveCount(); got > MaxSlots {
			t.Fatalf("ActiveCount = %d, exceeds MaxSlots (%d)", got, MaxSlots)
		}
	}
	if got := r.ActiveCount(); got != MaxSlots {
		t.Fatalf("ActiveCount = %d, want %d", got, MaxSlots)
	}

	// Done on one of the newest 5 should free a slot.
	r.Done("transform", "src/file_49.tsx")
	if got := r.ActiveCount(); got != MaxSlots-1 {
		t.Fatalf("ActiveCount after Done = %d, want %d", got, MaxSlots-1)
	}
}

func TestConcurrentProducersNonBlocking(t *testing.T) {
	r := New(&bytes.Buffer{})
	defer r.Stop()

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				label := fmt.Sprintf("mod_%d_%d.tsx", id, i)
				r.Start("understand", label)
				r.Done("understand", label)
			}
		}(g)
	}
	wg.Wait()
	r.Stop()
	// Double Stop must be safe.
	r.Stop()
}

func TestRenderShowsAtMostFiveSpinnersAndClears(t *testing.T) {
	var buf bytes.Buffer
	r := &Reporter{
		out:    &buf,
		tty:    true,
		notify: make(chan struct{}, 1),
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	for i := 0; i < 12; i++ {
		r.update("transform", fmt.Sprintf("src/c%d.tsx", i), true)
	}
	r.render(0)
	if r.drawn != MaxSlots {
		t.Fatalf("drawn = %d, want %d", r.drawn, MaxSlots)
	}
	lines := strings.Count(buf.String(), "[transform]")
	if lines != MaxSlots {
		t.Fatalf("rendered %d spinner lines, want %d:\n%s", lines, MaxSlots, buf.String())
	}
	r.clear()
	if r.drawn != 0 {
		t.Fatalf("drawn after clear = %d, want 0", r.drawn)
	}
}
