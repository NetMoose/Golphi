package ui

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() {
	extraScenarios["z-show"] = zShow
	extraScenarios["z-tree"] = zTree
	for _, mode := range []string{"success", "rollback", "fatal", "unsupported"} {
		extraScenarios["z-"+mode] = func() { zTransaction(mode) }
	}
}

func TestZOrderIntegration(t *testing.T) {
	for _, mode := range []string{"show", "tree", "success", "rollback", "fatal", "unsupported"} {
		t.Run(mode, func(t *testing.T) { runGraphScenario(t, "z-"+mode) })
	}
}

func zShow() {
	app, main, d := modelessApplication()
	f := NewForm()
	a, b := NewButton(f), NewButton(f)
	require(a.SetParent(f) == nil && b.SetParent(f) == nil && a.BringToFront() == nil)
	closed := false
	d.loop = func() {
		require(app.Show(f) == nil)
		r := main.runtime.(*application)
		require(r.peers[&b.component] < r.peers[&a.component])
		require(f.CloseAsync(func(result CloseResult, err error) {
			require(result == CloseAccepted && err == nil)
			require(errors.Is(a.SendToBack(), errClosing) && a.ZIndex() == 1 && b.ZIndex() == 0)
			closed = true
		}) == nil)
		require(d.dispatch() == nil && closed)
	}
	require(app.Run() == nil && closed)
}

func zTree() {
	d, f, p, q := resizeFixture()
	a, b, c := NewButton(f), NewButton(f), NewButton(f)
	require(a.SetParent(p) == nil && b.SetParent(p) == nil && a.BringToFront() == nil && c.SetParent(q) == nil)
	d.loop = func() {
		r := f.runtime.(*application)
		require(r.peers[&b.component] < r.peers[&a.component])
		require(p.SetParent(nil) == nil && a.SendToBack() == nil)
		require(p.SetParent(f) == nil && r.peers[&a.component] < r.peers[&b.component])
		require(a.SetParent(p) == nil && d.attempts == 2 && a.ZIndex() == 0)
		d.fail = true
		require(errors.Is(a.SetParent(q), lateTreeError))
		require(slices.Equal(p.Controls(), []Control{a, b}) && slices.Equal(q.Controls(), []Control{c}))
		d.fail = false
		require(a.SetParent(q) == nil && a.ZIndex() == 1 && b.ZIndex() == 0)
		c.Destroy()
		require(q.ControlCount() == 1 && a.ZIndex() == 0)
	}
	require(f.Run() == nil)
}

type stackingFake struct {
	runFake
	stack []backend.Peer
	moves int
	mode  string
	probe func()
}

func (d *stackingFake) SetSiblingOrder(id, before backend.Peer) error {
	d.moves++
	i := slices.Index(d.stack, id)
	d.stack = slices.Delete(d.stack, i, i+1)
	if d.moves == 2 && d.mode == "fatal" {
		return errRestore
	}
	at := len(d.stack)
	if before != 0 {
		at = slices.Index(d.stack, before)
	}
	d.stack = slices.Insert(d.stack, at, id)
	d.probe()
	if d.moves == 1 && d.mode != "success" {
		return errMutate
	}
	return nil
}

func zTransaction(mode string) {
	d := &stackingFake{mode: mode}
	newDriver = func() backend.Driver {
		if mode == "unsupported" {
			return &d.runFake
		}
		return d
	}
	f := NewForm()
	a, b, c := NewPanel(f), NewPanel(f), NewPanel(f)
	var calls string
	for i, p := range []*Panel{a, b, c} {
		require(p.SetParent(f) == nil)
		p.SetOnResize(func() { calls += string(rune('A' + i)) })
	}
	require(c.SetAnchors(AnchorRight|AnchorBottom) == nil)
	d.loop = func() {
		r := f.runtime.(*application)
		r.now = func() time.Time { return time.Time{} }
		old := f.Controls()
		pa, pb, pc := r.peers[&a.component], r.peers[&b.component], r.peers[&c.component]
		d.stack = []backend.Peer{pa, pb, pc}
		base, bounds := c.placement, c.bounds
		d.probe = func() {
			require(slices.Equal(old, f.Controls()) && r.dispatch() == nil && calls == "")
		}
		require(c.BringToFront() == nil && d.moves == 0)
		err := c.SendToBack()
		require(c.placement == base && c.bounds == bounds && c.Owner() == f && c.Parent() == f)
		switch mode {
		case "success":
			require(err == nil && slices.Equal(f.Controls(), []Control{c, a, b}) && slices.Equal(d.stack, []backend.Peer{pc, pa, pb}))
			require(c.SendToBack() == nil && d.moves == 1)
		case "fatal":
			require(errors.Is(err, errMutate) && errors.Is(err, errRestore) && !r.running && r.failed)
			require(slices.Equal(f.Controls(), old) && Post(func() {}) != nil)
			return
		case "rollback":
			require(errors.Is(err, errMutate) && d.moves == 2 && slices.Equal(f.Controls(), old))
			require(slices.Equal(d.stack, []backend.Peer{pa, pb, pc}))
		case "unsupported":
			require(err != nil && slices.Equal(f.Controls(), old))
		}
		require(r.dispatch() == nil && calls == "ABC")
		require(r.dispatch() == nil && calls == "ABC" && !r.hasWork())
	}
	err := f.Run()
	if mode == "fatal" {
		require(errors.Is(err, errMutate) && errors.Is(err, errRestore) && calls == "")
	} else {
		require(err == nil)
	}
}
