//go:build linux && amd64

package gtk4

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

func TestNativeFileDialogLifecycle(t *testing.T) {
	// The test operates on GTK's chooser window, so take the GTK path
	// even on systems with a desktop portal.
	if os.Getenv("GOLPHI_GTK_NATIVE") != "1" || !strings.Contains(os.Getenv("GDK_DEBUG"), "no-portals") {
		t.Skip("set GOLPHI_GTK_NATIVE=1 GDK_DEBUG=no-portals for GTK file dialog testing")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	d := New().(*driver)
	if err := d.Init(backend.Callbacks{}); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	createForm := func(title string) backend.Peer {
		t.Helper()
		form, err := d.Create(backend.Config{Kind: backend.Form, Text: title, Bounds: backend.Bounds{Width: 250, Height: 100}})
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Show(form); err != nil {
			t.Fatal(err)
		}
		return form
	}
	form := createForm("File dialog lifecycle")
	other := createForm("Other form")

	var windows, chooserType func() uintptr
	var count func(uintptr) uint32
	var item func(uintptr, uint32) uintptr
	var isType func(uintptr, uintptr) int32
	var visible, modal, cancelled func(uintptr) int32
	var transient, ref func(uintptr) uintptr
	var respond func(uintptr, int32)
	for _, symbol := range []struct {
		dest any
		name string
	}{
		{&windows, "gtk_window_get_toplevels"},
		{&chooserType, "gtk_file_chooser_dialog_get_type"},
		{&count, "g_list_model_get_n_items"},
		{&item, "g_list_model_get_item"},
		{&isType, "g_type_check_instance_is_a"},
		{&visible, "gtk_widget_get_visible"},
		{&modal, "gtk_window_get_modal"},
		{&transient, "gtk_window_get_transient_for"},
		{&respond, "gtk_dialog_response"},
		{&ref, "g_object_ref"},
		{&cancelled, "g_cancellable_is_cancelled"},
	} {
		purego.RegisterLibFunc(symbol.dest, d.library, symbol.name)
	}
	wait := func(ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatal("deadline waiting for file dialog")
			}
			d.api.iteration(d.context, 0)
			time.Sleep(time.Millisecond)
		}
	}
	findChooser := func() uintptr {
		list := windows()
		for i := uint32(0); i < count(list); i++ {
			window := item(list, i)
			if isType(window, chooserType()) != 0 && visible(window) != 0 {
				return window
			}
			d.api.unref(window)
		}
		return 0
	}

	var path string
	var resultErr error
	calls := 0
	complete := func(p string, err error) { path, resultErr, calls = p, err, calls+1 }
	opts := backend.FileDialogOptions{Title: "Open a form", FilterName: "Forms", Patterns: []string{"*.json"}}
	if err := d.ChooseFile(form, false, opts, complete); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatal("file dialog completed inline")
	}
	if err := d.ChooseFile(form, false, opts, complete); err == nil {
		t.Fatal("driver accepted a second file dialog while one was visible")
	}
	var chooser uintptr
	wait(func() bool { chooser = findChooser(); return chooser != 0 })
	defer d.api.unref(chooser)
	if modal(chooser) == 0 || transient(chooser) != d.peers[form].handle {
		t.Fatal("file dialog is not modal with the correct parent")
	}
	if err := d.Destroy(other); err != nil {
		t.Fatal(err)
	}
	if d.fileRequest == nil || visible(chooser) == 0 || calls != 0 {
		t.Fatal("destroying another form cancelled the file dialog")
	}
	const gtkResponseCancel = -6
	respond(chooser, gtkResponseCancel)
	wait(func() bool { return calls != 0 })
	if calls != 1 || path != "" || resultErr != nil || d.fileRequest != nil {
		t.Fatalf("dismissal resulted in %d calls, path %q, error %v", calls, path, resultErr)
	}

	owner := createForm("Additional owner")
	opts.InitialPath = filepath.Join(t.TempDir(), "new.form.json")
	if err := d.ChooseFile(owner, true, opts, complete); err != nil {
		t.Fatal(err)
	}
	var saveChooser uintptr
	wait(func() bool { saveChooser = findChooser(); return saveChooser != 0 })
	defer d.api.unref(saveChooser)
	if saveChooser == chooser || modal(saveChooser) == 0 || transient(saveChooser) != d.peers[owner].handle {
		t.Fatal("save dialog is not modal with the correct parent")
	}
	request := d.fileRequest
	cancellable := ref(request.cancellable)
	defer d.api.unref(cancellable)
	if err := d.Destroy(owner); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return visible(saveChooser) == 0 })
	_, tracked := fileDialogRequests.Load(request.token)
	if cancelled(cancellable) == 0 || tracked || d.fileRequest != nil || calls != 1 || visible(d.peers[form].handle) == 0 {
		t.Fatalf("closing the owner retained or completed the dialog: calls=%d, tracked=%v", calls, tracked)
	}

	if err := d.ChooseFile(form, true, opts, complete); err != nil {
		t.Fatal(err)
	}
	var shutdownChooser uintptr
	wait(func() bool { shutdownChooser = findChooser(); return shutdownChooser != 0 })
	defer d.api.unref(shutdownChooser)
	request = d.fileRequest
	shutdownCancellable := ref(request.cancellable)
	defer d.api.unref(shutdownCancellable)
	context := d.api.contextRef(d.context)
	defer d.api.contextUnref(context)

	d.Quit()
	if p, err := d.Run(nil); p != nil || err != nil {
		t.Fatalf("quit: %v %v", p, err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	for range 32 {
		if d.api.iteration(context, 0) == 0 {
			break
		}
	}
	_, tracked = fileDialogRequests.Load(request.token)
	if cancelled(shutdownCancellable) == 0 || visible(shutdownChooser) != 0 || tracked || d.fileRequest != nil || calls != 1 {
		t.Fatalf("shutdown left a live dialog request or completed it: calls=%d, tracked=%v", calls, tracked)
	}
}
