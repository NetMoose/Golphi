package ui_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/ui"
)

func checkStack(t *testing.T, parent ui.Container, want ...ui.Control) {
	t.Helper()
	if parent.ControlCount() != len(want) || !slices.Equal(parent.Controls(), want) {
		t.Fatalf("stack %v, want %v", parent.Controls(), want)
	}
	for i, c := range want {
		if c.Parent() != parent || c.ZIndex() != i || parent.Control(i) != c {
			t.Fatalf("inconsistent child %d (%T)", i, c)
		}
	}
}

func TestZOrder(t *testing.T) {
	f := ui.NewForm()
	p, q := ui.NewPanel(f), ui.NewPanel(f)
	var b, a, c, d ui.Control = ui.NewButton(f), ui.NewEdit(f), ui.NewPanel(f), ui.NewMemo(f)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(q.SetParent(f))
	must(p.SetParent(f))
	for _, child := range []ui.Control{a, b, c, d} {
		must(child.SetParent(p))
	}
	checkStack(t, f, q, p)
	checkStack(t, p, a, b, c, d)
	old := p.Controls()
	must(a.MoveAbove(c))
	checkStack(t, p, b, c, a, d)
	must(d.MoveBelow(b))
	checkStack(t, p, d, b, c, a)
	must(a.MoveAbove(d))
	checkStack(t, p, d, a, b, c)
	must(d.MoveBelow(c))
	checkStack(t, p, a, b, d, c)
	must(d.MoveBelow(c))
	must(a.SetZIndex(3))
	checkStack(t, p, b, d, c, a)
	must(c.SetZIndex(0))
	must(c.SendToBack())
	checkStack(t, p, c, b, d, a)
	must(c.BringToFront())
	must(c.BringToFront())
	checkStack(t, p, b, d, a, c)
	if !slices.Equal(old, []ui.Control{a, b, c, d}) {
		t.Fatal("snapshot changed")
	}
	must(p.SetParent(nil))
	if p.ZIndex() != -1 {
		t.Fatal("detached panel has index")
	}
	checkStack(t, f, q)
	must(d.SendToBack())
	checkStack(t, p, d, b, a, c)
	must(p.SetParent(q))
	checkStack(t, q, p)
	checkStack(t, p, d, b, a, c)
}

func TestZOrderRejection(t *testing.T) {
	f := ui.NewForm()
	p, q := ui.NewPanel(f), ui.NewPanel(f)
	a, b, c := ui.NewEdit(f), ui.NewButton(f), ui.NewLabel(f)
	if a.SetParent(p) != nil || b.SetParent(p) != nil || c.SetParent(q) != nil {
		t.Fatal("setup")
	}
	var empty *ui.Button
	dead := ui.NewButton(f)
	dead.Destroy()
	unchanged := func() { checkStack(t, p, a, b); checkStack(t, q, c) }
	for _, i := range []int{-1, 2, 3} {
		if !errors.Is(a.SetZIndex(i), ui.ErrIndexOutOfRange) {
			t.Fatalf("index %d", i)
		}
		unchanged()
	}
	for _, call := range []func() error{
		p.BringToFront, p.SendToBack, func() error { return p.SetZIndex(0) },
		func() error { return p.MoveAbove(q) },
		func() error { return a.MoveBelow(c) },
		func() error { return a.MoveAbove(nil) },
		func() error { return b.MoveBelow(empty) },
		func() error { return a.MoveAbove(a) },
		func() error { return a.MoveBelow(dead) },
	} {
		if call() == nil {
			t.Fatal("invalid move accepted")
		}
		unchanged()
	}
	for _, call := range []func(){
		func() { dead.ZIndex() },
		func() { dead.SetZIndex(-1) },
		func() { dead.MoveAbove(a) },
		func() { dead.MoveBelow(nil) },
		func() { dead.BringToFront() },
		func() { dead.SendToBack() },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("destroyed receiver accepted")
				}
			}()
			call()
		}()
		unchanged()
	}
}
