package ui

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

type alignmentFake struct {
	visibilityFake
	writesToLayout, failAt int
	failRestore            bool
}

func (d *alignmentFake) SetSiblingOrder(backend.Peer, backend.Peer) error { return nil }

func (d *alignmentFake) SetAllocation(id backend.Peer, b backend.Bounds, clip *backend.Bounds) error {
	d.writesToLayout++
	d.configs[id-1].Clip = clip
	if err := d.SetBounds(id, b); err != nil {
		return err
	}
	if d.writesToLayout == d.failAt {
		return errMutate
	}
	if d.failRestore && d.writesToLayout == d.failAt+1 {
		return errRestore
	}
	return nil
}

func init() {
	for _, mode := range []string{"order", "transfer", "rollback", "fatal"} {
		extraScenarios["aligned-"+mode] = func() { alignmentScenario(mode) }
	}
}

func TestAlignmentTransactions(t *testing.T) {
	for _, mode := range []string{"order", "transfer", "rollback", "fatal"} {
		t.Run(mode, func(t *testing.T) { runGraphScenario(t, "aligned-"+mode) })
	}
}

func alignmentScenario(mode string) {
	d := &alignmentFake{}
	d.live = make(map[backend.Peer]bool)
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	f.SetClientSize(800, 400)
	p, q := NewPanel(f), NewPanel(f)
	require(p.SetBounds(0, 0, 500, 300) == nil && q.SetBounds(500, 0, 300, 200) == nil)
	require(p.SetParent(f) == nil && q.SetParent(f) == nil && q.SetPadding(10, 8, 10, 8) == nil)
	a, b, c := NewPanel(f), NewPanel(f), NewPanel(f)
	var notices string
	for i, v := range []*Panel{a, b, c} {
		require(v.SetAlign(AlignTop) == nil && v.SetParent(p) == nil)
		v.SetOnResize(func() { notices += "ABC"[i : i+1] })
	}
	p.SetOnResize(func() { notices += "P" })
	d.loop = func() {
		r := f.runtime.(*application)
		r.now = func() time.Time { return time.Time{} }
		turn := func(want string) {
			require(d.dispatch() == nil)
			if notices != want {
				panic("resize order " + notices + " want " + want)
			}
			notices = ""
		}
		turn("PABC")
		switch mode {
		case "order":
			require(c.SendToBack() == nil)
			require(p.SetWidth(480) == nil && p.SetWidth(460) == nil && p.SetPadding(5, 0, 5, 0) == nil)
			require(a.LayoutAfter(c) == nil && b.Top() == 0 && c.Top() == 28 && a.Top() == 56)
			require(slices.Equal(p.Controls(), []Control{c, a, b}) && a.Width() == 450)
			turn("PABC")
			require(c.LayoutBefore(b) == nil && c.Top() == 0)
			turn("")
			require(p.SetPadding(0, 0, 5, 0) == nil)
			turn("ABC")
			// Initial notification survives a round trip to the pre-attachment size.
			fresh := NewPanel(f)
			require(fresh.SetBounds(0, 0, 100, 100) == nil && fresh.SetAlign(AlignClient) == nil)
			fresh.SetOnResize(func() { notices += "N" })
			require(fresh.SetParent(q) == nil && fresh.Width() == 280)
			require(q.SetBounds(500, 0, 120, 116) == nil && fresh.Width() == 100 && fresh.Height() == 100)
			turn("N")
		case "transfer":
			require(a.SetAlign(AlignClient) == nil && b.SetAlign(AlignNone) == nil && c.SetAlign(AlignNone) == nil)
			other := NewPanel(f)
			require(other.SetAlign(AlignClient) == nil && other.SetParent(q) == nil)
			strip := NewPanel(f)
			require(strip.SetAlign(AlignLeft) == nil && strip.SetWidth(100) == nil && strip.SetParent(p) == nil)
			require(a.Width() == 400 && other.Width() == 280)
			turn("A")
			d.fail = true
			require(errors.Is(strip.SetParent(q), lateTreeError))
			require(strip.Parent() == p && strip.LayoutIndex() == 3 && a.Width() == 400 && other.Width() == 280)
			for _, v := range []*Panel{a, other, strip} {
				cfg := d.configs[r.peers[&v.component]-1]
				require(cfg.Bounds == v.bounds && sameClip(cfg.Clip, v.clip))
			}
			turn("")
			d.fail = false
			require(strip.SetParent(q) == nil && strip.Left() == 10 && strip.Height() == 184 && strip.LayoutIndex() == 1)
			require(a.Width() == 500 && other.Width() == 180 && strip.SetVisible(false) == nil && other.Width() == 280)
			require(strip.SetVisible(true) == nil && other.Width() == 180)
			require(strip.SetParent(nil) == nil && other.Width() == 280 && strip.SetParent(q) == nil && other.Width() == 180)
			strip.Destroy()
			require(other.Width() == 280)
			turn("A")
		case "rollback", "fatal":
			require(a.SetHeight(42) == nil)
			pending := a.pendingResize
			require(pending != nil)
			before := [3]placement{a.placement, b.placement, c.placement}
			d.failAt = d.writesToLayout + 2
			d.failRestore = mode == "fatal"
			err := a.LayoutAfter(c)
			require(errors.Is(err, errMutate) && errors.Is(err, errRestore) == d.failRestore)
			require(a.LayoutIndex() == 0 && a.Top() == 0 && b.Top() == 42 && c.Top() == 70)
			require(before == [3]placement{a.placement, b.placement, c.placement})
			if d.failRestore {
				require(r.failed && !r.running)
				return
			}
			for _, v := range []*Panel{a, b, c} {
				cfg := d.configs[r.peers[&v.component]-1]
				require(cfg.Bounds == v.bounds && sameClip(cfg.Clip, v.clip))
			}
			require(a.pendingResize == pending && b.pendingResize == nil && c.pendingResize == nil)
			turn("A")
			require(a.LayoutAfter(c) == nil)
			turn("")
		}
	}
	err := f.Run()
	if mode == "fatal" {
		require(errors.Is(err, errMutate) && errors.Is(err, errRestore))
	} else {
		require(err == nil)
	}
}
