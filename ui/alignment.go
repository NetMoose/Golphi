package ui

import (
	"errors"
	"reflect"
	"slices"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/layout"
)

// Align selects manual placement, an edge strip or the shared remainder.
type Align uint8

const (
	AlignNone   Align = Align(layout.AlignNone)
	AlignTop    Align = Align(layout.AlignTop)
	AlignBottom Align = Align(layout.AlignBottom)
	AlignLeft   Align = Align(layout.AlignLeft)
	AlignRight  Align = Align(layout.AlignRight)
	AlignClient Align = Align(layout.AlignClient)
)

// ErrLayoutManaged means the requested property is controlled by Align.
var ErrLayoutManaged = errors.New("ui: geometry managed by layout")

func (c *visual) Align() Align { c.checkGeometry(); return c.align }

func (c *visual) Left() int { c.checkGeometry(); return c.bounds.X }

func (c *visual) Top() int { c.checkGeometry(); return c.bounds.Y }

func (c *visual) Width() int { c.checkGeometry(); return c.bounds.Width }

func (c *visual) Height() int { c.checkGeometry(); return c.bounds.Height }

func (c *component) checkLayoutState() error {
	if c.ownerRoot().closing {
		return errClosing
	}
	if r, ok := c.runtime.(*application); ok && !r.eventsRunning() {
		return errors.New("ui: geometry transaction unavailable")
	}
	return nil
}

// SetAlign keeps anchors dormant until returning to manual placement.
func (c *visual) SetAlign(a Align) error {
	c.checkGeometry()
	if a > AlignClient {
		panic("ui: unknown alignment")
	}
	if err := c.checkLayoutState(); err != nil {
		return err
	}
	if a == c.align {
		return nil
	}
	next := c.placement
	next.align = a
	if c.align == AlignNone {
		next.request = c.manualRequest()
	}
	if a == AlignNone {
		next.baseBounds = c.bounds
		next.baseContent = c.parentContent()
	}
	return c.updatePlacement(next)
}

func insets(l, t, r, b int) layout.Insets {
	v := layout.Insets{Left: l, Top: t, Right: r, Bottom: b}
	if !v.Valid() {
		panic("ui: negative inset")
	}
	return v
}

func (c *visual) Margins() (left, top, right, bottom int) {
	c.checkGeometry()
	m := c.margins
	return m.Left, m.Top, m.Right, m.Bottom
}

func (c *visual) SetMargins(left, top, right, bottom int) error {
	c.checkGeometry()
	next := c.placement
	next.margins = insets(left, top, right, bottom)
	if err := c.checkLayoutState(); err != nil {
		return err
	}
	return c.updatePlacement(next)
}

func (c *component) content() backend.Bounds {
	return layout.Content(c.bounds.Width, c.bounds.Height, c.padding)
}

func (c *component) parentContent() backend.Bounds {
	if c.parent == nil {
		return backend.Bounds{}
	}
	return c.parent.componentIdentity().content()
}

func (c *component) contentRect() (x, y, width, height int) {
	c.checkGeometry()
	b := c.content()
	return b.X, b.Y, b.Width, b.Height
}

func (c *component) getPadding() (left, top, right, bottom int) {
	c.checkGeometry()
	p := c.padding
	return p.Left, p.Top, p.Right, p.Bottom
}

func (c *component) setPadding(l, t, r, b int) error {
	c.checkGeometry()
	next := c.placement
	next.padding = insets(l, t, r, b)
	if err := c.checkLayoutState(); err != nil {
		return err
	}
	return c.updatePlacement(next)
}

func (f *Form) ContentRect() (x, y, width, height int) { return f.contentRect() }

func (p *Panel) ContentRect() (x, y, width, height int) { return p.contentRect() }

func (f *Form) Padding() (left, top, right, bottom int) { return f.getPadding() }

func (p *Panel) Padding() (left, top, right, bottom int) { return p.getPadding() }

func (f *Form) SetPadding(left, top, right, bottom int) error {
	return f.setPadding(left, top, right, bottom)
}

func (p *Panel) SetPadding(left, top, right, bottom int) error {
	return p.setPadding(left, top, right, bottom)
}

// LayoutIndex is the independent strip order, or -1 without a parent.
func (c *visual) LayoutIndex() int {
	c.checkGeometry()
	if c.parent == nil {
		return -1
	}
	return slices.Index(c.parent.componentIdentity().layoutOrder, &c.component)
}

func (c *visual) SetLayoutIndex(index int) error {
	from := c.LayoutIndex()
	if err := c.checkLayoutState(); err != nil {
		return err
	}
	if from < 0 || index < 0 || index >= len(c.parent.componentIdentity().layoutOrder) {
		return ErrIndexOutOfRange
	}
	if from == index {
		return nil
	}
	p := c.parent.componentIdentity()
	old := p.layoutOrder
	next := slices.Delete(slices.Clone(old), from, from+1)
	next = slices.Insert(next, index, &c.component)
	p.layoutOrder = next
	plan := planGeometry(p, p.bounds)
	p.layoutOrder = old
	if err := p.commitGeometry(plan); err != nil {
		return err
	}
	p.layoutOrder = next
	return nil
}

func (c *visual) LayoutBefore(other Control) error { return c.layoutRelative(other, false) }

func (c *visual) LayoutAfter(other Control) error { return c.layoutRelative(other, true) }

func (c *visual) layoutRelative(other Control, after bool) error {
	from := c.LayoutIndex()
	if from < 0 || other == nil || reflect.ValueOf(other).IsNil() || other.Destroyed() || other.componentIdentity() == &c.component || other.Parent() != c.parent {
		return errors.New("ui: expected a distinct live sibling")
	}
	index := other.LayoutIndex()
	if from < index {
		index--
	}
	if after {
		index++
	}
	return c.SetLayoutIndex(index)
}
