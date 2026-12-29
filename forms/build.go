package forms

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/NetMoose/Golphi/ui"
)

type fileDialogControl interface {
	ui.Component
	SetOptions(ui.FileDialogOptions)
}

type controlKind struct {
	name      string
	container bool
	choice    bool
	linuxOnly bool
	new       func(ui.Component) ui.Control
	newDialog func(*ui.Form) fileDialogControl
}

var kinds = []controlKind{
	{name: "Label", new: func(owner ui.Component) ui.Control { return ui.NewLabel(owner) }},
	{name: "Edit", new: func(owner ui.Component) ui.Control { return ui.NewEdit(owner) }},
	{name: "Button", new: func(owner ui.Component) ui.Control { return ui.NewButton(owner) }},
	{name: "Panel", container: true, new: func(owner ui.Component) ui.Control { return ui.NewPanel(owner) }},
	{name: "CheckBox", linuxOnly: true, new: func(owner ui.Component) ui.Control { return ui.NewCheckBox(owner) }},
	{name: "ComboBox", choice: true, linuxOnly: true, new: func(owner ui.Component) ui.Control { return ui.NewComboBox(owner) }},
	{name: "ListBox", choice: true, linuxOnly: true, new: func(owner ui.Component) ui.Control { return ui.NewListBox(owner) }},
	{name: "Memo", linuxOnly: true, new: func(owner ui.Component) ui.Control { return ui.NewMemo(owner) }},
	{name: "OpenDialog", newDialog: func(owner *ui.Form) fileDialogControl { return ui.NewOpenDialog(owner) }},
	{name: "SaveDialog", newDialog: func(owner *ui.Form) fileDialogControl { return ui.NewSaveDialog(owner) }},
	{name: "MessageDialog"},
}

// IsDialog reports whether kind is a nonvisual dialog owned by the form.
func IsDialog(kind string) bool { return kind == "MessageDialog" || IsFileDialog(kind) }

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

// AnchorFlags resolves the default edges and rejects duplicate or unknown names.
func (c Control) AnchorFlags() (ui.Anchors, error) {
	if c.Anchors == nil {
		return ui.AnchorLeft | ui.AnchorTop, nil
	}
	var flags ui.Anchors
	for i, name := range c.Anchors {
		var edge ui.Anchors
		switch name {
		case "left":
			edge = ui.AnchorLeft
		case "top":
			edge = ui.AnchorTop
		case "right":
			edge = ui.AnchorRight
		case "bottom":
			edge = ui.AnchorBottom
		default:
			return 0, fmt.Errorf("anchors[%d]: unknown edge %q", i, name)
		}
		if flags&edge != 0 {
			return 0, fmt.Errorf("anchors[%d]: duplicate edge %q", i, name)
		}
		flags |= edge
	}
	return flags, nil
}

// Build validates and builds the form without opening a native window. It
// returns the form and an index of controls and dialogs by document ID.
// Assert ui.Control before accessing a visual parent or geometry.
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
	form.SetResizable(d.Resizable)
	if m := d.MinClientSize; m != nil {
		form.SetMinClientSize(m.Width, m.Height)
	}

	// Build in document order so sibling creation order is independent of
	// whether a parent appears before or after its children in the document.
	byID := make(map[string]ui.Component, len(d.Controls))
	for i, c := range d.Controls {
		kind := findKind(c.Kind)
		if c.Kind == "MessageDialog" {
			dialog := ui.NewMessageDialog(form)
			dialog.SetOptions(c.messageOptions())
			byID[c.ID] = dialog
			continue
		}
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
		if err := control.SetBounds(c.X, c.Y, c.Width, c.Height); err != nil {
			form.Destroy()
			return nil, nil, fmt.Errorf("controls[%d].bounds: %w", i, err)
		}
		flags, _ := c.AnchorFlags() // validated above
		if err := control.SetAnchors(flags); err != nil {
			form.Destroy()
			return nil, nil, fmt.Errorf("controls[%d].anchors: %w", i, err)
		}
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
		control, visual := byID[c.ID].(ui.Control)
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
