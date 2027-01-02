//go:build linux && amd64

package gtk4

import (
	"errors"

	"github.com/NetMoose/Golphi/internal/backend"
)

var _ backend.Allocation = (*driver)(nil)
var _ backend.AllocationFocus = (*driver)(nil)

func validAllocation(b backend.Bounds, clip *backend.Bounds) error {
	if clip != nil && (clip.Width < 0 || clip.Height < 0 || clip.Width > 1<<31-1 || clip.Height > 1<<31-1) {
		return errors.New("GTK clip dimensions outside signed 32-bit range")
	}
	return validDimensions(b)
}

func (p *peer) emptyClip() bool {
	return p.clip != nil && (p.clip.Width == 0 || p.clip.Height == 0)
}

func (p *peer) outerBounds() backend.Bounds {
	if p.clip != nil {
		return *p.clip
	}
	return p.bounds
}

// The overlay clips pixels, and GTK_OVERFLOW_HIDDEN on the host also
// confines native picking. A nil clip lets legacy controls overflow their
// requested size when the theme requires a larger minimum.
func (d *driver) place(p, parent *peer, b backend.Bounds, clip *backend.Bounds) {
	a := &d.api
	p.bounds = b
	p.clip = nil
	var constrained int32
	if clip != nil {
		c := *clip
		p.clip = &c
		constrained = 1
	}
	r := p.outerBounds()
	a.overlayClip(p.host, p.layer, constrained)
	a.overflow(p.host, constrained)
	a.size(p.handle, int32(b.Width), int32(b.Height))
	a.move(p.layer, p.handle, float64(b.X-r.X), float64(b.Y-r.Y))
	a.size(p.host, int32(r.Width), int32(r.Height))
	a.move(parent.fixed, p.host, float64(r.X), float64(r.Y))
	d.syncHost(p)
}

func (d *driver) SetBounds(id backend.Peer, b backend.Bounds) error {
	return d.SetAllocation(id, b, nil)
}

func (d *driver) SetAllocation(id backend.Peer, b backend.Bounds, clip *backend.Bounds) error {
	p, err := d.lookup(id)
	if err != nil {
		return err
	}
	parent := d.peers[p.parent]
	if parent == nil || parent.fixed == 0 || d.api.widgetParent(p.host) != parent.fixed {
		return errors.New("GTK geometry requires a child of a fixed container")
	}
	if err := validAllocation(b, clip); err != nil {
		return err
	}
	previous := d.fenced
	d.fenced = true
	defer func() { d.fenced = previous }()
	d.place(p, parent, b, clip)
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
	if parent == nil || parent.fixed == 0 || d.api.widgetParent(p.host) != parent.fixed {
		return errors.New("GTK stacking requires a child of a fixed container")
	}
	var next uintptr
	if before != 0 {
		sibling, err := d.lookup(before)
		if err != nil {
			return err
		}
		if sibling == p || sibling.parent != p.parent || d.api.widgetParent(sibling.host) != parent.fixed {
			return errors.New("GTK stacking requires distinct siblings")
		}
		next = sibling.host
	}
	if d.api.nextSibling(p.host) != next {
		d.api.insertBefore(p.host, parent.fixed, next)
		if d.api.nextSibling(p.host) != next {
			return errors.New("GTK sibling order mismatch")
		}
	}
	return nil
}
