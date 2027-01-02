package ui

import (
	"errors"
	"fmt"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/layout"
)

// Anchors selects the parent edges whose distances should stay constant.
type Anchors uint8

const (
	AnchorLeft   Anchors = Anchors(layout.Left)
	AnchorTop    Anchors = Anchors(layout.Top)
	AnchorRight  Anchors = Anchors(layout.Right)
	AnchorBottom Anchors = Anchors(layout.Bottom)
)

type placement struct {
	constraints      layout.Constraints
	anchors          Anchors
	baseBounds       backend.Bounds
	baseContent      backend.Bounds
	align            Align
	request          backend.Bounds
	padding, margins layout.Insets
}

func (c *component) checkGeometry() {
	c.guardAlive()
	guardPreparationThread()
}

func (f *Form) checkWindowSetup() {
	f.checkGeometry()
	if f.started {
		panic("ui: window geometry can only be configured before first show")
	}
}

// SetClientSize sets the initial logical client size before the first show.
func (f *Form) SetClientSize(width, height int) {
	f.checkWindowSetup()
	if width <= 0 || height <= 0 || width < f.minimum.Width || height < f.minimum.Height {
		panic("ui: invalid client size")
	}
	publishGeometry(planGeometry(&f.component, backend.Bounds{Width: width, Height: height}), nil)
}

// ClientSize returns the current logical size excluding window decorations.
func (f *Form) ClientSize() (width, height int) {
	f.checkGeometry()
	return f.bounds.Width, f.bounds.Height
}

// SetResizable enables user resizing before the first show.
func (f *Form) SetResizable(enabled bool) {
	f.checkWindowSetup()
	f.resizable = enabled
}

// SetMinClientSize sets the minimum client size before the first show.
func (f *Form) SetMinClientSize(width, height int) {
	f.checkWindowSetup()
	if width <= 0 || height <= 0 || width > f.bounds.Width || height > f.bounds.Height {
		panic("ui: invalid minimum client size")
	}
	f.minimum = backend.Bounds{Width: width, Height: height}
}

// Bounds returns the logical rectangle relative to the visual parent.
func (c *visual) Bounds() (x, y, width, height int) {
	c.checkGeometry()
	b := c.bounds
	return b.X, b.Y, b.Width, b.Height
}

// Anchors returns the current edges, initially AnchorLeft | AnchorTop.
func (c *visual) Anchors() Anchors {
	c.checkGeometry()
	return c.anchors
}

// SetBounds replaces the complete manual rectangle in client coordinates.
func (c *visual) SetBounds(x, y, width, height int) error {
	c.checkGeometry()
	if x < 0 || y < 0 || width <= 0 || height <= 0 {
		panic("ui: bounds require nonnegative coordinates and positive size")
	}
	if err := c.checkLayoutState(); err != nil {
		return err
	}
	if c.align != AlignNone {
		return ErrLayoutManaged
	}
	return c.place(backend.Bounds{X: x, Y: y, Width: width, Height: height}, c.anchors)
}

type geometryField uint8

const (
	fieldLeft geometryField = iota
	fieldTop
	fieldWidth
	fieldHeight
)

func (c *visual) SetLeft(x int) error { return c.setField(fieldLeft, x) }

func (c *visual) SetTop(y int) error { return c.setField(fieldTop, y) }

func (c *visual) SetWidth(width int) error { return c.setField(fieldWidth, width) }

func (c *visual) SetHeight(height int) error { return c.setField(fieldHeight, height) }

func (c *visual) setField(field geometryField, v int) error {
	c.checkGeometry()
	if v < 0 || v == 0 && (field == fieldWidth || field == fieldHeight) {
		panic("ui: bounds require nonnegative coordinates and positive size")
	}
	if err := c.checkLayoutState(); err != nil {
		return err
	}
	if c.align != AlignNone {
		next := c.placement
		switch {
		case field == fieldWidth && (c.align == AlignLeft || c.align == AlignRight):
			next.request.Width = v
		case field == fieldHeight && (c.align == AlignTop || c.align == AlignBottom):
			next.request.Height = v
		default:
			return ErrLayoutManaged
		}
		return c.updatePlacement(next)
	}
	b := c.manualRequest()
	switch field {
	case fieldLeft:
		b.X = v
	case fieldTop:
		b.Y = v
	case fieldWidth:
		b.Width = v
	case fieldHeight:
		b.Height = v
	}
	return c.place(b, c.anchors)
}

