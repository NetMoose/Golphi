package ui

import (
	"errors"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func TestConstraintsRequest(t *testing.T) {
	f := NewForm()
	var e Control = NewEdit(f)
	if e.Constraints() != (Constraints{}) || e.HorizontalAlignment() != JustifyStart || e.VerticalAlignment() != JustifyStart {
		t.Fatal("defaults")
	}
	limits := Constraints{MaxWidth: 200, MinHeight: 150}
	if e.SetConstraints(limits) != nil || e.SetBounds(10, 12, 300, 100) != nil || e.Width() != 200 || e.Height() != 150 || e.SetParent(f) != nil || e.SetLeft(20) != nil || e.SetConstraints(Constraints{}) != nil || e.Width() != 300 || e.Height() != 100 || e.Left() != 20 {
		t.Fatal("manual request lost")
	}
	if e.SetConstraints(limits) != nil || e.SetWidth(350) != nil || e.SetHeight(90) != nil || e.SetAlign(AlignLeft) != nil || e.Width() != 200 || e.SetConstraints(Constraints{}) != nil || e.Width() != 350 || !errors.Is(e.SetHeight(4), ErrLayoutManaged) {
		t.Fatal("edge request lost")
	}
}
func TestConstraintsNested(t *testing.T) {
	f := NewForm()
	f.SetClientSize(800, 600)
	left, right, a, b, inner := NewPanel(f), NewPanel(f), NewPanel(f), NewPanel(f), NewPanel(f)
	if left.SetWidth(250) != nil || left.SetAlign(AlignLeft) != nil || left.SetParent(f) != nil || right.SetWidth(300) != nil || right.SetAlign(AlignRight) != nil || right.SetParent(f) != nil {
		t.Fatal("strips")
	}
	for _, p := range []*Panel{a, b} {
		if p.SetAlign(AlignClient) != nil || p.SetMargins(10, 0, 10, 0) != nil || p.SetConstraints(Constraints{MinWidth: 400}) != nil || p.SetHorizontalAlignment(JustifyCenter) != nil || p.SetParent(f) != nil {
			t.Fatal("client")
		}
	}
	if inner.SetAlign(AlignClient) != nil || inner.SetParent(a) != nil {
		t.Fatal("nested")
	}
	for _, w := range []int{800, 560, 800} {
		f.SetClientSize(w, 600)
		want := max(0, w-570)
		for _, p := range []*Panel{a, b, inner} {
			if p.Width() != 400 || p.clip == nil || p.clip.Width != want || !p.Visible() {
				t.Fatal(p.bounds, p.clip)
			}
		}
		if want > 0 && (a.bounds != (backend.Bounds{X: 175, Width: 400, Height: 600}) || *a.clip != (backend.Bounds{X: 260, Width: 230, Height: 600}) || inner.clip.X != 85) {
			t.Fatal(a.bounds, *a.clip, *inner.clip)
		}
	}
}

func TestConstraintDetachedShow(t *testing.T) {
	f := NewForm()
	p := NewPanel(f)
	if p.SetVisible(false) != nil || p.SetConstraints(Constraints{MaxWidth: 50}) != nil || p.SetVisible(true) != nil || p.SetParent(f) != nil || p.Width() != 50 {
		t.Fatal("stale size after showing detached panel", p.Width())
	}
}

func TestConstraintRebase(t *testing.T) {
	f := NewForm()
	host := NewPanel(f)
	p := NewPanel(f)
	if host.SetWidth(600) != nil || p.SetBounds(20, 0, 560, 50) != nil || p.SetAnchors(AnchorLeft|AnchorRight) != nil || p.SetParent(host) != nil {
		t.Fatal("setup")
	}
	p.laidOut = true
	if host.SetWidth(700) != nil || p.Width() != 660 || p.SetVisible(false) != nil || host.SetWidth(800) != nil || p.SetHeight(60) != nil || p.Width() != 660 || p.SetVisible(true) != nil || p.Width() != 660 {
		t.Fatal("lost hidden width", p.bounds)
	}
	if host.SetWidth(600) != nil || p.SetBounds(20, 0, 560, 50) != nil || p.SetConstraints(Constraints{MinWidth: 300}) != nil || p.SetHorizontalAlignment(JustifyEnd) != nil || host.SetWidth(30) != nil || p.Left() != -290 {
		t.Fatal("crossed edges", p.bounds)
	}
	if p.SetHeight(42) != nil || p.Left() != -290 || p.SetParent(f) != nil || p.SetMargins(1, 2, 3, 4) != nil || p.Left() != -290 {
		t.Fatal("lost signed span", p.bounds)
	}
	if p.SetAnchors(AnchorLeft) != nil || p.Left() != -290 {
		t.Fatal("moved on changing live anchors", p.bounds)
	}
}
