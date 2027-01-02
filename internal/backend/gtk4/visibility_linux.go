//go:build linux && amd64

package gtk4

import (
	"errors"

	"github.com/NetMoose/Golphi/internal/backend"
)

var _ backend.ControlVisibility = (*driver)(nil)

// A hidden window does not change the visibility of its controls.
func (d *driver) controlsVisible(p *peer) bool {
	for ; p != nil && p.kind != backend.Form; p = d.peers[p.parent] {
		if d.api.getVisible(p.handle) == 0 || p.emptyClip() {
			return false
		}
	}
	return true
}

func (d *driver) SetControlVisible(id backend.Peer, visible bool) (func() error, error) {
	if !d.ready || d.closed || d.fenced {
		return nil, errors.New("GTK visibility unavailable or nested")
	}
	p, err := d.lookup(id)
	if err != nil {
		return nil, err
	}
	form := d.form(p)
	if form == nil || p.kind == backend.Form {
		return nil, errors.New("GTK visibility requires an attached control")
	}
	a := &d.api
	old := a.getVisible(p.handle)
	if (old != 0) == visible {
		return nil, nil
	}
	focus := a.windowFocus(form.handle)
	rollback := func() error {
		d.fenced = true
		defer func() { d.fenced = false }()
		d.setLocalVisibility(p, old)
		if a.windowFocus(form.handle) != focus {
			a.setFocus(form.handle, focus)
		}
		if a.getVisible(p.handle) != old || a.windowFocus(form.handle) != focus {
			return errors.New("GTK visibility or focus restoration failed")
		}
		return nil
	}

	d.fenced = true
	defer func() { d.fenced = false }()
	// GtkEntry delegates input to a nested GtkText. Clear the actual window
	// focus before unmapping its ancestor, so showing it cannot reclaim focus.
	inside := !visible && d.descendant(focus, p.handle)
	if inside {
		a.setFocus(form.handle, 0)
	}
	var value int32
	if visible {
		value = 1
	}
	d.setLocalVisibility(p, value)
	if (a.getVisible(p.handle) != 0) != visible {
		return rollback, errors.New("GTK control visibility mismatch")
	}
	current := a.windowFocus(form.handle)
	if (inside && d.descendant(current, p.handle)) || (!inside && current != focus) {
		return rollback, errors.New("GTK control focus mismatch")
	}
	return nil, nil
}

// The widget's visible flag stores local visibility. The host additionally
// excludes an empty allocation, including GTK picks exactly at its origin.
func (d *driver) setLocalVisibility(p *peer, visible int32) {
	d.api.visible(p.handle, visible)
	d.syncHost(p)
}

func (d *driver) syncHost(p *peer) {
	visible := d.api.getVisible(p.handle)
	if p.emptyClip() {
		// Unmapping alone may leave a focused descendant active.
		if form := d.form(p); form != nil && d.descendant(d.api.windowFocus(form.handle), p.handle) {
			d.api.setFocus(form.handle, 0)
		}
		visible = 0
	}
	d.api.visible(p.host, visible)
}

func (d *driver) CaptureAllocationFocus(id backend.Peer) (func() error, error) {
	p, err := d.lookup(id)
	if err != nil {
		return nil, err
	}
	f := d.form(p)
	if f == nil {
		return nil, errors.New("GTK allocation requires an attached control")
	}
	focus := d.api.windowFocus(f.handle)
	if !d.descendant(focus, p.handle) {
		return nil, nil
	}
	// Returning focus to GtkText selects all. Reuse tree rollback's
	// selection restoration, including the direction of the selection.
	tx := treeTransaction{d: d, form: f.handle, focus: focus}
	for id, q := range d.peers {
		if q.kind == backend.Edit && d.descendant(focus, q.handle) {
			s, err := d.SnapshotInput(id)
			if err != nil {
				return nil, err
			}
			tx.inputs = map[backend.Peer]backend.InputState{id: s}
			break
		}
	}
	return func() error {
		previous := d.fenced
		d.fenced = true
		defer func() { d.fenced = previous }()
		if err := tx.restoreFocus(nil); err != nil {
			return err
		}
		return tx.restoreInput()
	}, nil
}