// SetAnchors stores dormant flags when Align manages the rectangle.
func (c *visual) SetAnchors(a Anchors) error {
	c.checkGeometry()
	if a & ^(AnchorLeft|AnchorTop|AnchorRight|AnchorBottom) != 0 {
		panic("ui: unknown anchor")
	}
	if err := c.checkLayoutState(); err != nil {
		return err
	}
	if c.align != AlignNone {
		c.anchors = a
		return nil
	}
	request := c.manualRequest()
	if c.laidOut && a != c.anchors {
		// Changing anchors on a live control establishes a new baseline
		// without shifting the currently displayed rectangle.
		adjusted := c.constraints.ResolveContent(request, backend.Bounds{}, backend.Bounds{}, layout.Anchors(a))
		request.X += c.bounds.X - adjusted.X
		request.Y += c.bounds.Y - adjusted.Y
	}
	return c.place(request, a)
}

func (c *component) rebase() {
	c.baseContent = c.parentContent()
	if c.hidden {
		c.hiddenContent = c.baseContent
	}
}

func (c *visual) place(bounds backend.Bounds, a Anchors) error {
	content := c.parentContent()
	next := c.constraints.ResolveContent(bounds, content, content, layout.Anchors(a))
	if err := c.commitGeometry(planGeometry(&c.component, next)); err != nil {
		return err
	}
	c.baseBounds, c.anchors = bounds, a
	c.rebase()
	return nil
}

// Only the pure planning pass sees the proposed settings. Backend calls
// observe the previous state until every affected peer has accepted its part.
func (c *component) updatePlacement(next placement) error {
	root := c
	if c.parent != nil && next.padding == c.padding {
		root = c.parent.componentIdentity()
	}
	old := c.placement
	c.placement = next
	bounds := root.bounds
	if root == c && c.parent == nil && c.form == nil && !c.hidden {
		bounds = c.detachedBounds()
	}
	plan := planGeometry(root, bounds)
	c.placement = old
	if err := root.commitGeometry(plan); err != nil {
		return err
	}
	c.placement = next
	return nil
}

func (c *component) commitGeometry(steps []geometryStep) error {
	if c.attached() && c.ownerRoot().started {
		r, _ := c.runtime.(*application)
		if r == nil || r.peers[c] == 0 {
			return errors.New("ui: form runtime is unavailable")
		}
		return r.applyLayout(steps, nil)
	}
	publishGeometry(steps, nil)
	return nil
}

type geometryStep struct {
	c             *component
	old, next     backend.Bounds
	oldClip, clip *backend.Bounds
}

func intersect(a, b backend.Bounds) backend.Bounds {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return backend.Bounds{X: x, Y: y, Width: max(0, min(a.X+a.Width, b.X+b.Width)-x), Height: max(0, min(a.Y+a.Height, b.Y+b.Height)-y)}
}

// Translate the parent's visible area to child coordinates. Manual children
// keep their native theme sizing; their parent's host clips them.
func childArea(b backend.Bounds, clip *backend.Bounds) backend.Bounds {
	if clip == nil {
		return backend.Bounds{Width: b.Width, Height: b.Height}
	}
	a := *clip
	a.X -= b.X
	a.Y -= b.Y
	return a
}

func planGeometry(root *component, bounds backend.Bounds) []geometryStep {
	var steps []geometryStep
	area := bounds
	if root.parent != nil {
		area = root.parent.componentIdentity().visibleArea()
	}
	clip := root.clip
	if root.align == AlignNone {
		clip = root.manualClip(bounds, area)
	}
	planNode(&steps, root, bounds, clip, area, nil)
	return steps
}

func (c *component) visibleArea() backend.Bounds {
	if c.clip != nil || c.parent == nil {
		return childArea(c.bounds, c.clip)
	}
	area := intersect(c.bounds, c.parent.componentIdentity().visibleArea())
	return childArea(c.bounds, &area)
}

// The moving root retains manual coordinates and rebases only at commit.
func planNode(steps *[]geometryStep, c *component, b backend.Bounds, clip *backend.Bounds, parentArea backend.Bounds, moving *component) {
	if c.bounds != b || !sameClip(c.clip, clip) {
		*steps = append(*steps, geometryStep{c, c.bounds, b, c.clip, clip})
	}
	if len(c.layoutOrder) == 0 {
		return
	}
	visible := intersect(b, parentArea)
	if clip != nil {
		visible = *clip
	}
	area := childArea(b, &visible)
	content := layout.Content(b.Width, b.Height, c.padding)
	rest := content
	for _, clients := range []bool{false, true} {
		for _, child := range c.layoutOrder {
			if child.hidden || (child.align == AlignClient) != clients {
				continue
			}
			next := child.bounds
			var limit *backend.Bounds
			if child.align != AlignNone {
				var strip backend.Bounds
				next, strip, rest = child.constraints.Strip(rest, layout.Align(child.align), child.request.Width, child.request.Height, child.margins)
				clipped := intersect(strip, area)
				limit = &clipped
			} else {
				if child != moving {
					next = child.manualBounds(content)
				}
				limit = child.manualClip(next, area)
			}
			planNode(steps, child, next, limit, area, moving)
		}
	}
}

func sameClip(a, b *backend.Bounds) bool { return a == b || a != nil && b != nil && *a == *b }

