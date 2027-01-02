package ui

import (
	"errors"
	"github.com/NetMoose/Golphi/internal/backend"
	"slices"
	"testing"
)

func TestLayoutOrder(t *testing.T) {
	f := NewForm()
	a, b, c := NewPanel(f), NewPanel(f), NewPanel(f)
	for _, p := range []*Panel{a, b, c} {
		if p.LayoutIndex() != -1 || p.SetAlign(AlignTop) != nil || p.SetParent(f) != nil {
			t.Fatal("attach")
		}
	}
	if b.LayoutBefore(a) != nil || b.Top() != 0 || a.Top() != 28 || b.ZIndex() != 1 {
		t.Fatal("before")
	}
	if b.LayoutAfter(c) != nil || c.SetLayoutIndex(0) != nil || a.BringToFront() != nil {
		t.Fatal("reorder")
	}
	for _, i := range []int{-1, 3} {
		if !errors.Is(c.SetLayoutIndex(i), ErrIndexOutOfRange) || !slices.Equal(f.Controls(), []Control{b, c, a}) || c.LayoutIndex() != 0 || a.LayoutIndex() != 1 || b.LayoutIndex() != 2 || b.Top() != 56 {
			t.Fatal("orders")
		}
	}
	if c.SetParent(f) != nil || c.LayoutIndex() != 0 || c.SetParent(nil) != nil || c.LayoutIndex() != -1 || c.SetParent(f) != nil || c.LayoutIndex() != 2 {
		t.Fatal("rejoin")
	}
	if c.LayoutBefore(nil) == nil || c.LayoutAfter(c) == nil || c.LayoutBefore(NewButton(f)) == nil {
		t.Fatal("bad sibling")
	}
}

func TestAlignedPlacement(t *testing.T) {
	f := NewForm()
	a, b, p := NewPanel(f), NewPanel(f), NewPanel(f)
	f.SetClientSize(800, 600)
	if f.SetPadding(16, 16, 16, 16) != nil || a.SetParent(f) != nil || a.SetHeight(48) != nil || a.SetAlign(AlignTop) != nil || b.SetWidth(200) != nil || b.SetAlign(AlignLeft) != nil || b.SetParent(f) != nil || p.SetParent(f) != nil || p.SetAlign(AlignClient) != nil {
		t.Fatal("setup")
	}
	if p.bounds != (backend.Bounds{X: 216, Y: 64, Width: 568, Height: 520}) {
		t.Fatal(p.bounds)
	}
	if b.SetVisible(false) != nil || p.Left() != 16 || b.SetVisible(true) != nil || p.Left() != 216 {
		t.Fatal("visibility")
	}
	if p.SetAnchors(AnchorRight) != nil || p.SetAlign(AlignNone) != nil || p.Left() != 216 || p.Anchors() != AnchorRight {
		t.Fatal("manual")
	}
	geometryPanic(t, func() { p.SetMargins(1, 2, -3, 4) })
	geometryPanic(t, func() { f.SetPadding(-1, 0, 0, 0) })
}

func TestLayoutAnchorBase(t *testing.T) {
	f := NewForm()
	a, b := NewPanel(f), NewPanel(f)
	e := NewEdit(f)
	if a.SetWidth(200) != nil || b.SetWidth(400) != nil || a.SetPadding(16, 0, 16, 0) != nil || b.SetPadding(20, 0, 14, 0) != nil || e.SetParent(a) != nil || e.SetAlign(AlignClient) != nil || e.SetAnchors(AnchorRight) != nil || e.SetAlign(AlignNone) != nil {
		t.Fatal("setup")
	}
	e.laidOut = true
	before := e.bounds
	if e.SetParent(b) != nil || e.bounds != before || b.SetPadding(20, 0, 10, 0) != nil || e.Left() != before.X+4 {
		t.Fatal("wrong manual base", before, e.bounds)
	}
	if e.SetLeft(0) != nil || e.SetAnchors(AnchorLeft) != nil || b.SetPadding(24, 0, 10, 0) != nil || e.Left() != 4 {
		t.Fatal("signed inset")
	}
}
