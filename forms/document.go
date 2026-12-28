// Package forms reads and writes descriptions of Golphi forms. A document
// describes initial values, while application code supplies event handlers.
package forms

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/NetMoose/Golphi/ui"
)

// CurrentVersion is the newest document version supported by this package.
const CurrentVersion = 2

// ClientSize describes a logical client area without window decorations.
type ClientSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Document describes one form. The order of Controls is preserved when a
// document is saved and determines the order of siblings in the loaded form.
type Document struct {
	Version       int         `json:"version"`
	Title         string      `json:"title"`
	Width         int         `json:"width"`
	Height        int         `json:"height"`
	Resizable     bool        `json:"resizable,omitempty"`
	MinClientSize *ClientSize `json:"minClientSize,omitempty"`
	Controls      []Control   `json:"controls"`
}

// Control describes one component. For visual controls, Parent names a Panel
// by ID or is empty for the form. Bounds are relative to that parent in logical
// units. Items and SelectedIndex apply to ComboBox and ListBox. A nil
// SelectedIndex leaves the list unselected. A nil Checked means unchecked.
// For dialogs, Parent is empty, bounds are zero, Text is the title, and
// Patterns optionally filters filenames for file dialogs.
type Control struct {
	ID            string   `json:"id"`
	GoName        string   `json:"goName,omitempty"`
	Kind          string   `json:"kind"`
	Parent        string   `json:"parent,omitempty"`
	Text          string   `json:"text,omitempty"`
	X             int      `json:"x,omitempty"`
	Y             int      `json:"y,omitempty"`
	Width         int      `json:"width,omitempty"`
	Height        int      `json:"height,omitempty"`
	Checked       *bool    `json:"checked,omitempty"`
	Items         []string `json:"items,omitempty"`
	SelectedIndex *int     `json:"selectedIndex,omitempty"`
	// A nil slice means left and top. An empty array explicitly removes all anchors.
	Anchors       []string          `json:"anchors,omitzero"`
	Patterns      []string          `json:"patterns,omitempty"`
	Message       string            `json:"message,omitempty"`
	Detail        string            `json:"detail,omitempty"`
	MessageKind   ui.MessageKind    `json:"messageKind,omitempty"`
	Buttons       ui.MessageButtons `json:"buttons,omitempty"`
	DefaultButton ui.DialogResult   `json:"defaultButton,omitempty"`
}

func (c Control) messageOptions() ui.MessageDialogOptions {
	return ui.MessageDialogOptions{Title: c.Text, Message: c.Message, Detail: c.Detail, Kind: c.MessageKind, Buttons: c.Buttons, DefaultButton: c.DefaultButton}
}

// Read decodes and validates a single JSON form document.
func Read(r io.Reader) (*Document, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read form: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc Document
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("read form: %w", err)
	}
	if err := dec.Decode(new(json.RawMessage)); err == nil {
		return nil, errors.New("read form: expected a single JSON document")
	} else if err != io.EOF {
		return nil, fmt.Errorf("read form: %w", err)
	}
	if err := checkLayoutFields(data, doc.Version); err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return &doc, nil
}

// The standard decoder silently treats null as a missing value and false as
// the zero value. Neither should allow a v2-only field through a v1 reader.
func checkLayoutFields(data []byte, version int) error {
	var fields struct {
		Resizable     json.RawMessage
		MinClientSize json.RawMessage
		Controls      []struct{ Anchors json.RawMessage }
	}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	check := func(name string, field json.RawMessage) error {
		if field == nil {
			return nil
		}
		if version == 1 {
			return fmt.Errorf("%s: requires version 2", name)
		}
		if string(field) == "null" {
			return fmt.Errorf("%s: null is not permitted", name)
		}
		return nil
	}
	if err := check("resizable", fields.Resizable); err != nil {
		return err
	}
	if err := check("minClientSize", fields.MinClientSize); err != nil {
		return err
	}
	for i, c := range fields.Controls {
		if err := check("anchors", c.Anchors); err != nil {
			return fmt.Errorf("controls[%d].%w", i, err)
		}
	}
	return nil
}

// Write validates the document before writing JSON to w.
func (d *Document) Write(w io.Writer) error {
	if err := d.Validate(); err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(d); err != nil {
		return fmt.Errorf("write form: %w", err)
	}
	return nil
}

// Validate checks the document without creating Golphi components.
func (d *Document) Validate() error {
	if d == nil {
		return errors.New("form document is nil")
	}
	if d.Version != 1 && d.Version != CurrentVersion {
		return fmt.Errorf("version: unsupported form version %d (want 1 or %d)", d.Version, CurrentVersion)
	}
	if err := checkText(d.Title); err != nil {
		return fmt.Errorf("title: %w", err)
	}
	if err := checkSize(d.Width, d.Height); err != nil {
		return err
	}

	if d.Version == 1 && (d.Resizable || d.MinClientSize != nil) {
		return errors.New("resizable and minClientSize require version 2")
	}
	if m := d.MinClientSize; m != nil {
		if err := checkSize(m.Width, m.Height); err != nil {
			return fmt.Errorf("minClientSize: %w", err)
		}
		if m.Width > d.Width || m.Height > d.Height {
			return errors.New("minClientSize: exceeds initial client size")
		}
	}
	ids := make(map[string]int, len(d.Controls))
	for i, c := range d.Controls {
		if strings.TrimSpace(c.ID) == "" {
			return fmt.Errorf("controls[%d].id: expected a nonempty ID", i)
		}
		if err := checkText(c.ID); err != nil {
			return fmt.Errorf("controls[%d].id: %w", i, err)
		}
		if previous, ok := ids[c.ID]; ok {
			return fmt.Errorf("controls[%d].id: duplicate %q (already used by controls[%d])", i, c.ID, previous)
		}
		ids[c.ID] = i
		if d.Version == 1 && c.Kind == "MessageDialog" {
			return fmt.Errorf("controls[%d].kind: MessageDialog requires version 2", i)
		}
		if d.Version == 1 && c.Anchors != nil {
			return fmt.Errorf("controls[%d].anchors: requires version 2", i)
		}
		if err := c.validate(); err != nil {
			return fmt.Errorf("controls[%d].%w", i, err)
		}
	}
	if err := d.validateGoNames(false); err != nil {
		return err
	}
	return d.validateParents(ids)
}

