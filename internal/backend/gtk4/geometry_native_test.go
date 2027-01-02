//go:build linux && amd64

package gtk4

import (
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

func TestNativeClientLayout(t *testing.T) {
	checkClientLayout(t, backend.Bounds{Width: 640, Height: 420})
}

func TestNativeSystemMinimum(t *testing.T) {
	checkClientLayout(t, backend.Bounds{})
}

func checkClientLayout(t *testing.T, minimum backend.Bounds) {
	if os.Getenv("GOLPHI_GTK_NATIVE") != "1" {
		t.Skip("set GOLPHI_GTK_NATIVE=1 for native GTK test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := New().(*driver)
	var events []backend.Event
	if err := d.Init(backend.Callbacks{Event: func(e backend.Event) { events = append(events, e) }, HasWork: func() bool { return true }}); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var maximize, restore func(uintptr)
	purego.RegisterLibFunc(&maximize, d.library, "gtk_window_maximize")
	purego.RegisterLibFunc(&restore, d.library, "gtk_window_unmaximize")
	start := backend.Bounds{Width: 900, Height: 600}
	want := minimum
	if want == (backend.Bounds{}) {
		want = backend.Bounds{Width: 320, Height: 200}
	}
	form, err := d.Create(backend.Config{Kind: backend.Form, Bounds: start, Resizable: true, MinClientSize: minimum})
	if err != nil {
		t.Fatal(err)
	}
	const text = "Привет 🌍"
	edit, err := d.Create(backend.Config{Kind: backend.Edit, Parent: form, Bounds: backend.Bounds{X: 700, Y: 450, Width: 180, Height: 40}, Text: text})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []backend.Peer{edit, form} {
		if err := d.Show(id); err != nil {
			t.Fatal(err)
		}
	}
	f, e := d.peers[form], d.peers[edit]
	d.api.setFocus(f.handle, d.api.editableDelegate(e.handle))
	focus := d.api.windowFocus(f.handle)
	if focus == 0 {
		t.Fatal("no entry focus")
	}
	moved := backend.Bounds{X: 100, Y: 100, Width: 400, Height: 44}
	phase := 0
	deadline := time.Now().Add(5 * time.Second)
	dispatch := func() *backend.Panic {
		time.Sleep(time.Millisecond)
		if time.Now().After(deadline) {
			t.Fatalf("timeout at step %d, client=%+v events=%v", phase, f.bounds, events)
		}
		for _, ev := range events {
			if ev.Kind != backend.ClientResize || ev.Peer != form {
				t.Fatalf("unexpected event: %+v", ev)
			}
		}
		if d.api.windowFocus(f.handle) != focus || d.api.getEdit(e.handle) != text {
			t.Fatal("lost focus or text")
		}
		switch phase {
		case 0:
			if d.api.width(f.client) != 900 || d.api.height(f.client) != 600 {
				return nil
			}
			if len(events) != 0 {
				t.Fatal("unexpected initial event", events)
			}
			// Oversized children must not raise the declared client minimum.
			d.api.windowSize(f.handle, 320, 200)
		case 1:
			if f.bounds != want {
				return nil
			}
			if len(events) != 1 || events[0].Bounds != want {
				t.Fatal(events)
			}
			if err := d.SetBounds(edit, moved); err != nil {
				t.Fatal(err)
			}
		case 2:
			var got [4]float32
			if d.api.computeBounds(e.handle, f.fixed, &got) == 0 || got != [4]float32{100, 100, 400, 44} {
				return nil
			}
			if len(events) != 1 {
				t.Fatal("spurious resize", events)
			}
			d.api.windowSize(f.handle, 900, 600)
		case 3:
			if f.bounds != start {
				return nil
			}
			if len(events) != 2 {
				t.Fatal(events)
			}
			if os.Getenv("GOLPHI_NATIVE_WM_CLOSE") != "1" {
				d.Quit()
				return nil
			}
			maximize(f.handle)
		case 4:
			if f.bounds.Width <= start.Width || f.bounds.Height <= start.Height {
				return nil
			}
			t.Logf("maximized %+v", f.bounds)
			restore(f.handle)
		case 5:
			if f.bounds != start {
				return nil
			}
			t.Logf("restored %+v", f.bounds)
			d.Quit()
		}
		phase++
		return nil
	}
	if p, err := d.Run(dispatch); err != nil || p != nil {
		t.Fatal(p, err)
	}
}

func TestNativeAllocationFocusAndRollback(t *testing.T) {
	if os.Getenv("GOLPHI_GTK_NATIVE") != "1" {
		t.Skip("set GOLPHI_GTK_NATIVE=1")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := New().(*driver)
	if err := d.Init(backend.Callbacks{}); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	create := func(kind backend.Kind, parent backend.Peer, b backend.Bounds, clip *backend.Bounds) backend.Peer {
		t.Helper()
		id, err := d.Create(backend.Config{Kind: kind, Parent: parent, Bounds: b, Clip: clip})
		check(err)
		check(d.Show(id))
		return id
	}
	form := create(backend.Form, 0, backend.Bounds{Width: 500, Height: 300}, nil)
	b := backend.Bounds{X: 10, Y: 10, Width: 200, Height: 80}
	c := backend.Bounds{X: 40, Y: 15, Width: 170, Height: 65}
	button := create(backend.Button, form, b, &c)
	panel := create(backend.Panel, form, backend.Bounds{X: 250, Width: 200, Height: 200}, nil)
	p, f, q := d.peers[button], d.peers[form], d.peers[panel]
	a := &d.api
	layout := treeTransaction{d: d, form: f.handle}
	layout.layout()
	a.setFocus(f.handle, p.handle)
	verify := func(want backend.Bounds) {
		t.Helper()
		for h, rect := range map[uintptr]backend.Bounds{p.host: want, p.handle: b} {
			var got [4]float32
			if a.computeBounds(h, f.fixed, &got) == 0 || got != [4]float32{float32(rect.X), float32(rect.Y), float32(rect.Width), float32(rect.Height)} {
				t.Fatalf("allocation %v want %+v", got, rect)
			}
		}
		if a.windowFocus(f.handle) != p.handle || a.nextSibling(p.host) != q.host {
			t.Fatal("focus or stacking changed")
		}
	}
	verify(c)
	check(d.SetAllocation(button, b, nil))
	layout.layout()
	verify(b)
	restore, err := d.CaptureAllocationFocus(button)
	check(err)
	if restore == nil {
		t.Fatal("missing focus restoration")
	}
	check(d.SetAllocation(button, b, &backend.Bounds{}))
	if a.getVisible(p.host) != 0 || a.getVisible(p.handle) == 0 || a.windowFocus(f.handle) == p.handle {
		t.Fatal("empty allocation retained focus or changed local visibility")
	}
	check(d.SetAllocation(button, b, &c))
	check(restore())
	layout.layout()
	verify(c)
	// Fail readiness only in the new parent after applying the new clip.
	width := a.width
	a.width = func(h uintptr) int32 {
		if h == p.host && p.parent == panel {
			return 0
		}
		return width(h)
	}
	change := backend.TreeChange{FromAttached: true, ToAttached: true, Target: panel, Nodes: []backend.TreeNode{{ID: 1, Peer: button, Kind: backend.Button, Bounds: backend.Bounds{Width: 100, Height: 40}, Clip: nil}}}
	failure := backend.ApplyTree(d, change, func(backend.TreeResult) { t.Error("published failed move") }, func(*backend.TreeFailure) { t.Error("fatal rollback") })
	a.width = width
	if failure == nil || failure.Fatal() {
		t.Fatal(failure)
	}
	verify(c)

	// A parent's empty clip also affects an Edit's internal GtkText.
	edit := create(backend.Edit, panel, b, &c)
	check(d.SetText(edit, "А😀Б𐐷В"))
	layout.layout()
	e := d.peers[edit]
	a.setFocus(f.handle, a.editableDelegate(e.handle))
	a.selectRegion(e.handle, 4, 1)
	before, err := d.SnapshotInput(edit)
	check(err)
	restore, err = d.CaptureAllocationFocus(panel)
	check(err)
	if !before.Focused || restore == nil {
		t.Fatal("focused descendant not captured")
	}
	check(d.SetAllocation(panel, q.bounds, &backend.Bounds{}))
	check(d.SetAllocation(panel, q.bounds, nil))
	check(restore())
	layout.layout()
	after, err := d.SnapshotInput(edit)
	check(err)
	if before != after {
		t.Fatalf("Edit after rollback %+v, want %+v", after, before)
	}

	// Moving the focused Edit into an empty allocation must leave it in place.
	change.Target = form
	change.Nodes = []backend.TreeNode{{ID: 1, Peer: edit, Kind: backend.Edit, Text: before.Text, Bounds: b, Clip: &backend.Bounds{}}}
	failure = backend.ApplyTree(d, change, func(backend.TreeResult) { t.Error("published focused move into empty clip") }, func(*backend.TreeFailure) { t.Error("fatal focused move") })
	after, err = d.SnapshotInput(edit)
	check(err)
	if failure == nil || failure.Fatal() || before != after || e.parent != panel {
		t.Fatalf("move into empty clip: failure=%v input=%+v parent=%d", failure, after, e.parent)
	}
}
