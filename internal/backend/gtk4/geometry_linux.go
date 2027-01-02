//go:build linux && amd64

package gtk4

import (
	"errors"

	"github.com/NetMoose/Golphi/internal/backend"
)

// SetBounds updates the existing widget without reparenting it or changing focus.
func (d *driver) SetBounds(id backend.Peer, b backend.Bounds) error {
	p, err := d.lookup(id)
	if err != nil {
		return err
	}
	parent := d.peers[p.parent]
	if parent == nil || parent.fixed == 0 || d.api.widgetParent(p.handle) != parent.fixed {
		return errors.New("GTK geometry requires a child of a fixed container")
	}
	if err := validDimensions(b); err != nil {
		return err
	}
	if p.bounds.Width != b.Width || p.bounds.Height != b.Height {
		d.api.size(p.handle, int32(b.Width), int32(b.Height))
	}
	if p.bounds.X != b.X || p.bounds.Y != b.Y {
		d.api.move(parent.fixed, p.handle, float64(b.X), float64(b.Y))
	}
	p.bounds = b
	return nil
}

// Observe the completed GTK allocation after each main-context iteration.
// Running outside GTK layout avoids re-entering allocation while resizing
// children and needs neither a timer nor a perpetual frame-clock callback.
func (d *driver) deliverClientSizes() {
	for id, p := range d.resizable {
		if d.quit || d.fenced || d.failure != nil {
			return
		}
		if d.api.mapped(p.client) == 0 {
			continue
		}
		w, h := int(d.api.width(p.client)), int(d.api.height(p.client))
		if w <= 0 || h <= 0 || (w == p.bounds.Width && h == p.bounds.Height) {
			continue
		}
		p.bounds = backend.Bounds{Width: w, Height: h}
		if d.callbacks.Event != nil {
			if failure := backend.Capture(func() {
				d.callbacks.Event(backend.Event{Kind: backend.ClientResize, Peer: id, Generation: p.generation, Bounds: p.bounds})
			}); failure != nil {
				d.latch(failure)
			}
		}
	}
}

// SetSiblingOrder reorders the outer widget in place. Keeping the same
// GtkFixed parent preserves the layout child, focus and signal bindings.
func (d *driver) SetSiblingOrder(id, before backend.Peer) error {
	p, err := d.lookup(id)
	if err != nil {
		return err
	}
	parent := d.peers[p.parent]
	if parent == nil || parent.fixed == 0 || d.api.widgetParent(p.handle) != parent.fixed {
		return errors.New("GTK stacking requires a child of a fixed container")
	}
	var next uintptr
	if before != 0 {
		sibling, err := d.lookup(before)
		if err != nil {
			return err
		}
		if sibling == p || sibling.parent != p.parent || d.api.widgetParent(sibling.handle) != parent.fixed {
			return errors.New("GTK stacking requires distinct siblings")
		}
		next = sibling.handle
	}
	if d.api.nextSibling(p.handle) != next {
		d.api.insertBefore(p.handle, parent.fixed, next)
		if d.api.nextSibling(p.handle) != next {
			return errors.New("GTK sibling order mismatch")
		}
	}
	return nil
}