func (c Control) validate() error {
	def := findKind(c.Kind)
	if def == nil {
		return fmt.Errorf("kind: unsupported control type %q", c.Kind)
	}
	if c.Anchors != nil {
		if IsDialog(c.Kind) {
			return fmt.Errorf("anchors: %s has no visual bounds", c.Kind)
		}
		if _, err := c.AnchorFlags(); err != nil {
			return err
		}
	}
	if (def.container || def.choice) && c.Text != "" {
		return fmt.Errorf("text: %s has no text property", c.Kind)
	}
	if err := checkText(c.Text); err != nil {
		return fmt.Errorf("text: %w", err)
	}
	if c.Checked != nil && c.Kind != "CheckBox" {
		return fmt.Errorf("checked: %s has no checked property", c.Kind)
	}
	if !def.choice && (c.Items != nil || c.SelectedIndex != nil) {
		return fmt.Errorf("items or selectedIndex: %s has no list properties", c.Kind)
	}
	for i, item := range c.Items {
		if err := checkText(item); err != nil {
			return fmt.Errorf("items[%d]: %w", i, err)
		}
	}
	if c.SelectedIndex != nil && (*c.SelectedIndex < 0 || *c.SelectedIndex >= len(c.Items)) {
		return fmt.Errorf("selectedIndex: %d is out of range for %d items", *c.SelectedIndex, len(c.Items))
	}
	if c.Kind != "MessageDialog" && (c.Message != "" || c.Detail != "" || c.MessageKind != 0 || c.Buttons != 0 || c.DefaultButton != 0) {
		return fmt.Errorf("message options: %s has no message properties", c.Kind)
	}
	if IsDialog(c.Kind) {
		if c.Parent != "" {
			return fmt.Errorf("parent: %s has no visual parent", c.Kind)
		}
		for _, bound := range []struct {
			name  string
			value int
		}{{"x", c.X}, {"y", c.Y}, {"width", c.Width}, {"height", c.Height}} {
			if bound.value != 0 {
				return fmt.Errorf("%s: must be zero for %s", bound.name, c.Kind)
			}
		}
		if c.Kind == "MessageDialog" {
			if c.Patterns != nil {
				return errors.New("patterns: MessageDialog has no filename patterns")
			}
			return c.messageOptions().Validate()
		}
		for i, pattern := range c.Patterns {
			if err := checkText(pattern); err != nil {
				return fmt.Errorf("patterns[%d]: %w", i, err)
			}
		}
		return nil
	}
	if c.Patterns != nil {
		return fmt.Errorf("patterns: %s has no filename patterns", c.Kind)
	}
	if c.X < 0 || c.X > math.MaxInt32 {
		return errors.New("x: must be a nonnegative signed 32-bit integer")
	}
	if c.Y < 0 || c.Y > math.MaxInt32 {
		return errors.New("y: must be a nonnegative signed 32-bit integer")
	}
	return checkSize(c.Width, c.Height)
}

func checkSize(width, height int) error {
	if width <= 0 || width > math.MaxInt32 {
		return errors.New("width: must be a positive signed 32-bit integer")
	}
	if height <= 0 || height > math.MaxInt32 {
		return errors.New("height: must be a positive signed 32-bit integer")
	}
	return nil
}

func checkText(s string) error {
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return errors.New("must be valid UTF-8 without NUL")
	}
	return nil
}

func (d *Document) validateParents(ids map[string]int) error {
	const form = -1
	parents := make([]int, len(d.Controls))
	for i, c := range d.Controls {
		if c.Parent == "" {
			parents[i] = form
			continue
		}
		parent, ok := ids[c.Parent]
		if !ok {
			return fmt.Errorf("controls[%d].parent: no control with ID %q", i, c.Parent)
		}
		if !findKind(d.Controls[parent].Kind).container {
			return fmt.Errorf("controls[%d].parent: %q is not a Panel", i, c.Parent)
		}
		parents[i] = parent
	}

	// Mark paths that reach the form or a previously verified path. A repeated
	// node on the current path means these controls cannot reach the form.
	const (
		unvisited = iota
		visiting
		verified
	)
	state := make([]int, len(parents))
	for i := range parents {
		current := i
		for current != form && state[current] == unvisited {
			state[current] = visiting
			current = parents[current]
		}
		if current != form && state[current] == visiting {
			return fmt.Errorf("controls[%d].parent: cycle involving %q", current, d.Controls[current].ID)
		}
		for current = i; current != form && state[current] == visiting; current = parents[current] {
			state[current] = verified
		}
	}
	return nil
}
