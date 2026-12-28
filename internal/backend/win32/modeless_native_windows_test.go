//go:build windows && amd64

package win32

import (
	"runtime"
	"syscall"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func TestNativeModelessWindows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Keep these test procedures loaded through d.Close, which frees the
	// driver's own DLL handles.
	user32 := syscall.NewLazyDLL("user32.dll")
	isWindow := user32.NewProc("IsWindow")
	isVisible := user32.NewProc("IsWindowVisible")
	getForeground := user32.NewProc("GetForegroundWindow")
	var requests []backend.Event
	d := New().(*driver)
	defer func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := d.Init(backend.Callbacks{Event: func(e backend.Event) {
		if e.Kind == backend.CloseRequest {
			requests = append(requests, e)
		}
	}}); err != nil {
		t.Fatal(err)
	}
	var visibility backend.WindowVisibility = d
	create := func(kind backend.Kind, parent backend.Peer, label string, x int) backend.Peer {
		t.Helper()
		id, err := d.Create(backend.Config{
			Kind: kind, Parent: parent, Text: label,
			Bounds: backend.Bounds{X: x, Y: 40, Width: 220, Height: 80},
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first := create(backend.Form, 0, "Main", 30)
	second := create(backend.Form, 0, "Settings", 280)
	child := create(backend.Edit, second, "Saved text", 5)
	mainHWND, settingsHWND, editHWND := d.peers[first].hwnd, d.peers[second].hwnd, d.peers[child].hwnd
	if mainHWND == settingsHWND {
		t.Fatal("separate forms share an HWND")
	}
	checkVisible := func(hwnd uintptr, want bool) {
		t.Helper()
		if got, _, _ := isVisible.Call(hwnd); (got != 0) != want {
			t.Fatalf("HWND %#x visible = %t, want %t", hwnd, got != 0, want)
		}
	}
	for _, id := range []backend.Peer{first, second, child} {
		if err := d.Show(id); err != nil {
			t.Fatal(err)
		}
	}
	checkVisible(mainHWND, true)
	checkVisible(settingsHWND, true)
	checkVisible(editHWND, true)

	foreground, _, _ := getForeground.Call()
	if foreground == mainHWND || foreground == settingsHWND {
		target, targetHWND := second, settingsHWND
		if foreground == settingsHWND {
			target, targetHWND = first, mainHWND
		}
		if err := visibility.Activate(target); err != nil {
			t.Fatal(err)
		}
		if got, _, _ := getForeground.Call(); got != targetHWND {
			t.Fatalf("foreground HWND = %#x, want %#x", got, targetHWND)
		}
	} else {
		t.Log("foreground activation check skipped because another process has the foreground")
	}

	isEnabled := user32.NewProc("IsWindowEnabled")
	var input backend.WindowInput = d
	if err := input.SetInputEnabled(child, false); err == nil {
		t.Fatal("input gating must require a form")
	}
	for _, enabled := range []bool{false, true} {
		if err := input.SetInputEnabled(second, enabled); err != nil {
			t.Fatal(err)
		}
		settingsEnabled, _, _ := isEnabled.Call(settingsHWND)
		mainEnabled, _, _ := isEnabled.Call(mainHWND)
		if (settingsEnabled != 0) != enabled || mainEnabled == 0 {
			t.Fatalf("wrong native input state after setting second enabled=%t", enabled)
		}
		if !enabled {
			if err := d.SetText(child, "updated while blocked"); err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := visibility.Hide(second); err != nil {
		t.Fatal(err)
	}
	checkVisible(mainHWND, true)
	checkVisible(settingsHWND, false)
	if err := visibility.Hide(first); err != nil {
		t.Fatal(err)
	}
	checkVisible(mainHWND, false)
	if len(requests) != 0 {
		t.Fatalf("hiding a window emitted close requests: %+v", requests)
	}
	if err := visibility.Activate(second); err != nil {
		t.Fatal(err)
	}
	checkVisible(settingsHWND, true)
	checkVisible(editHWND, true)
	checkVisible(mainHWND, false)
	if text, err := d.Text(child); err != nil || text != "updated while blocked" {
		t.Fatalf("retained edit text = %q, err = %v", text, err)
	}

	p := d.peers[second]
	p.generation = 7
	d.peers[second] = p
	// Invoke the native close command used by the caption button. The sink
	// leaves the form alone, as a canceled close query would.
	d.api["SendMessageW"].Call(settingsHWND, 0x112, 0xf060, 0) // WM_SYSCOMMAND, SC_CLOSE
	if len(requests) != 1 || requests[0].Peer != second || requests[0].Generation != 7 {
		t.Fatalf("close requests = %+v, want one from settings peer %d at generation 7", requests, second)
	}
	checkVisible(settingsHWND, true)

	// Force immediate cleanup of an invalid Edit snapshot to fail and check
	// that the caller can still address the provisional HWND on rollback.
	destroyWindow := d.api["DestroyWindow"]
	d.api["DestroyWindow"] = d.api["IsIconic"] // Same HWND argument, false for a child.
	badEdit, err := d.Create(backend.Config{
		Kind: backend.Edit, Parent: second, Text: "Edit text",
		Bounds: backend.Bounds{Width: 100, Height: 25},
		Input:  &backend.InputState{Text: "Conflicting snapshot"},
	})
	d.api["DestroyWindow"] = destroyWindow
	if badEdit == 0 || err == nil {
		t.Fatalf("failed creation returned peer %d and error %v, want a peer and error", badEdit, err)
	}
	badHWND := d.peers[badEdit].hwnd
	if err := d.Destroy(badEdit); err != nil {
		t.Fatal(err)
	}
	if alive, _, _ := isWindow.Call(badHWND); alive != 0 {
		t.Errorf("provisional HWND %#x survived rollback", badHWND)
	}

	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	for _, hwnd := range []uintptr{mainHWND, settingsHWND, editHWND} {
		if alive, _, _ := isWindow.Call(hwnd); alive != 0 {
			t.Errorf("HWND %#x survived driver shutdown", hwnd)
		}
	}
}
