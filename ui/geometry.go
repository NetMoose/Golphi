package ui

import (
	"errors"
	"fmt"
	"slices"
	"sort"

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
	anchors                   Anchors
	baseBounds                backend.Bounds
	parentWidth, parentHeight int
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
	f.bounds = backend.Bounds{Width: width, Height: height}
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

// SetBounds sets the local rectangle and rebases anchors at the current parent size.
// The native theme may impose a larger physical size.
func (c *visual) SetBounds(x, y, width, height int) error {
	c.checkGeometry()
	if x < 0 || y < 0 || width <= 0 || height <= 0 {
		panic("ui: bounds require nonnegative coordinates and positive size")
	}
	return c.place(backend.Bounds{X: x, Y: y, Width: width, Height: height}, c.anchors)
}

// SetAnchors rebases the current rectangle without moving the control.
func (c *visual) SetAnchors(a Anchors) error {
	c.checkGeometry()
	if a & ^(AnchorLeft|AnchorTop|AnchorRight|AnchorBottom) != 0 {
		panic("ui: unknown anchor")
	}
	return c.place(c.bounds, a)
}

func (c *component) rebase() {
	c.baseBounds = c.bounds
	if c.parent != nil {
		p := c.parent.componentIdentity().bounds
		c.parentWidth, c.parentHeight = p.Width, p.Height
	}
}

func (c *visual) place(bounds backend.Bounds, a Anchors) error {
	if c.ownerRoot().closing {
		return errClosing
	}
	r, _ := c.runtime.(*application)
	if r != nil && !r.eventsRunning() {
		return errors.New("ui: geometry transaction unavailable")
	}
	if c.attached() && c.ownerRoot().started {
		if r == nil || r.peers[&c.component] == 0 {
			return errors.New("ui: form runtime is unavailable")
		}
		if err := r.applyGeometry(&c.component, bounds); err != nil {
			return err
		}
	} else {
		// Before first attachment use the final prepared tree, irrespective of
		// setter order. Already materialized descendants retain their bases.
		for _, step := range planGeometry(&c.component, bounds) {
			step.c.bounds = step.next
		}
	}
	c.anchors = a
	c.rebase()
	return nil
}

// Layout uses creation order without reordering the visual stack.
func childrenByCreation(c *component) []*component {
	children := slices.Clone(c.children)
	sort.Slice(children, func(i, j int) bool { return children[i].order < children[j].order })
	return children
}

type geometryStep struct {
	c         *component
	old, next backend.Bounds
}

func (c *component) resolveBounds(parent backend.Bounds) backend.Bounds {
	return layout.Resolve(c.baseBounds, c.parentWidth, c.parentHeight, parent.Width, parent.Height, layout.Anchors(c.anchors))
}

func planGeometry(root *component, bounds backend.Bounds) []geometryStep {
	var steps []geometryStep
	var visit func(*component, backend.Bounds)
	visit = func(c *component, b backend.Bounds) {
		if c.bounds == b {
			return
		}
		steps = append(steps, geometryStep{c, c.bounds, b})
		if c.bounds.Width == b.Width && c.bounds.Height == b.Height {
			return
		}
		for _, child := range childrenByCreation(c) {
			if !child.laidOut || child.hidden {
				continue
			}
			visit(child, child.resolveBounds(b))
		}
	}
	visit(root, bounds)
	return steps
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
	rollback := func(applied []geometryStep, cause, restore error) error {
		for i := len(applied) - 1; i >= 0; i-- {
			s := applied[i]
			if s.c.form == nil {
				restore = errors.Join(restore, driver.SetBounds(r.peers[s.c], s.old))
			}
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
		err := driver.SetBounds(r.peers[s.c], s.next)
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
			return errors.Join(err, errors.New("ui: visibility transaction aborted"))
		}
		if err != nil {
			var restore error
			if undo != nil {
				restore = undo()
			}
			return rollback(steps, err, restore)
		}
	}
	for _, s := range steps {
		s.c.bounds = s.next
	}
	for _, s := range steps {
		if (s.c.kind == backend.Panel || s.c.form != nil) && (s.old.Width != s.next.Width || s.old.Height != s.next.Height) {
			r.notifyResize(s.c, s.old, false)
		}
	}
	return nil
}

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
