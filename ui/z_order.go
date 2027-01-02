package ui

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/NetMoose/Golphi/internal/backend"
)

// ErrIndexOutOfRange indicates a position outside the parent's collection.
var ErrIndexOutOfRange = errors.New("ui: index out of range")

// ZIndex returns the back-to-front position, or -1 without a parent.
func (c *visual) ZIndex() int {
	c.checkGeometry()
	if c.parent == nil {
		return -1
	}
	return slices.Index(c.parent.componentIdentity().children, &c.component)
}

// SetZIndex moves the control to the given final position among its siblings.
func (c *visual) SetZIndex(index int) error {
	from := c.ZIndex()
	if from < 0 {
		return errors.New("ui: cannot reorder a control without a parent")
	}
	p := c.parent.componentIdentity()
	root := c.ownerRoot()
	if root.closing {
		return errClosing
	}
	r, _ := c.runtime.(*application)
	if r != nil && !r.eventsRunning() {
		return errors.New("ui: stacking transaction unavailable")
	}
	if index < 0 || index >= len(p.children) {
		return ErrIndexOutOfRange
	}
	if index == from {
		return nil
	}
	next := slices.Clone(p.children)
	next = slices.Delete(next, from, from+1)
	next = slices.Insert(next, index, &c.component)
	if root.started && c.attached() {
		if r == nil {
			return errors.New("ui: form runtime is unavailable")
		}
		if err := r.reorder(&c.component, p.children, from, next, index); err != nil {
			return err
		}
	}
	p.children = next
	return nil
}

// BringToFront places the control above all its siblings.
func (c *visual) BringToFront() error {
	c.checkGeometry()
	if c.parent == nil {
		return errors.New("ui: cannot reorder a control without a parent")
	}
	return c.SetZIndex(c.parent.ControlCount() - 1)
}

// SendToBack places the control below all its siblings.
func (c *visual) SendToBack() error { return c.SetZIndex(0) }

// MoveAbove places the control immediately above another child of its parent.
func (c *visual) MoveAbove(other Control) error { return c.moveRelative(other, true) }

// MoveBelow places the control immediately below another child of its parent.
func (c *visual) MoveBelow(other Control) error { return c.moveRelative(other, false) }

func (c *visual) moveRelative(other Control, above bool) error {
	from := c.ZIndex()
	if from < 0 || other == nil || reflect.ValueOf(other).IsNil() ||
		other.Destroyed() || other.componentIdentity() == &c.component || other.Parent() != c.parent {
		return errors.New("ui: expected a distinct live sibling")
	}
	// Find the sibling's position after removing this control.
	index := other.ZIndex()
	if from < index {
		index--
	}
	if above {
		index++
	}
	return c.SetZIndex(index)
}

// Only the moving peer changes position. Its previous successor is enough
// to restore the full stack, including when a failed call moved it first.
func (r *application) reorder(c *component, old []*component, from int, next []*component, to int) error {
	driver, ok := r.driver.(backend.SiblingOrder)
	if !ok {
		return errors.New("ui: backend does not support live reordering")
	}
	successor := func(children []*component, index int) (backend.Peer, bool) {
		if index+1 == len(children) {
			return 0, true
		}
		peer := r.peers[children[index+1]]
		return peer, peer != 0
	}
	id := r.peers[c]
	previous, oldOK := successor(old, from)
	before, newOK := successor(next, to)
	if id == 0 || !oldOK || !newOK {
		return errors.New("ui: stacking peer unavailable")
	}
	r.treeChanging = true
	defer func() { r.treeChanging = false }()
	err := driver.SetSiblingOrder(id, before)
	if r.failed {
		return errors.Join(err, errors.New("ui: stacking transaction aborted"))
	}
	if err != nil {
		if rollback := driver.SetSiblingOrder(id, previous); rollback != nil {
			err = errors.Join(err, fmt.Errorf("ui: stacking rollback: %w", rollback))
			r.failLayout(err)
		}
	}
	return err
}
