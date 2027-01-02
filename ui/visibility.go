package ui

import (
	"errors"

	"github.com/NetMoose/Golphi/internal/backend"
)

var errVisibilityUnsupported = errors.New("ui: backend does not support control visibility")

// Visible reports the local flag, independent of ancestors and clipping.
func (c *visual) Visible() bool {
	c.checkGeometry()
	return !c.hidden
}

// SetVisible changes the local flag without detaching the control. Showing
// catches up with the current parent size before exposing the native widget.
func (c *visual) SetVisible(visible bool) error {
	c.checkGeometry()
	root := c.ownerRoot()
	if root.closing {
		return errClosing
	}
	r, _ := c.runtime.(*application)
	if r != nil && !r.eventsRunning() {
		return errors.New("ui: visibility transaction unavailable")
	}
	if visible == !c.hidden {
		return nil
	}

	var steps []geometryStep
	if c.parent != nil {
		p := c.parent.componentIdentity()
		c.hidden = !visible
		steps = planGeometry(p, p.bounds)
		c.hidden = visible
	} else if visible {
		steps = planGeometry(&c.component, c.detachedBounds())
	}
	if root.started && c.attached() {
		if r == nil || r.peers[&c.component] == 0 {
			return errors.New("ui: visibility peer unavailable")
		}
		d, ok := r.driver.(backend.ControlVisibility)
		if !ok {
			return errVisibilityUnsupported
		}
		err := r.applyLayout(steps, func() (func() error, error) {
			return d.SetControlVisible(r.peers[&c.component], visible)
		})
		if err != nil {
			return err
		}
	} else {
		publishGeometry(steps, nil)
	}
	if !visible {
		c.hiddenContent = c.parentContent()
	}
	c.hidden = !visible
	return nil
}

// Suppress new native input only. Programmatic changes and notifications
// already queued on an attached control are independent of visibility.
func (c *component) hiddenInTree() bool {
	for c.parent != nil {
		if c.hidden {
			return true
		}
		c = c.parent.componentIdentity()
	}
	return false
}
