package ui

import (
	"errors"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func TestConstraintsFixedAndReset(t *testing.T) {
	f := NewForm()
	p := NewPanel(f)
	if p.SetParent(f) != nil || p.SetBounds(10, 20, 300, 40) != nil ||
		p.SetHorizontalAlignment(JustifyCenter) != nil || p.SetVerticalAlignment(JustifyEnd) != nil {
		t.Fatal("setup")
	}
	for _, tc := range []struct {
		limits        Constraints
		width, height int
	}{
		{Constraints{MinWidth: 150, MaxWidth: 150, MinHeight: 80, MaxHeight: 80}, 150, 80},
		{Constraints{MaxWidth: 1, MinHeight: 350}, 1, 350},
		{Constraints{}, 300, 40},
	} {
		if err := p.SetConstraints(tc.limits); err != nil {
			t.Fatal(err)
		}
		if p.Constraints() != tc.limits || p.HorizontalAlignment() != JustifyCenter || p.VerticalAlignment() != JustifyEnd ||
			p.Left() != 10 || p.Top() != 20 || p.Width() != tc.width || p.Height() != tc.height {
			t.Fatalf("limits %+v: got %+v", tc.limits, p.placement)
		}
	}
}

func init() {
	extraScenarios["constraints-validation"] = constraintsValidation
}

func TestConstraintsValidation(t *testing.T) {
	runGraphScenario(t, "constraints-validation")
}

func constraintsValidation() {
	d := &alignmentFake{}
	d.live = make(map[backend.Peer]bool)
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	f.SetClientSize(400, 200)
	p := NewPanel(f)
	require(p.SetParent(f) == nil && p.SetAlign(AlignClient) == nil)
	var resized int
	p.SetOnResize(func() { resized++ })
	d.loop = func() {
		require(d.dispatch() == nil && resized == 1)
		limits := Constraints{MaxWidth: 250, MinHeight: 300}
		require(p.SetHorizontalAlignment(JustifyCenter) == nil && p.SetVerticalAlignment(JustifyEnd) == nil)
		require(p.SetConstraints(limits) == nil && p.pendingResize != nil)
		require(p.bounds == (backend.Bounds{X: 75, Y: -100, Width: 250, Height: 300}))
		r := f.runtime.(*application)
		before, calls, writes := p.placement, d.calls, d.writesToLayout
		pending, count := p.pendingResize, len(r.notifications)
		unchanged := func() {
			require(p.placement == before && d.calls == calls && d.writesToLayout == writes)
			require(p.pendingResize == pending && len(r.notifications) == count && resized == 1)
		}
		badH := func() { _ = p.SetHorizontalAlignment(JustifyEnd + 1) }
		badV := func() { _ = p.SetVerticalAlignment(Justify(255)) }
		for _, closing := range []bool{false, true} {
			f.closing = closing
			for _, bad := range []Constraints{
				{MinWidth: -1}, {MaxWidth: -1}, {MinHeight: -1}, {MaxHeight: -1},
				{MinWidth: 200, MaxWidth: 150}, {MinHeight: 200, MaxHeight: 150},
			} {
				caught := backend.Capture(func() { _ = p.SetConstraints(bad) })
				require(caught != nil && caught.Value == "ui: invalid constraints")
				unchanged()
			}
			for _, call := range []func(){badH, badV} {
				caught := backend.Capture(call)
				require(caught != nil && caught.Value == "ui: invalid justification")
				unchanged()
			}
		}
		// Closing also rejects valid writes, including no-ops.
		f.closing = true
		for _, err := range []error{
			p.SetConstraints(limits), p.SetConstraints(Constraints{}),
			p.SetHorizontalAlignment(JustifyCenter), p.SetHorizontalAlignment(JustifyEnd),
			p.SetVerticalAlignment(JustifyEnd), p.SetVerticalAlignment(JustifyStart),
			p.SetWidth(200), p.SetHeight(100), p.SetBounds(0, 0, 200, 100),
		} {
			require(errors.Is(err, errClosing))
		}
		checkAccess := func(want string, offThread bool) {
			for _, call := range []func(){
				func() { p.Constraints() }, func() { p.HorizontalAlignment() }, func() { p.VerticalAlignment() },
				func() { _ = p.SetConstraints(Constraints{MinWidth: -1}) }, badH, badV,
			} {
				var caught *backend.Panic
				if offThread {
					result := make(chan *backend.Panic, 1)
					go func() { result <- backend.Capture(call) }()
					caught = <-result
				} else {
					caught = backend.Capture(call)
				}
				require(caught != nil && caught.Value == want)
			}
		}
		checkAccess("ui: operation requires the UI thread during Run", true)
		f.closing = false
		require(errors.Is(p.SetWidth(200), ErrLayoutManaged) && errors.Is(p.SetHeight(100), ErrLayoutManaged) &&
			errors.Is(p.SetBounds(0, 0, 200, 100), ErrLayoutManaged))
		unchanged()
		require(d.dispatch() == nil && resized == 2)
		p.Destroy()
		f.closing = true
		checkAccess("ui: operation on destroyed component", true)
		checkAccess("ui: operation on destroyed component", false)
		f.closing = false
	}
	require(f.Run() == nil)
}
