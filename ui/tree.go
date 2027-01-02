package ui

import (
	"errors"
	"slices"

	"github.com/NetMoose/Golphi/internal/backend"
)

// A parent and its descendants can both be affected by one move or
// destruction. Plan each visible branch once, including hidden containers
// whose own child list changed.
func planContainers(parents map[*component]bool, moving *component) []geometryStep {
	var steps []geometryStep
	for p := range parents {
		if p.Destroyed() {
			continue
		}
		covered := false
		for a := p; !a.hidden && a.parent != nil; {
			a = a.parent.componentIdentity()
			if parents[a] {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		area := p.bounds
		if p.parent != nil {
			area = p.parent.componentIdentity().visibleArea()
		}
		planNode(&steps, p, p.bounds, p.clip, area, moving)
	}
	return steps
}

// Preview membership in layout order without changing Parent or native stack.
func planTransfer(root *component, parent Container) []geometryStep {
	affected := map[*component]bool{}
	if root.parent != nil {
		p := root.parent.componentIdentity()
		affected[p] = true
		old := p.layoutOrder
		defer func() { p.layoutOrder = old }()
		i := slices.Index(old, root)
		p.layoutOrder = slices.Delete(slices.Clone(old), i, i+1)
	}
	if parent != nil {
		p := parent.componentIdentity()
		affected[p] = true
		old := p.layoutOrder
		defer func() { p.layoutOrder = old }()
		p.layoutOrder = append(slices.Clone(old), root)
	}
	return planContainers(affected, root)
}

// setParent keeps logical state untouched until the shared coordinator has
// synchronously committed every native node. No user code runs in publication.
func (r *application) setParent(root *component, parent Container) error {
	if !r.running || r.treeChanging {
		return errors.New("ui: tree transaction unavailable")
	}
	nodes := []*component{}
	var visit func(*component)
	visit = func(c *component) {
		nodes = append(nodes, c)
		for _, child := range c.children {
			visit(child)
		}
	}
	visit(root)
	change := backend.TreeChange{FromAttached: root.attached(), ToAttached: parent != nil && parent.componentIdentity().attached()}
	if change.ToAttached {
		change.Target = r.peers[parent.componentIdentity()]
	}
	basis := root.manualRequest()
	plan := planTransfer(root, parent)
	planned := make(map[*component]geometryStep, len(plan))
	for _, step := range plan {
		planned[step.c] = step
	}
	for i, c := range nodes {
		if _, ok := r.driver.(backend.ControlVisibility); change.ToAttached && c.hidden && !ok {
			return errVisibilityUnsupported
		}
		n := backend.TreeNode{Clip: c.clip, Hidden: c.hidden, ID: backend.NodeID(c.order), Peer: r.peers[c], Kind: c.kind, Text: c.text, Bounds: c.bounds, Control: c.controlState}
		if step, ok := planned[c]; ok {
			n.Bounds, n.Clip = step.next, step.clip
		}
		if _, ok := r.driver.(backend.Allocation); change.ToAttached && n.Clip != nil && !ok {
			return errAllocationUnsupported
		}
		if n.Peer == 0 {
			n.Input = c.copySavedInput()
		}
		if i != 0 {
			n.Parent = backend.NodeID(c.parent.componentIdentity().order)
		}
		change.Nodes = append(change.Nodes, n)
	}
	// Prepare replacement maps and membership before entering the backend. A
	// failed operation leaves the current maps and all component state untouched.
	peers := make(map[*component]backend.Peer, len(r.peers)+len(nodes))
	components := make(map[backend.Peer]*component, len(r.components)+len(nodes))
	generations := make(map[backend.Peer]uint64, len(r.bindingGenerations)+len(nodes))
	for c, p := range r.peers {
		peers[c] = p
	}
	for p, c := range r.components {
		components[p] = c
	}
	for p, g := range r.bindingGenerations {
		generations[p] = g
	}
	// Keep native ancestors before descendants even after moving an older
	// subtree under a newer panel. Detached peers retire in the backend.
	byID := make(map[backend.NodeID]*component, len(nodes))
	for _, c := range nodes {
		byID[backend.NodeID(c.order)] = c
	}
	created := make([]*component, 0, len(r.created)+len(nodes))
	for _, c := range r.created {
		if !c.Destroyed() && byID[backend.NodeID(c.order)] == nil {
			created = append(created, c)
		}
	}
	if change.ToAttached {
		created = append(created, nodes...)
	}
	var target []*component
	if parent != nil {
		old := parent.componentIdentity().children
		target = make([]*component, len(old)+1)
		copy(target, old)
		target[len(old)] = root
	}
	// Tree handles every moved peer. Only surviving siblings need separate
	// writes, which must be undone if the final tree transaction fails.
	var siblings []geometryStep
	for _, s := range plan {
		if byID[backend.NodeID(s.c.order)] == nil && r.peers[s.c] != 0 {
			siblings = append(siblings, s)
		}
	}
	publish := func(result backend.TreeResult) {
		for _, c := range nodes {
			p := peers[c]
			delete(peers, c)
			delete(components, p)
			delete(generations, p)
		}
		for _, b := range result.Bindings {
			c := byID[b.ID]
			if b.Peer != 0 {
				peers[c] = b.Peer
				components[b.Peer] = c
				generations[b.Peer] = b.Generation
			}
			c.savedInput = nil
			if b.Input != nil {
				c.text = b.Input.Text
				if !change.ToAttached {
					saved := *b.Input
					saved.Focused = false
					c.savedInput = &saved
				}
			}
			if !change.FromAttached || !change.ToAttached {
				c.cancelTextNotification()
			}
			c.runtime = r
			if change.ToAttached {
				c.started = true
			}
		}
		// Destroy severed logical edges, but these peers still follow their
		// old native parents. A pending top-level form and the descendants of
		// retained parents still need release. Replaced or detached parents
		// retire their pending descendants in the backend's cascade.
		// The old ledger visits a pending parent before its pending children.
		for _, c := range r.created {
			if !c.Destroyed() {
				continue
			}
			if c.releaseParent == 0 || components[c.releaseParent] != nil {
				created = append(created, c)
				continue
			}
			p := peers[c]
			delete(peers, c)
			delete(components, p)
			delete(generations, p)
		}
		if root.parent != nil {
			root.unlink()
		}
		root.parent = parent
		if parent != nil {
			parent.componentIdentity().children = target
			p := parent.componentIdentity()
			p.layoutOrder = append(p.layoutOrder, root)
		}
		r.peers, r.components, r.bindingGenerations = peers, components, generations
		r.created = created
		if parent == nil {
			root.clip = nil
		}
		publishGeometry(plan, r)
		root.baseBounds = basis
		root.rebase()
		for _, c := range nodes {
			if !change.ToAttached {
				r.cancelResize(c)
				continue
			}
			if !c.laidOut {
				c.rebase()
				c.laidOut = true
			}
			if !change.FromAttached && c.kind == backend.Panel {
				r.notifyResize(c, backend.Bounds{}, true)
			}
		}
	}
	fatal := func(failure *backend.TreeFailure) {
		r.failed = true
		r.stop()
		r.failures = append(r.failures, failure)
		r.driver.Quit()
	}
	return r.writeLayout(siblings, func() (func() error, error) {
		if failure := backend.ApplyTree(r.driver, change, publish, fatal); failure != nil {
			return nil, failure
		}
		return nil, nil
	})
}

// Each request owns its snapshot; an aborted backend attempt cannot alter the
// logical cache. A saved focus observation never requests focus on attachment.
func (c *component) copySavedInput() *backend.InputState {
	if c.savedInput == nil {
		return nil
	}
	saved := *c.savedInput
	saved.Focused = false
	return &saved
}
