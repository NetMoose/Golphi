package ui

import (
	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/layout"
)

// Constraints limits logical control sizes, excluding margins.
// Zero disables the corresponding limit. Dimensions are always at least one.
type Constraints struct{ MinWidth, MinHeight, MaxWidth, MaxHeight int }

// Justify positions a constrained size within a stretched interval.
type Justify uint8

const (
	JustifyStart  Justify = Justify(layout.JustifyStart)
	JustifyCenter Justify = Justify(layout.JustifyCenter)
	JustifyEnd    Justify = Justify(layout.JustifyEnd)
)

// Constraints returns a copy of the current logical limits.
func (c *visual) Constraints() Constraints {
	c.checkGeometry()
	return Constraints(c.constraints.Limits)
}

// SetConstraints changes all four limits without overwriting the requested size.
func (c *visual) SetConstraints(limits Constraints) error {
	c.checkGeometry()
	valid := func(lo, hi int) bool { return lo >= 0 && (hi == 0 || hi >= lo) }
	if !valid(limits.MinWidth, limits.MaxWidth) || !valid(limits.MinHeight, limits.MaxHeight) {
		panic("ui: invalid constraints")
	}
	next := c.constraints
	next.Limits = layout.Limits(limits)
	return c.constrain(next)
}

func (c *visual) HorizontalAlignment() Justify {
	c.checkGeometry()
	return Justify(c.constraints.Horizontal)
}

func (c *visual) VerticalAlignment() Justify {
	c.checkGeometry()
	return Justify(c.constraints.Vertical)
}

func (c *visual) SetHorizontalAlignment(j Justify) error {
	c.checkGeometry()
	next := c.constraints
	next.Horizontal = layout.Justify(j)
	return c.constrain(next)
}

func (c *visual) SetVerticalAlignment(j Justify) error {
	c.checkGeometry()
	next := c.constraints
	next.Vertical = layout.Justify(j)
	return c.constrain(next)
}

func (c *visual) constrain(limits layout.Constraints) error {
	if limits.Horizontal > layout.JustifyEnd || limits.Vertical > layout.JustifyEnd {
		panic("ui: invalid justification")
	}
	if err := c.checkLayoutState(); err != nil {
		return err
	}
	if c.constraints == limits {
		return nil
	}
	next := c.placement
	next.constraints = limits
	return c.updatePlacement(next)
}

// Until first presentation, the final parent content defines the baseline.
// A live manual edit starts from the unconstrained request at the last effective parent size.
func (c *component) manualRequest() backend.Bounds {
	if !c.laidOut || c.parent == nil {
		return c.baseBounds
	}
	content := c.parentContent()
	if c.hidden {
		content = c.hiddenContent
	}
	return layout.DesiredContent(c.baseBounds, c.baseContent, content, layout.Anchors(c.anchors))
}

func (c *component) manualBounds(content backend.Bounds) backend.Bounds {
	base := c.baseContent
	if !c.laidOut || c.parent == nil {
		base = content
	}
	return c.constraints.ResolveContent(c.baseBounds, base, content, layout.Anchors(c.anchors))
}

// Preserve theme sizing for legacy controls. Explicit limits clip the native
// widget to the actual rectangle and its ancestors, never to anchor distances.
func (c *component) manualClip(bounds, area backend.Bounds) *backend.Bounds {
	if c.constraints.Limits == (layout.Limits{}) {
		return nil
	}
	clip := intersect(bounds, area)
	return &clip
}

func (c *component) detachedBounds() backend.Bounds {
	if c.align == AlignNone {
		return c.manualBounds(backend.Bounds{})
	}
	return c.constraints.ResolveContent(c.request, backend.Bounds{}, backend.Bounds{}, 0)
}
