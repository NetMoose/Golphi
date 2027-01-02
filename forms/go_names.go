package forms

import (
	"errors"
	"fmt"
	"go/token"
	"reflect"
	"strconv"

	"github.com/NetMoose/Golphi/ui"
)

// AssignGoNames fills missing names with the first free names of the form
// KindN in document order. It retains existing names, including ones assigned
// to controls later in the document, and reports whether it changed the form.
func (d *Document) AssignGoNames() bool {
	if d == nil {
		return false
	}
	used := make(map[string]bool, len(d.Controls))
	for _, c := range d.Controls {
		if c.GoName != "" {
			used[c.GoName] = true
		}
	}
	next := make(map[string]int)
	changed := false
	for i := range d.Controls {
		c := &d.Controls[i]
		if c.GoName != "" || findKind(c.Kind) == nil {
			continue
		}
		for n := next[c.Kind] + 1; ; n++ {
			name := c.Kind + strconv.Itoa(n)
			if used[name] || reservedGoName(name) {
				continue
			}
			c.GoName = name
			used[name] = true
			next[c.Kind] = n
			changed = true
			break
		}
	}
	return changed
}

// ValidateGoNames checks that all controls can be exposed as distinct fields
// on a generated form. Legacy documents without names can still be read and
// built; use AssignGoNames before saving them for generation.
func (d *Document) ValidateGoNames() error {
	if d == nil {
		return errors.New("form document is nil")
	}
	return d.validateGoNames(true)
}

func (d *Document) validateGoNames(required bool) error {
	used := make(map[string]string, len(d.Controls))
	for i, c := range d.Controls {
		name := c.GoName
		switch {
		case name == "" && !required:
			continue
		case name == "":
			return fmt.Errorf("controls[%d].goName: control %q needs a Go field name", i, c.ID)
		case !token.IsIdentifier(name) || !token.IsExported(name):
			return fmt.Errorf("controls[%d].goName: control %q field %q must be an exported Go identifier", i, c.ID, name)
		case reservedGoName(name):
			// Existing documents may predate enumeration. Keep them readable
			// and runnable, but require a rename before regenerating bindings.
			if !required && (name == "Control" || name == "Controls" || name == "ControlCount") {
				break
			}
			return fmt.Errorf("controls[%d].goName: control %q field %q conflicts with the generated form API", i, c.ID, name)
		}
		if previous, ok := used[name]; ok {
			return fmt.Errorf("controls[%d].goName: control %q field %q is already assigned to control %q", i, c.ID, name, previous)
		}
		used[name] = c.ID
	}
	return nil
}

func reservedGoName(name string) bool {
	_, method := reflect.TypeFor[*ui.Form]().MethodByName(name)
	// Keep the former Form.Parent name reserved for older generated forms.
	return name == "Form" || name == "Parent" || method
}
