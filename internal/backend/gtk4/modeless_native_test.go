//go:build linux && amd64

package gtk4

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

func TestNativeModelessWindows(t *testing.T) {
	if os.Getenv("GOLPHI_GTK_NATIVE") != "1" {
		t.Skip("set GOLPHI_GTK_NATIVE=1 for native GTK test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	d := New().(*driver)
	var closeRequests []backend.Event
	if err := d.Init(backend.Callbacks{Event: func(e backend.Event) {
		if e.Kind == backend.CloseRequest {
			closeRequests = append(closeRequests, e)
		}
	}}); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	visibility, ok := backend.Driver(d).(backend.WindowVisibility)
	if !ok {
		t.Fatal("GTK driver does not implement window visibility")
	}

	create := func(c backend.Config) backend.Peer {
		t.Helper()
		id, err := d.Create(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Show(id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	title := fmt.Sprintf("Golphi-GTK-Modeless-Secondary-%d", os.Getpid())
	bounds := backend.Bounds{Width: 250, Height: 100}
	main := create(backend.Config{Kind: backend.Form, Text: "Golphi GTK modeless main", Bounds: bounds})
	secondary := create(backend.Config{Kind: backend.Form, Text: title, Bounds: bounds})
	edit := create(backend.Config{Kind: backend.Edit, Parent: secondary, Text: "retained", Bounds: bounds})
	mainWindow, secondaryWindow, editWidget := d.peers[main].handle, d.peers[secondary].handle, d.peers[edit].handle

	var mapped, active func(uintptr) int32
	var closeWindow func(uintptr)
	purego.RegisterLibFunc(&mapped, d.library, "gtk_widget_get_mapped")
	purego.RegisterLibFunc(&active, d.library, "gtk_window_is_active")
	purego.RegisterLibFunc(&closeWindow, d.library, "gtk_window_close")
	hasWM := os.Getenv("GOLPHI_NATIVE_WM_CLOSE") == "1"
	wait := func(check string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatal("deadline waiting for", check)
			}
			d.api.iteration(d.context, 0)
			time.Sleep(time.Millisecond)
		}
	}
	wait("two mapped windows", func() bool {
		return mainWindow != secondaryWindow && mapped(mainWindow) != 0 && mapped(secondaryWindow) != 0
	})
	if hasWM {
		wait("secondary window activation", func() bool { return active(secondaryWindow) != 0 })
	}
	if err := visibility.Activate(main); err != nil {
		t.Fatal(err)
	}
	if hasWM {
		wait("main window reactivation", func() bool { return active(mainWindow) != 0 })
	}
	if hasWM {
		if out, err := exec.Command("wmctrl", "-F", "-c", title).CombinedOutput(); err != nil {
			t.Fatalf("close secondary via window manager: %v: %s", err, out)
		}
		wait("window manager close request", func() bool { return len(closeRequests) > 0 })
	} else {
		closeWindow(secondaryWindow)
	}
	want := []backend.Event{{Kind: backend.CloseRequest, Peer: secondary, Generation: d.peers[secondary].generation}}
	if !slices.Equal(closeRequests, want) || mapped(secondaryWindow) == 0 || mapped(mainWindow) == 0 {
		t.Fatalf("close request did not keep both windows mapped: got=%v want=%v", closeRequests, want)
	}

	var sensitive func(uintptr) int32
	purego.RegisterLibFunc(&sensitive, d.library, "gtk_widget_is_sensitive")
	var input backend.WindowInput = d
	if err := input.SetInputEnabled(edit, false); err == nil {
		t.Fatal("input gating must require a form")
	}
	for _, enabled := range []bool{false, true} {
		if err := input.SetInputEnabled(secondary, enabled); err != nil {
			t.Fatal(err)
		}
		if (sensitive(secondaryWindow) != 0) != enabled || (sensitive(editWidget) != 0) != enabled || sensitive(mainWindow) == 0 {
			t.Fatalf("wrong native input state after setting secondary enabled=%t", enabled)
		}
		if !enabled {
			if err := d.SetText(edit, "updated while blocked"); err != nil {
				t.Fatal(err)
			}
		}
	}

	for _, id := range []backend.Peer{main, secondary} {
		if err := visibility.Hide(id); err != nil {
			t.Fatal(err)
		}
	}
	if mapped(mainWindow) != 0 || mapped(secondaryWindow) != 0 || !slices.Equal(closeRequests, want) {
		t.Fatal("hiding the windows did not unmap both without a close request")
	}
	q := backend.NewQueue(d.Wake)
	q.Open()
	defer q.Stop()
	var activateErr error
	if err := q.Post(func() {
		activateErr = visibility.Activate(secondary)
		d.Quit()
	}); err != nil {
		t.Fatal(err)
	}
	if p, err := d.Run(q.Dispatch); p != nil || err != nil {
		t.Fatalf("run: %v %v", p, err)
	}
	if activateErr != nil {
		t.Fatal(activateErr)
	}
	if d.peers[secondary].handle != secondaryWindow || d.peers[edit].handle != editWidget ||
		mapped(secondaryWindow) == 0 || mapped(mainWindow) != 0 {
		t.Fatal("reactivation after hiding all windows did not remap the original secondary window")
	}
	if text, err := d.Text(edit); err != nil || text != "updated while blocked" {
		t.Fatalf("edit state after hide and activation: %q, %v", text, err)
	}
}

func TestNativeProvisionalWindowIsHiddenDuringRollback(t *testing.T) {
	if os.Getenv("GOLPHI_GTK_NATIVE") != "1" {
		t.Skip("set GOLPHI_GTK_NATIVE=1 for native GTK test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	d := New().(*driver)
	var provisional backend.Peer
	var rollbackErr error
	if err := d.Init(backend.Callbacks{Event: func(e backend.Event) {
		if e.Kind == backend.CloseRequest {
			rollbackErr = d.Destroy(provisional)
		}
	}}); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	createWindow := func(title string) backend.Peer {
		t.Helper()
		p, err := d.Create(backend.Config{Kind: backend.Form, Text: title, Bounds: backend.Bounds{Width: 250, Height: 100}})
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Show(p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	main := createWindow("Main")
	provisional = createWindow("Provisional window")
	handle := d.peers[provisional].handle
	var mapped func(uintptr) int32
	var closeWindow func(uintptr)
	purego.RegisterLibFunc(&mapped, d.library, "gtk_widget_get_mapped")
	purego.RegisterLibFunc(&closeWindow, d.library, "gtk_window_close")
	if mapped(handle) == 0 {
		t.Fatal("provisional window was not mapped before rollback")
	}
	closeWindow(d.peers[main].handle)
	if rollbackErr != nil || len(d.retired) != 1 || d.retired[0] != provisional {
		t.Fatalf("rollback did not defer physical release: %v, retired %v", rollbackErr, d.retired)
	}
	if mapped(handle) != 0 {
		t.Fatal("provisional window remained mapped during deferred rollback")
	}
	d.releaseRetired()
	if d.peers[provisional] != nil || d.peers[main] == nil {
		t.Fatal("rollback did not release only the provisional window")
	}
}
