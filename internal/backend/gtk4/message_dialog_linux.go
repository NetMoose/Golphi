//go:build linux && amd64

package gtk4

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

// GtkMessageDialog supports both message kinds and custom responses. Bind
// just the string form of each printf-style function and fix the format.
type messageDialogAPI struct {
	newDialog  func(uintptr, int32, int32, int32, string, string) uintptr
	secondary  func(uintptr, string, string)
	addButton  func(uintptr, string, int32) uintptr
	setDefault func(uintptr, int32)
}

func (a *messageDialogAPI) load(lib uintptr) error {
	for _, s := range []struct {
		dest any
		name string
	}{
		{&a.newDialog, "gtk_message_dialog_new"},
		{&a.secondary, "gtk_message_dialog_format_secondary_text"},
		{&a.addButton, "gtk_dialog_add_button"},
		{&a.setDefault, "gtk_dialog_set_default_response"},
	} {
		symbol, err := purego.Dlsym(lib, s.name)
		if err != nil {
			return fmt.Errorf("GTK message dialog: %s: %w", s.name, err)
		}
		purego.RegisterFunc(s.dest, symbol)
	}
	return nil
}

type messageRequest struct {
	driver        *driver
	parent        backend.Peer
	dialog, token uintptr
	choices       []backend.DialogResult
	done          func(backend.DialogResult, error)
}

var messageRequests sync.Map // token -> *messageRequest
var messageCallback = sync.OnceValue(func() uintptr { return purego.NewCallback(messageResponse) })

var messageLabels = [...]string{
	backend.DialogOK: "OK", backend.DialogCancel: "Отмена",
	backend.DialogYes: "Да", backend.DialogNo: "Нет",
	backend.DialogSave: "Сохранить", backend.DialogDiscard: "Не сохранять",
}

// GtkMessageType orders QUESTION before ERROR.
var messageTypes = [...]int32{
	backend.MessageInfo: 0, backend.MessageWarning: 1, backend.MessageQuestion: 2, backend.MessageError: 3,
}

func (d *driver) ShowMessage(parent backend.Peer, o backend.MessageOptions, done func(backend.DialogResult, error)) error {
	p, err := d.lookupWindow(parent)
	if err != nil {
		return err
	}
	if !d.ready || d.closed || d.quit || done == nil {
		return errors.New("GTK message dialog requires a running form and completion handler")
	}
	if d.messages[parent] != nil {
		return errors.New("GTK message dialog already open for this form")
	}
	if d.messageAPI == nil {
		api := new(messageDialogAPI)
		if err := api.load(d.library); err != nil {
			return err
		}
		d.messageAPI = api
		d.messages = make(map[backend.Peer]*messageRequest)
	}
	a := d.messageAPI
	const modal = 1
	dialog := a.newDialog(p.handle, modal, messageTypes[o.Kind], 0, "%s", o.Message)
	if dialog == 0 {
		return errors.New("GTK message dialog creation failed")
	}
	d.api.title(dialog, o.Title)
	if o.Detail != "" {
		a.secondary(dialog, "%s", o.Detail)
	}
	for _, choice := range o.Choices {
		button := a.addButton(dialog, messageLabels[choice], int32(choice))
		if choice == o.DefaultButton {
			a.setDefault(dialog, int32(choice))
			d.api.setFocus(dialog, button)
		}
	}
	r := &messageRequest{driver: d, parent: parent, dialog: dialog, token: uintptr(sequence.Add(1)), choices: o.Choices, done: done}
	if d.api.connect(dialog, "response", messageCallback(), r.token, 0, 0) == 0 {
		d.api.windowDestroy(dialog)
		return errors.New("GTK message dialog response connection failed")
	}
	d.messages[parent] = r
	messageRequests.Store(r.token, r)
	d.api.present(dialog)
	return nil
}

func (r *messageRequest) close() {
	messageRequests.Delete(r.token)
	delete(r.driver.messages, r.parent)
	r.driver.api.windowDestroy(r.dialog)
}

func messageResponse(_ uintptr, response int32, token uintptr) {
	v, ok := messageRequests.Load(token)
	if !ok {
		return
	}
	r := v.(*messageRequest)
	d := r.driver
	if p := backend.Capture(func() {
		d.callbackDepth++
		defer func() { d.callbackDepth-- }()
		r.close()
		if d.closed || d.quit || d.failure != nil {
			return
		}
		const deleteEvent = -4 // GTK_RESPONSE_DELETE_EVENT (Escape or window close)
		result := backend.DialogResult(response)
		switch {
		case response == deleteEvent:
			r.done(backend.DialogCancel, nil)
		case int32(result) == response && slices.Contains(r.choices, result):
			r.done(result, nil)
		default:
			r.done(0, fmt.Errorf("GTK message dialog: unexpected response %d", response))
		}
	}); p != nil {
		d.latch(p)
	}
}
