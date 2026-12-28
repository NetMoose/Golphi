//go:build linux && amd64

package gtk4

import (
	"github.com/NetMoose/Golphi/internal/backend"
	"testing"
)

func TestTextValidation(t *testing.T) {
	for _, s := range []string{"a\x00b", "\xff"} {
		if validText(s) == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	if err := validText("Привет 🌍"); err != nil {
		t.Fatal(err)
	}
}
func TestClosedWake(t *testing.T) {
	d := New()
	if d.Wake() == nil {
		t.Fatal("wake before init")
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
}

var _ backend.Driver = New()

func TestCreateRejectsUnrepresentableDimensionsBeforeAllocation(t *testing.T) {
	for _, bounds := range []backend.Bounds{
		{Width: 1 << 31, Height: 100},
		{Width: 100, Height: 1 << 31},
		{Width: (1 << 32) + 480, Height: 260},
		{Width: 480, Height: (1 << 32) + 260},
	} {
		allocations := 0
		d := &driver{ready: true, peers: make(map[backend.Peer]*peer)}
		d.api.windowNew = func() uintptr { allocations++; return 0 }
		id, err := d.Create(backend.Config{Kind: backend.Form, Bounds: bounds})
		if err == nil || id != 0 || allocations != 0 || d.next != 0 || len(d.peers) != 0 {
			t.Fatalf("bounds=%+v id=%d err=%v allocations=%d next=%d peers=%d", bounds, id, err, allocations, d.next, len(d.peers))
		}
	}
}

func TestNativeDimensionBoundary(t *testing.T) {
	for _, bounds := range []backend.Bounds{
		{Width: 1, Height: 1},
		{Width: 1<<31 - 1, Height: 1<<31 - 1},
	} {
		if err := validDimensions(bounds); err != nil {
			t.Fatalf("valid bounds=%+v: %v", bounds, err)
		}
	}
	for _, bounds := range []backend.Bounds{
		{Width: 0, Height: 1}, {Width: 1, Height: 0},
		{Width: -1, Height: 1}, {Width: 1, Height: -1},
		{Width: 1 << 31, Height: 1}, {Width: 1, Height: 1 << 31},
	} {
		if err := validDimensions(bounds); err == nil {
			t.Fatalf("accepted bounds=%+v", bounds)
		}
	}
}

func TestRunYieldsToNativeSourcesAndWakesFromIdle(t *testing.T) {
	d := &driver{ready: true}
	turn, iterations := 0, 0
	d.callbacks.HasWork = func() bool { return turn == 1 }
	q := backend.NewQueue(d.Wake)
	q.Open()
	ran := false
	signal := make(chan struct{}, 1)
	d.api.wake = func(uintptr) { signal <- struct{}{} }
	d.api.iteration = func(_ uintptr, mayBlock int32) int32 {
		iterations++
		if iterations != turn {
			t.Fatalf("iteration %d after dispatch %d", iterations, turn)
		}
		if turn < 4 {
			if mayBlock != 0 {
				t.Fatalf("blocking with work on turn %d", turn)
			}
			if turn == 2 {
				select {
				case <-signal:
				default:
					t.Fatal("missing wake during dispatch")
				}
			}
			return 0
		}
		if mayBlock != 1 {
			t.Fatal("idle iteration must block")
		}
		// The decision to block is made. Wake before entering the wait.
		done := make(chan error, 1)
		go func() { done <- q.Post(func() { ran = true }) }()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		select {
		case <-signal:
		default:
			t.Fatal("missing wake before idle wait")
		}
		if ran {
			t.Fatal("task ran inline")
		}
		return 0
	}
	p, err := d.Run(func() *backend.Panic {
		turn++
		switch turn {
		case 2:
			if err := d.Wake(); err != nil {
				t.Fatal(err)
			}
		case 3:
			d.memoQueue = append(d.memoQueue, 0) // stale token
		case 5:
			if p := q.Dispatch(); p != nil || !ran {
				t.Fatal("task missing after idle wake")
			}
			d.Quit()
		}
		return nil
	})
	if p != nil || err != nil || iterations != 4 || turn != 5 {
		t.Fatalf("panic=%v err=%v iterations=%d dispatches=%d", p, err, iterations, turn)
	}
}
