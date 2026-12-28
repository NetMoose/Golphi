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
	c.init(owner, backend.CheckBox)
	return c
}

// NewComboBox creates an empty list without a selection or visual parent.
func NewComboBox(owner Component) *ComboBox {
	c := &ComboBox{}
	c.init(owner, backend.ComboBox)
	c.controlState.SelectedIndex = -1
	return c
}

// NewListBox creates an empty list without a selection or visual parent.
func NewListBox(owner Component) *ListBox {
	c := &ListBox{}
	c.init(owner, backend.ListBox)
	c.controlState.SelectedIndex = -1
	return c
}

// NewMemo creates a multiline field without a visual parent.
func NewMemo(owner Component) *Memo {
	c := &Memo{}
	c.init(owner, backend.Memo)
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
func (c *choiceControl) SetItems(items []string) {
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
func (c *choiceControl) SetSelectedIndex(index int) error {
	c.guardControlPreparation()
	if index < -1 || index >= len(c.controlState.Items) {
		return fmt.Errorf("ui: invalid selection index %d for %d items", index, len(c.controlState.Items))
	}
	c.controlState.SelectedIndex = index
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
	if !c.eventsEnabled() {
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
