//go:build linux && amd64

package gtk4

import (
	"errors"
	"fmt"
	"math"
	"runtime"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

// gValue matches the GLib GValue ABI on amd64: a GType and two data slots.
type gValue struct {
	_ [3]uint64
}

const noDropDownSelection = math.MaxUint32 // GTK_INVALID_LIST_POSITION

type controlsAPI struct {
	checkNew      func(string) uintptr
	checkSetText  func(uintptr, string)
	checkText     func(uintptr) string
	checkSet      func(uintptr, int32)
	checkGet      func(uintptr) int32
	dropDownNew   func(**byte) uintptr
	dropDownSet   func(uintptr, uint32)
	dropDownGet   func(uintptr) uint32
	listNew       func() uintptr
	listMode      func(uintptr, int32)
	listAppend    func(uintptr, uintptr)
	listRemove    func(uintptr, uintptr)
	listRowChild  func(uintptr) uintptr
	listRow       func(uintptr, int32) uintptr
	listSelect    func(uintptr, uintptr)
	listSelected  func(uintptr) uintptr
	listRowIndex  func(uintptr) int32
	textViewNew   func() uintptr
	textBuffer    func(uintptr) uintptr
	bufferSetText func(uintptr, string, int32)
	getProperty   func(uintptr, string, *gValue)
	valueString   func(*gValue) string
	valueUnset    func(*gValue)
	grabFocus     func(uintptr) int32
}

func (a *controlsAPI) register(lib uintptr) {
	for _, f := range []struct {
		dest any
		name string
	}{
		{&a.checkNew, "gtk_check_button_new_with_label"},
		{&a.checkSetText, "gtk_check_button_set_label"},
		{&a.checkText, "gtk_check_button_get_label"},
		{&a.checkSet, "gtk_check_button_set_active"},
		{&a.checkGet, "gtk_check_button_get_active"},
		{&a.dropDownNew, "gtk_drop_down_new_from_strings"},
		{&a.dropDownSet, "gtk_drop_down_set_selected"},
		{&a.dropDownGet, "gtk_drop_down_get_selected"},
		{&a.listNew, "gtk_list_box_new"},
		{&a.listMode, "gtk_list_box_set_selection_mode"},
		{&a.listAppend, "gtk_list_box_append"},
		{&a.listRemove, "gtk_list_box_remove"},
		{&a.listRowChild, "gtk_list_box_row_get_child"},
		{&a.listRow, "gtk_list_box_get_row_at_index"},
		{&a.listSelect, "gtk_list_box_select_row"},
		{&a.listSelected, "gtk_list_box_get_selected_row"},
		{&a.listRowIndex, "gtk_list_box_row_get_index"},
		{&a.textViewNew, "gtk_text_view_new"},
		{&a.textBuffer, "gtk_text_view_get_buffer"},
		{&a.bufferSetText, "gtk_text_buffer_set_text"},
		{&a.getProperty, "g_object_get_property"},
		{&a.valueString, "g_value_get_string"},
		{&a.valueUnset, "g_value_unset"},
		{&a.grabFocus, "gtk_widget_grab_focus"},
	} {
		purego.RegisterLibFunc(f.dest, lib, f.name)
	}
}

func validateControlState(kind backend.Kind, state backend.ControlState) error {
	if kind != backend.ComboBox && kind != backend.ListBox {
		return nil
	}
	if len(state.Items) > math.MaxInt32 || state.SelectedIndex < -1 || state.SelectedIndex >= len(state.Items) {
		return errors.New("invalid GTK list length or selection")
	}
	for i, item := range state.Items {
		if err := validText(item); err != nil {
			return fmt.Errorf("GTK list item %d: %w", i, err)
		}
	}
	return nil
}

func (d *driver) createExtended(p *peer, c backend.Config) error {
	a := &d.api
	switch c.Kind {
	case backend.CheckBox:
		p.handle = a.checkNew(c.Text)
		if p.handle != 0 && c.Control.Checked {
			a.checkSet(p.handle, 1)
		}
	case backend.ComboBox:
		p.handle = a.makeDropDown(c.Control.Items)
		if p.handle != 0 {
			index := uint32(c.Control.SelectedIndex)
			a.dropDownSet(p.handle, index)
		}
	case backend.ListBox, backend.Memo:
		return d.createScrolledControl(p, c)
	default:
		return errors.New("unknown GTK kind")
	}
	return nil
}

func (a *controlsAPI) makeDropDown(items []string) uintptr {
	// GTK copies the strings from a NULL-terminated string vector.
	strv := make([]*byte, len(items)+1)
	for i, item := range items {
		value := []byte(item + "\x00")
		strv[i] = &value[0]
	}
	widget := a.dropDownNew(&strv[0])
	runtime.KeepAlive(strv)
	return widget
}

func (d *driver) createScrolledControl(p *peer, c backend.Config) error {
	a := &d.api
	p.handle = a.scrollNew()
	if p.handle == 0 {
		return errors.New("GTK scrolling control creation failed")
	}
	if c.Kind == backend.ListBox {
		p.content = a.listNew()
	} else {
		p.content = a.textViewNew()
	}
	if p.content == 0 {
		a.unref(a.refSink(p.handle))
		return errors.New("GTK scrolling control child creation failed")
	}
	a.scrollChild(p.handle, p.content)
	if c.Kind == backend.Memo {
		// The view owns this buffer. Disconnect its signal before releasing
		// the view, which is itself owned by the scrolled window.
		p.buffer = a.textBuffer(p.content)
		if p.buffer == 0 {
			a.unref(a.refSink(p.handle))
			return errors.New("GTK text view buffer unavailable")
		}
		return nil
	}

	a.listMode(p.content, 1) // GTK_SELECTION_SINGLE
	if err := d.writeList(p, c.Control); err != nil {
		a.unref(a.refSink(p.handle))
		return err
	}
	return nil
}

var _ backend.ListBoxUpdater = (*driver)(nil)

func (d *driver) UpdateListBox(id backend.Peer, state backend.ControlState) error {
	p, err := d.lookup(id)
	if err != nil {
		return err
	}
	if p.kind != backend.ListBox {
		return errors.New("GTK list update requires ListBox")
	}
	if err := validateControlState(p.kind, state); err != nil {
		return err
	}
	return d.writeList(p, state)
}

func (d *driver) writeList(p *peer, state backend.ControlState) error {
	a := &d.api
	// Reuse existing rows. Allocate all additional labels before changing
	// the visible list so a failed allocation leaves the old state intact.
	shared := 0
	for shared < len(state.Items) && a.listRow(p.content, int32(shared)) != 0 {
		shared++
	}
	extra := make([]uintptr, 0, len(state.Items)-shared)
	for _, item := range state.Items[shared:] {
		label := a.labelNew(item)
		if label == 0 {
			for _, h := range extra {
				a.unref(a.refSink(h))
			}
			return errors.New("GTK list row creation failed")
		}
		extra = append(extra, label)
	}

	form := d.form(p)
	focused := form != nil && d.descendant(a.windowFocus(form.handle), p.handle)
	p.listWriting = true
	defer func() { p.listWriting = false }()
	for i, item := range state.Items[:shared] {
		a.labelText(a.listRowChild(a.listRow(p.content, int32(i))), item)
	}
	for _, label := range extra {
		a.listAppend(p.content, label)
	}
	for {
		row := a.listRow(p.content, int32(len(state.Items)))
		if row == 0 {
			break
		}
		a.listRemove(p.content, row)
	}
	var selected uintptr
	if state.SelectedIndex >= 0 {
		selected = a.listRow(p.content, int32(state.SelectedIndex))
	}
	if focused {
		a.grabFocus(a.listFocusTarget(p, selected))
	}
	a.listSelect(p.content, selected)
	return nil
}

// Keep keyboard navigation on a row even without a selection. While the
// list is empty its scrolled window holds focus until rows are available.
func (a *controlsAPI) listFocusTarget(p *peer, selected uintptr) uintptr {
	if selected != 0 {
		return selected
	}
	if first := a.listRow(p.content, 0); first != 0 {
		return first
	}
	return p.handle
}

func (d *driver) readBuffer(p *peer) string {
	var value gValue
	a := &d.api
	// A zero-initialized GValue is populated and owns the returned property
	// data. purego copies the borrowed char* when converting to string.
	a.getProperty(p.buffer, "text", &value)
	defer a.valueUnset(&value)
	return a.valueString(&value)
}

// Called only outside native callbacks, after an iteration has returned. Each
// token still has to resolve to the original live peer and routing generation.
func (d *driver) deliverMemoChanges() {
	queued := d.memoQueue
	d.memoQueue = nil
	for _, token := range queued {
		routeCallback(token, backend.Change, false)
	}
}

func (d *driver) readSelection(p *peer) int {
	a := &d.api
	if p.kind == backend.ComboBox {
		index := a.dropDownGet(p.handle)
		if index != noDropDownSelection {
			return int(index)
		}
	} else if row := a.listSelected(p.content); row != 0 {
		return int(a.listRowIndex(row))
	}
	return -1
}

// Scope focus restoration to the replacement control. In particular a
// GtkDropDown delegates the grab to its internal button.
func (d *driver) focusExtended(form uintptr, p *peer) error {
	target := p.handle
	switch p.kind {
	case backend.Memo:
		target = p.content
	case backend.ListBox:
		target = d.api.listFocusTarget(p, d.api.listSelected(p.content))
	}
	if d.api.grabFocus(target) == 0 || !d.descendant(d.api.windowFocus(form), p.handle) {
		return errors.New("GTK focus restoration failed")
	}
	return nil
}
