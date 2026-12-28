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
