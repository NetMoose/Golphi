package ui

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

var constraintCases = []string{"resize", "rollback", "fatal", "manual"}

func init() {
	for _, mode := range constraintCases {
		extraScenarios["limits-"+mode] = func() { constraintScenario(mode) }
	}
}

func TestConstraintTransactions(t *testing.T) {
	for _, mode := range constraintCases {
		t.Run(mode, func(t *testing.T) { runGraphScenario(t, "limits-"+mode) })
	}
}

func constraintScenario(mode string) {
	d := &alignmentFake{}
	d.live = make(map[backend.Peer]bool)
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	f.SetClientSize(800, 600)
	f.SetResizable(true)
	f.SetMinClientSize(100, 80)
	root, p, inner, client := NewPanel(f), NewPanel(f), NewPanel(f), NewPanel(f)
	require(root.SetBounds(0, 0, 800, 400) == nil && root.SetParent(f) == nil)
	require(p.SetBounds(0, 0, 300, 200) == nil && p.SetAlign(AlignLeft) == nil && p.SetParent(root) == nil)
	require(inner.SetAlign(AlignClient) == nil && inner.SetParent(p) == nil)
	require(client.SetAlign(AlignClient) == nil && client.SetParent(root) == nil)
	manual := NewPanel(f)
	require(manual.SetBounds(20, 0, 200, 40) == nil && manual.SetAnchors(AnchorLeft|AnchorRight) == nil && manual.SetParent(root) == nil)
	require(manual.SetConstraints(Constraints{MaxWidth: 500}) == nil)
	var sizes []int
	manual.SetOnResize(func() { sizes = append(sizes, manual.Width()) })
	var calls string
	for i, v := range []*Panel{p, inner, client} {
		v.SetOnResize(func() { calls += "PIC"[i : i+1] })
	}
	d.loop = func() {
		r := f.runtime.(*application)
		r.now = func() time.Time { return time.Time{} }
		turn := func(want string) {
			require(d.dispatch() == nil)
			if calls != want {
				panic("resize " + calls + " want " + want)
			}
			calls = ""
		}
		turn("PIC")
		require(slices.Equal(sizes, []int{200}))
		sizes = nil
		switch mode {
		case "resize":
			require(manual.SetVisible(false) == nil && root.SetWidth(1200) == nil)
			turn("C")
			require(manual.Width() == 200 && len(sizes) == 0)
			require(manual.SetVisible(true) == nil && manual.Width() == 500)
			require(d.configs[r.peers[&manual.component]-1].Bounds.Width == 500)
			turn("")
			require(slices.Equal(sizes, []int{500}))
			require(p.SetConstraints(Constraints{MinWidth: 400, MaxHeight: 250}) == nil)
			turn("PIC")
			require(p.SetVerticalAlignment(JustifyEnd) == nil && p.Top() == 150)
			turn("")
			require(root.SetWidth(270) == nil)
			turn("C")
			before, child, base, order := p.bounds, inner.bounds, inner.placement, root.Controls()
			for _, m := range []int{10, 270, 0} {
				require(p.SetMargins(0, 0, m, 0) == nil)
				require(p.bounds == before && inner.bounds == child && inner.placement == base && p.clip.Width == 270-m && inner.clip.Width == 270-m)
				require(slices.Equal(root.Controls(), order) && p.LayoutIndex() == 0 && p.Visible())
				turn("")
			}
			require(f.minimum == (backend.Bounds{Width: 100, Height: 80}) && d.configs[0].MinClientSize == f.minimum)
		case "manual":
			require(manual.SetBounds(20, 20, 560, 40) == nil && manual.Width() == 500)
			require(manual.SetHorizontalAlignment(JustifyCenter) == nil && manual.Left() == 50)
			require(manual.SetConstraints(Constraints{MinWidth: 300, MaxWidth: 700}) == nil && manual.Width() == 560 && manual.Left() == 20)
			require(root.SetWidth(450) == nil && manual.Left() == -25 && manual.Width() == 300)
			require(manual.clip.X == 0 && manual.clip.Width == 275)
			require(root.SetWidth(800) == nil && manual.Left() == 20 && manual.Width() == 560)
			require(manual.SetConstraints(Constraints{MaxWidth: 200}) == nil && manual.SetTop(40) == nil)
			require(manual.SetParent(f) == nil && manual.Width() == 200 && manual.Left() == 200)
			require(manual.SetConstraints(Constraints{}) == nil && manual.Width() == 560 && manual.Left() == 20)
		case "rollback", "fatal":
			require(p.SetConstraints(Constraints{MaxWidth: 200}) == nil)
			turn("PIC")
			require(p.Width() == 200 && client.Width() == 600)
			d.failAt = d.writesToLayout + 3
			d.failRestore = mode == "fatal"
			before := []placement{p.placement, inner.placement, client.placement}
			err := p.SetConstraints(Constraints{MaxWidth: 400})
			require(errors.Is(err, errMutate) && errors.Is(err, errRestore) == d.failRestore)
			require(p.Width() == 200 && inner.Width() == 200 && client.Width() == 600)
			for i, v := range []*Panel{p, inner, client} {
				require(v.placement == before[i] && v.LayoutIndex() == v.ZIndex())
				cfg := d.configs[r.peers[&v.component]-1]
				require(cfg.Bounds == v.bounds && sameClip(cfg.Clip, v.clip))
			}
			if d.failRestore {
				require(!r.running && r.failed)
				return
			}
			turn("")
			require(p.SetConstraints(Constraints{MaxWidth: 400}) == nil && p.Width() == 300 && client.Width() == 500)
			turn("PIC")
		}
	}
	err := f.Run()
	if mode == "fatal" {
		require(errors.Is(err, errMutate) && errors.Is(err, errRestore))
	} else {
		require(err == nil)
	}
}
