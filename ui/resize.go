package ui

import "github.com/NetMoose/Golphi/internal/backend"

type notification struct {
	run    func() bool
	resize *resizeNotice
}

type resizeState struct {
	onResize      func()
	pendingResize *resizeNotice
}

// Identity distinguishes a new interval from a canceled slot in the snapshot.
type resizeNotice struct {
	target  *component
	before  backend.Bounds
	initial bool
}

// SetOnResize replaces the form's deferred layout handler. nil cancels pending delivery.
func (f *Form) SetOnResize(fn func()) { f.setOnResize(fn) }

// SetOnResize replaces the panel's deferred layout handler. nil cancels pending delivery.
func (p *Panel) SetOnResize(fn func()) { p.setOnResize(fn) }

func (c *component) setOnResize(fn func()) {
	c.guardAlive()
	guardPreparationThread()
	c.onResize = fn
	if fn == nil {
		c.pendingResize = nil
	}
}

func (r *application) cancelResize(c *component) { c.pendingResize = nil }

func (r *application) notifyResize(c *component, old backend.Bounds, initial bool) {
	if c.onResize == nil || (!initial && sameSize(old, c.bounds)) {
		return
	}
	if n := c.pendingResize; n != nil {
		// An attachment can resize a panel before its initial notice is
		// queued. This first delivery cannot be cancelled by a round trip.
		n.initial = n.initial || initial
		if !n.initial && sameSize(n.before, c.bounds) {
			r.cancelResize(c)
		}
		return
	}
	n := &resizeNotice{target: c, before: old, initial: initial}
	c.pendingResize = n
	r.notifications = append(r.notifications, notification{resize: n, run: func() bool {
		if c.pendingResize != n {
			return false
		}
		c.pendingResize = nil
		if !c.eventsEnabled() || c.onResize == nil {
			return false
		}
		r.call(c.onResize)
		return true
	}})
}

func sameSize(a, b backend.Bounds) bool { return a.Width == b.Width && a.Height == b.Height }

// Only exchange resize slots in the snapshot. Other notifications and
// work appended inside a callback retain their positions across turn boundaries.
func (d *eventDispatcher) orderResize(remaining int) {
	slots := d.notifications[:remaining]
	if slots[0].resize == nil {
		return
	}
	best := -1
	for i := range slots {
		n := slots[i].resize
		if n != nil && n.target.pendingResize == n && (best < 0 || precedes(n.target, slots[best].resize.target)) {
			best = i
		}
	}
	if best > 0 {
		slots[0], slots[best] = slots[best], slots[0]
	}
}

// Compare paths in the current visual tree. Ancestors come first, then
// siblings in creation order, independently of layout and Z-order.
func precedes(a, b *component) bool {
	depth := func(c *component) int {
		n := 0
		for c.parent != nil {
			c = c.parent.componentIdentity()
			n++
		}
		return n
	}
	diff := depth(a) - depth(b)
	for range diff {
		a = a.parent.componentIdentity()
	}
	for range -diff {
		b = b.parent.componentIdentity()
	}
	if a == b {
		return diff < 0
	}
	for a.parent != b.parent {
		a, b = a.parent.componentIdentity(), b.parent.componentIdentity()
	}
	return a.order < b.order
}
