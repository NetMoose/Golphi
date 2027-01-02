package ui

import (
	"fmt"
	"slices"

	"github.com/NetMoose/Golphi/internal/backend"
)

// CheckBox is a labeled checkbox. The GTK4 backend supports it.
type CheckBox struct{ control }

// ComboBox is a single-choice drop-down without editable text.
type ComboBox struct{ choiceControl }

// ListBox is a visible list with one selected item at most.
type ListBox struct{ choiceControl }

// Memo is a multiline text field. It follows Edit's text notification rules.
type Memo struct{ control }

type choiceControl struct{ visual }

// NewCheckBox creates an unchecked component without a visual parent.
func NewCheckBox(owner Component) *CheckBox {
	c := &CheckBox{}
	c.initVisual(c, owner, backend.CheckBox)
	return c
}

// NewComboBox creates an empty list without a selection or visual parent.
func NewComboBox(owner Component) *ComboBox {
	c := &ComboBox{}
	c.initVisual(c, owner, backend.ComboBox)
	c.controlState.SelectedIndex = -1
	return c
}

// NewListBox creates an empty list without a selection or visual parent.
func NewListBox(owner Component) *ListBox {
	c := &ListBox{}
	c.initVisual(c, owner, backend.ListBox)
	c.controlState.SelectedIndex = -1
	return c
}

// NewMemo creates a multiline field without a visual parent.
func NewMemo(owner Component) *Memo {
	c := &Memo{}
	c.initVisual(c, owner, backend.Memo)
	return c
}

// Checked returns the current checkbox value.
func (c *CheckBox) Checked() bool {
	c.guardAlive()
	return c.controlState.Checked
}

// SetChecked prepares the value before Run or while detached.
func (c *CheckBox) SetChecked(checked bool) {
	c.guardControlPreparation()
	c.controlState.Checked = checked
}

// SetOnChange replaces the handler for user changes to the checkbox.
func (c *CheckBox) SetOnChange(handler func()) {
	c.guardAlive()
	c.onChange = handler
}

// Items returns a copy in display order. Labels may repeat.
func (c *choiceControl) Items() []string {
	c.guardAlive()
	return slices.Clone(c.controlState.Items)
}

// SetItems replaces the choices and clears the selection. Call it before Run
// or while detached.
func (c *ComboBox) SetItems(items []string) {
	c.guardControlPreparation()
	c.controlState.Items = slices.Clone(items)
	c.controlState.SelectedIndex = -1
}

// SelectedIndex returns the current zero-based selection or -1.
func (c *choiceControl) SelectedIndex() int {
	c.guardAlive()
	return c.controlState.SelectedIndex
}

// SetSelectedIndex prepares the selection before Run or while detached.
// Use -1 to clear it. An invalid index leaves the previous selection intact.
func (c *ComboBox) SetSelectedIndex(index int) error {
	c.guardControlPreparation()
	if err := validateSelection(index, len(c.controlState.Items)); err != nil {
		return err
	}
	c.controlState.SelectedIndex = index
	return nil
}

func validateSelection(index, count int) error {
	if index < -1 || index >= count {
		return fmt.Errorf("ui: invalid selection index %d for %d items", index, count)
	}
	return nil
}

// SetItems replaces the list and clears the selection without firing OnChange.
// During Run call it on the UI thread. A backend failure panics.
func (c *ListBox) SetItems(items []string) {
	if err := c.SetItemsAndSelection(items, -1); err != nil {
		panic(err)
	}
}

// SetSelectedIndex selects a zero-based index or clears the selection with -1.
// During Run call it on the UI thread. It does not fire OnChange.
func (c *ListBox) SetSelectedIndex(index int) error {
	c.guardAlive()
	guardPreparationThread()
	if err := validateSelection(index, len(c.controlState.Items)); err != nil {
		return err
	}
	next := c.controlState
	next.SelectedIndex = index
	return c.applyList(next)
}

// SetItemsAndSelection copies items and selects index (-1 for no selection)
// in one operation without firing OnChange. An error leaves both unchanged.
// During Run call it on the UI thread.
func (c *ListBox) SetItemsAndSelection(items []string, index int) error {
	c.guardAlive()
	guardPreparationThread()
	if err := validateSelection(index, len(items)); err != nil {
		return err
	}
	return c.applyList(backend.ControlState{Items: slices.Clone(items), SelectedIndex: index})
}

func (c *ListBox) applyList(next backend.ControlState) error {
	if c.attached() && c.ownerRoot().started {
		r, _ := c.runtime.(*application)
		if r == nil || r.treeChanging || (!r.running && !r.closing) || r.peers[&c.component] == 0 || c.writing {
			return fmt.Errorf("ui: list update unavailable")
		}
		d, ok := r.driver.(backend.ListBoxUpdater)
		if !ok {
			return fmt.Errorf("ui: backend does not support live ListBox updates")
		}
		c.writing = true
		defer func() { c.writing = false }()
		if err := d.UpdateListBox(r.peers[&c.component], next); err != nil {
			return err
		}
	}
	c.controlState = next
	return nil
}

// SetOnChange replaces the handler for user changes to the selection.
func (c *choiceControl) SetOnChange(handler func()) {
	c.guardAlive()
	c.onChange = handler
}

// SetOnChange replaces the handler for a real change to the text.
func (c *Memo) SetOnChange(handler func()) { c.component.setOnTextChange(handler) }

func (c *component) guardControlPreparation() {
	c.guardAlive()
	guardPreparationThread()
	if c.attached() {
		c.guardGeometryPreparation()
	}
}

func (c *component) nativeControlValue(e backend.Event) {
	if c.writing || !c.eventsEnabled() {
		return
	}
	switch e.Kind {
	case backend.CheckedChange:
		if c.kind != backend.CheckBox || c.controlState.Checked == e.Checked {
			return
		}
		c.controlState.Checked = e.Checked
	case backend.SelectionChange:
		index := e.SelectedIndex
		if (c.kind != backend.ComboBox && c.kind != backend.ListBox) ||
			index < -1 || index >= len(c.controlState.Items) ||
			c.controlState.SelectedIndex == index {
			return
		}
		c.controlState.SelectedIndex = index
	default:
		return
	}
	if c.onChange != nil {
		c.runtime.call(c.onChange)
	}
}
