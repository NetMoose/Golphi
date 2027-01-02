package ui

import "slices"

func (c *component) unlink() {
	if c.parent != nil {
		p := c.parent.componentIdentity()
		j := slices.Index(p.layoutOrder, c)
		p.layoutOrder = slices.Delete(p.layoutOrder, j, j+1)
		i := slices.Index(p.children, c)
		p.children = slices.Delete(p.children, i, i+1)
	}
}

func (c *component) directChildren() []*component {
	c.checkGeometry()
	return c.children
}

func (c *component) snapshotControls() []Control {
	children := c.directChildren()
	out := make([]Control, len(children))
	for i, child := range children {
		out[i] = child.public
	}
	return out
}

// ControlCount returns the number of immediate visual children.
func (f *Form) ControlCount() int { return len(f.directChildren()) }

// Control returns the child at a back-to-front index and panics outside the collection.
func (f *Form) Control(index int) Control { return f.directChildren()[index].public }

// Controls snapshots the direct children from back to front.
func (f *Form) Controls() []Control { return f.snapshotControls() }

// ControlCount returns the number of immediate visual children.
func (p *Panel) ControlCount() int { return len(p.directChildren()) }

// Control returns the child at a back-to-front index and panics outside the collection.
func (p *Panel) Control(index int) Control { return p.directChildren()[index].public }

// Controls snapshots the direct children from back to front.
func (p *Panel) Controls() []Control { return p.snapshotControls() }
