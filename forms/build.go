package forms

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/NetMoose/Golphi/ui"
)

type visualControl interface {
	ui.Component
	SetBounds(x, y, width, height int) error
	SetParent(ui.Container) error
}

type fileDialogControl interface {
	ui.Component
	SetOptions(ui.FileDialogOptions)
}

type controlKind struct {
	name      string
	container bool
	choice    bool
	linuxOnly bool
	new       func(ui.Component) visualControl
	newDialog func(*ui.Form) fileDialogControl
}

var kinds = []controlKind{
	{name: "Label", new: func(owner ui.Component) visualControl { return ui.NewLabel(owner) }},
	{name: "Edit", new: func(owner ui.Component) visualControl { return ui.NewEdit(owner) }},
	{name: "Button", new: func(owner ui.Component) visualControl { return ui.NewButton(owner) }},
	{name: "Panel", container: true, new: func(owner ui.Component) visualControl { return ui.NewPanel(owner) }},
	{name: "CheckBox", linuxOnly: true, new: func(owner ui.Component) visualControl { return ui.NewCheckBox(owner) }},
	{name: "ComboBox", choice: true, linuxOnly: true, new: func(owner ui.Component) visualControl { return ui.NewComboBox(owner) }},
	{name: "ListBox", choice: true, linuxOnly: true, new: func(owner ui.Component) visualControl { return ui.NewListBox(owner) }},
	{name: "Memo", linuxOnly: true, new: func(owner ui.Component) visualControl { return ui.NewMemo(owner) }},
	{name: "OpenDialog", newDialog: func(owner *ui.Form) fileDialogControl { return ui.NewOpenDialog(owner) }},
	{name: "SaveDialog", newDialog: func(owner *ui.Form) fileDialogControl { return ui.NewSaveDialog(owner) }},
}

// IsFileDialog reports whether kind names a nonvisual file dialog component.
func IsFileDialog(kind string) bool {
	def := findKind(kind)
	return def != nil && def.newDialog != nil
}

func findKind(name string) *controlKind {
	for i := range kinds {
		if kinds[i].name == name {
			return &kinds[i]
		}
	}
	return nil
}

// Kinds returns the supported control names in palette order.
func Kinds() []string {
	names := make([]string, len(kinds))
	for i, kind := range kinds {
		names[i] = kind.name
	}
	return names
}

// Build validates and builds the form without opening a native window. It
// returns the form and an index of its controls by their document IDs. Callers
// use the concrete control types to set handlers, then call Form.Run.
func (d *Document) Build() (*ui.Form, map[string]ui.Component, error) {
	if err := d.Validate(); err != nil {
		return nil, nil, err
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		for i, c := range d.Controls {
			if findKind(c.Kind).linuxOnly {
				return nil, nil, fmt.Errorf("controls[%d].kind: %s requires the Linux/amd64 GTK4 backend", i, c.Kind)
			}
		}
	}
	form := ui.NewForm()
	form.SetTitle(d.Title)
	form.SetClientSize(d.Width, d.Height)

	// Build in document order so sibling creation order is independent of
	// whether a parent appears before or after its children in the document.
	byID := make(map[string]ui.Component, len(d.Controls))
	for i, c := range d.Controls {
		kind := findKind(c.Kind)
		if kind.newDialog != nil {
			dialog := kind.newDialog(form)
			dialog.SetOptions(ui.FileDialogOptions{
				Title:      c.Text,
				FilterName: strings.Join(c.Patterns, ", "),
				Patterns:   c.Patterns,
			})
			byID[c.ID] = dialog
			continue
		}
		control := kind.new(form)
		control.SetBounds(c.X, c.Y, c.Width, c.Height)
		if textControl, ok := control.(interface{ SetText(string) }); ok {
			textControl.SetText(c.Text)
		}
		switch v := control.(type) {
		case *ui.CheckBox:
			if c.Checked != nil {
				v.SetChecked(*c.Checked)
			}
		case interface {
			SetItems([]string)
			SetSelectedIndex(int) error
		}:
			v.SetItems(c.Items)
			if c.SelectedIndex != nil {
				if err := v.SetSelectedIndex(*c.SelectedIndex); err != nil {
					form.Destroy()
					return nil, nil, fmt.Errorf("controls[%d].selectedIndex: %w", i, err)
				}
			}
		}
		byID[c.ID] = control
	}
	for i, c := range d.Controls {
		control, visual := byID[c.ID].(visualControl)
		if !visual {
			continue
		}
		var parent ui.Container = form
		if c.Parent != "" {
			parent = byID[c.Parent].(ui.Container)
		}
		if err := control.SetParent(parent); err != nil {
			form.Destroy()
			return nil, nil, fmt.Errorf("controls[%d].parent: %w", i, err)
		}
	}
	return form, byID, nil
}