func publishGeometry(steps []geometryStep, r *application) {
	for _, s := range steps {
		s.c.bounds, s.c.clip = s.next, s.clip
	}
	if r != nil {
		for _, s := range steps {
			if (s.c.kind == backend.Panel || s.c.form != nil) && r.peers[s.c] != 0 && !sameSize(s.old, s.next) {
				r.notifyResize(s.c, s.old, false)
			}
		}
	}
}

func (r *application) resizeClient(c *component, width, height int) {
	if c.form == nil || !c.form.resizable {
		return
	}
	if width <= 0 || height <= 0 {
		r.failLayout(errors.New("ui: invalid native client size"))
		return
	}
	if err := r.applyGeometry(c, backend.Bounds{Width: width, Height: height}); err != nil && !r.failed {
		// An externally resized window cannot be rolled back by the setter.
		r.failLayout(fmt.Errorf("ui: native client resize: %w", err))
	}
}

func (r *application) failLayout(err error) {
	r.failed = true
	r.stop()
	r.failures = append(r.failures, err)
	r.driver.Quit()
}

func (r *application) applyGeometry(root *component, bounds backend.Bounds) error {
	return r.applyLayout(planGeometry(root, bounds), nil)
}

// The final native operation runs after all bounds writes and before any
// logical publication. Undo it first on failure, then restore bounds in reverse.
func (r *application) applyLayout(steps []geometryStep, finish func() (func() error, error)) error {
	if err := r.writeLayout(steps, finish); err != nil {
		return err
	}
	publishGeometry(steps, r)
	return nil
}

func (r *application) writeLayout(steps []geometryStep, finish func() (func() error, error)) error {
	driver, ok := r.driver.(backend.Geometry)
	if !ok && (finish == nil || len(steps) > 0) {
		return errors.New("ui: backend does not support live geometry")
	}
	for _, s := range steps {
		if r.peers[s.c] == 0 {
			return errors.New("ui: geometry peer unavailable")
		}
	}
	r.treeChanging = true
	defer func() { r.treeChanging = false }()
	var restores []func() error
	write := func(s geometryStep, b backend.Bounds, clip *backend.Bounds) error {
		if s.oldClip != nil || s.clip != nil {
			return r.driver.(backend.Allocation).SetAllocation(r.peers[s.c], b, clip)
		}
		return driver.SetBounds(r.peers[s.c], b)
	}
	rollback := func(applied []geometryStep, cause, restore error) error {
		for i := len(applied) - 1; i >= 0; i-- {
			s := applied[i]
			if s.c.form == nil {
				restore = errors.Join(restore, write(s, s.old, s.oldClip))
			}
		}
		for i := len(restores) - 1; i >= 0; i-- {
			restore = errors.Join(restore, restores[i]())
		}
		if restore != nil {
			cause = errors.Join(cause, fmt.Errorf("ui: layout rollback: %w", restore))
			r.failLayout(cause)
		}
		return cause
	}
	for i, s := range steps {
		if s.c.form != nil {
			continue
		}
		if s.clip != nil || s.oldClip != nil {
			if _, ok := r.driver.(backend.Allocation); !ok {
				return rollback(steps[:i], errAllocationUnsupported, nil)
			}
			if d, ok := r.driver.(backend.AllocationFocus); ok && s.clip != nil && (s.clip.Width == 0 || s.clip.Height == 0) {
				undo, err := d.CaptureAllocationFocus(r.peers[s.c])
				if err != nil {
					return rollback(steps[:i], err, nil)
				}
				if undo != nil {
					restores = append(restores, undo)
				}
			}
		}
		err := write(s, s.next, s.clip)
		if r.failed {
			return errors.Join(err, errors.New("ui: geometry transaction aborted"))
		}
		if err != nil {
			// The failing operation may already have changed the peer.
			return rollback(steps[:i+1], err, nil)
		}
	}
	if finish != nil {
		undo, err := finish()
		if r.failed {
			if err != nil {
				return err
			}
			return errors.New("ui: layout transaction aborted")
		}
		if err != nil {
			var restore error
			if undo != nil {
				restore = undo()
			}
			return rollback(steps, err, restore)
		}
	}
	return nil
}

var errAllocationUnsupported = errors.New("ui: backend does not support aligned layout")

func (c *component) guardGeometryPreparation() {
	for p := c.parent; p != nil; p = p.componentIdentity().parent {
		if p.componentIdentity().started {
			panic("ui: geometry can only be configured before Run")
		}
	}
	if c.started || (c.owner != nil && c.owner.componentIdentity().started) || (c.parent != nil && c.parent.componentIdentity().started) {
		panic("ui: geometry can only be configured before Run")
	}
}

// ClientSize returns the full logical panel size, including clipped areas.
func (p *Panel) ClientSize() (width, height int) {
	_, _, width, height = p.Bounds()
	return
}
