package ui_test

import (
	"testing"

	"github.com/NetMoose/Golphi/ui"
)

func TestPublicRoles(t *testing.T) {
	f := ui.NewForm()
	for _, tc := range []struct {
		item               ui.Component
		control, container bool
	}{
		{f, false, true}, {ui.NewPanel(f), true, true},
		{ui.NewLabel(f), true, false}, {ui.NewEdit(f), true, false}, {ui.NewButton(f), true, false},
		{ui.NewCheckBox(f), true, false}, {ui.NewComboBox(f), true, false}, {ui.NewListBox(f), true, false}, {ui.NewMemo(f), true, false},
		{ui.NewOpenDialog(f), false, false}, {ui.NewSaveDialog(f), false, false}, {ui.NewMessageDialog(f), false, false},
	} {
		_, control := tc.item.(ui.Control)
		_, container := tc.item.(ui.Container)
		_, parent := tc.item.(interface{ Parent() ui.Container })
		if control != tc.control || container != tc.container || parent != control {
			t.Errorf("%T control=%v container=%v Parent=%v", tc.item, control, container, parent)
		}
	}
}

func TestDetachedControl(t *testing.T) {
	f := ui.NewForm()
	var item ui.Component = ui.NewEdit(f)
	c := item.(ui.Control)
	const anchors = ui.AnchorRight | ui.AnchorBottom
	if c.Parent() != nil || c.SetBounds(1, 2, 30, 40) != nil || c.SetAnchors(anchors) != nil || c.SetParent(f) != nil {
		t.Fatal("preparing detached edit")
	}
	if x, y, w, h := c.Bounds(); x != 1 || y != 2 || w != 30 || h != 40 || c.Parent() != f || c.Anchors() != anchors {
		t.Fatal("lost geometry or parent")
	}
}

func TestDirectChildren(t *testing.T) {
	f := ui.NewForm()
	p, q := ui.NewPanel(f), ui.NewPanel(f)
	e := ui.NewEdit(f)
	b := ui.NewButton(f)
	ui.NewEdit(p)
	ui.NewSaveDialog(f)
	if p.SetParent(f) != nil || e.SetParent(p) != nil || q.SetParent(p) != nil || b.SetParent(q) != nil {
		t.Fatal("setup")
	}
	check := func(c ui.Container, want ...ui.Control) {
		t.Helper()
		got := c.Controls()
		if c.ControlCount() != len(want) || len(got) != len(want) {
			t.Fatalf("children %v want %v", got, want)
		}
		for i, v := range want {
			if c.Control(i) != v || got[i] != v {
				t.Fatalf("identity at %d", i)
			}
		}
		for _, i := range []int{-1, len(want), len(want) + 1} {
			func() {
				defer func() {
					if recover() == nil {
						t.Errorf("accepted index %d", i)
					}
				}()
				c.Control(i)
			}()
		}
	}
	check(f, p)
	check(p, e, q)
	check(q, b)
	old := p.Controls()
	old[0], old[1] = old[1], old[0]
	check(p, e, q)
	if p.SetParent(nil) != nil {
		t.Fatal("detach")
	}
	check(f)
	check(p, e, q)
	e.Destroy()
	check(p, q)
	if !old[1].Destroyed() {
		t.Fatal("snapshot retained logical lifetime")
	}
}
