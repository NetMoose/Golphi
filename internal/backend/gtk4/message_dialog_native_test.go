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

func TestNativeMessageDialog(t *testing.T) {
	if os.Getenv("GOLPHI_GTK_NATIVE") != "1" {
		t.Skip("set GOLPHI_GTK_NATIVE=1 for native GTK test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := New().(*driver)
	if err := d.Init(backend.Callbacks{}); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	parent, err := d.Create(backend.Config{Kind: backend.Form, Text: "Owner", Bounds: backend.Bounds{Width: 250, Height: 100}})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Show(parent); err != nil {
		t.Fatal(err)
	}

	var closeWindow func(uintptr)
	var button func(uintptr, int32) uintptr
	var activate, modal func(uintptr) int32
	var transient func(uintptr) uintptr
	purego.RegisterLibFunc(&closeWindow, d.library, "gtk_window_close")
	purego.RegisterLibFunc(&button, d.library, "gtk_dialog_get_widget_for_response")
	purego.RegisterLibFunc(&activate, d.library, "gtk_widget_activate")
	purego.RegisterLibFunc(&transient, d.library, "gtk_window_get_transient_for")
	purego.RegisterLibFunc(&modal, d.library, "gtk_window_get_modal")
	wait := func(ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for message dialog")
			}
			d.api.iteration(d.context, 0)
			time.Sleep(time.Millisecond)
		}
	}

	unexpected := func(backend.DialogResult, error) { panic("unexpected result") }
	opts := backend.MessageOptions{Title: "Question", Message: "Save 100%?", Detail: "<%s>"}
	for _, tc := range []struct {
		kind    backend.MessageKind
		choices []backend.DialogResult
	}{
		{backend.MessageInfo, []backend.DialogResult{backend.DialogOK}},
		{backend.MessageWarning, []backend.DialogResult{backend.DialogOK, backend.DialogCancel}},
		{backend.MessageQuestion, []backend.DialogResult{backend.DialogYes, backend.DialogNo}},
		{backend.MessageError, []backend.DialogResult{backend.DialogYes, backend.DialogNo, backend.DialogCancel}},
		{backend.MessageQuestion, []backend.DialogResult{backend.DialogSave, backend.DialogDiscard, backend.DialogCancel}},
	} {
		opts.Kind, opts.Choices, opts.DefaultButton = tc.kind, tc.choices, tc.choices[0]
		for _, choice := range append(tc.choices, 0) {
			var calls int
			var got backend.DialogResult
			var resultErr error
			if err := d.ShowMessage(parent, opts, func(result backend.DialogResult, err error) {
				calls++
				got, resultErr = result, err
			}); err != nil {
				t.Fatal(err)
			}
			if err := d.ShowMessage(parent, opts, unexpected); err == nil {
				t.Fatal("duplicate launch succeeded")
			}
			dialog := d.messages[parent].dialog
			wait(func() bool { return d.api.mapped(dialog) != 0 })
			if calls != 0 || transient(dialog) != d.peers[parent].handle || modal(dialog) == 0 || d.api.getTitle(dialog) != opts.Title {
				t.Fatal("incorrect presentation")
			}
			want := choice
			if choice == 0 {
				closeWindow(dialog)
				want = backend.DialogCancel
			} else if widget := button(dialog, int32(choice)); widget == 0 || activate(widget) == 0 {
				t.Fatal("button activation failed", choice)
			}
			wait(func() bool { return calls > 0 })
			if calls != 1 || got != want || resultErr != nil || d.messages[parent] != nil || d.failure != nil {
				t.Fatalf("choice %d: calls %d, got %d, error %v", choice, calls, got, resultErr)
			}
		}
	}

	if err := d.ShowMessage(parent, opts, unexpected); err != nil {
		t.Fatal(err)
	}
	req := d.messages[parent]
	if err := d.Destroy(parent); err != nil {
		t.Fatal(err)
	}
	messageResponse(req.dialog, int32(backend.DialogSave), req.token)
	if _, ok := messageRequests.Load(req.token); ok || len(d.messages) != 0 || d.failure != nil {
		t.Fatal("dialog survived owner destruction")
	}
}
