package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() {
	extraScenarios["resize-order"] = resizeOrder
	extraScenarios["resize-clip"] = resizeClip
	extraScenarios["resize-life"] = resizeLife
	extraScenarios["resize-panic"] = resizePanic
}

func TestResizeDelivery(t *testing.T) {
	for _, name := range []string{"resize-order", "resize-life", "resize-panic"} {
		t.Run(name, func(t *testing.T) { runGraphScenario(t, name) })
	}
}

func resizeFixture() (*treeFake, *Form, *Panel, *Panel) {
	d := &treeFake{}
	d.live = make(map[backend.Peer]bool)
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	f.SetClientSize(900, 600)
	a, b := NewPanel(f), NewPanel(f)
	for _, p := range []*Panel{a, b} {
		require(p.SetParent(f) == nil)
		sizePanel(p, 200)
	}
	return d, f, a, b
}

func sizePanel(p *Panel, w int) { require(p.SetBounds(1, 2, w, 100) == nil) }

func resizeOrder() {
	d, f, a, b := resizeFixture()
	// Attachment and peer order are deliberately opposite to creation.
	require(a.SetParent(nil) == nil && a.SetParent(f) == nil)
	require(f.Control(0) == b && f.Control(1) == a)
	inner := NewPanel(f)
	require(inner.SetParent(a) == nil)
	var calls string
	register := func(c Container, name string) {
		c.SetOnResize(func() { calls += name })
	}
	register(f, "F")
	register(a, "A")
	register(b, "B")
	register(inner, "I")
	d.loop = func() {
		r := f.runtime.(*application)
		r.now = func() time.Time { return time.Time{} }
		turn := func(want string) {
			require(r.dispatch() == nil)
			if calls != want {
				panic("expected " + want + ", got " + calls)
			}
			calls = ""
		}
		require(calls == "")
		turn("FAIB")
		turn("")
		// Freeze the snapshot before reparenting, with an ordinary
		// notification between the two available resize slots.
		r.enqueueEvent(func() bool { require(b.SetParent(a) == nil); return true })
		sizePanel(b, 250)
		r.enqueueEvent(func() bool { calls += "X"; return true })
		sizePanel(a, 250)
		r.enqueueEvent(func() bool { calls += "Y"; return true })
		r.now = func() time.Time {
			if calls == "A" {
				return time.Time{}.Add(turnDuration)
			}
			return time.Time{}
		}
		turn("A")
		r.now = func() time.Time { return time.Time{} }
		turn("XBY")
		turn("")
		require(b.SetParent(f) == nil)
		r.enqueueEvent(func() bool { sizePanel(a, 300); require(b.SetParent(a) == nil); return true })
		sizePanel(b, 300)
		turn("B")
		turn("A")

		// Parent changes the pending child twice. The final rectangle
		// is visible to the one child callback in the same snapshot.
		sizePanel(b, 200)
		turn("B")
		a.SetOnResize(func() { calls += "A"; sizePanel(b, 300); sizePanel(b, 420) })
		b.SetOnResize(func() { _, _, w, _ := b.Bounds(); require(w == 420); calls += "B" })
		sizePanel(a, 350)
		sizePanel(b, 250)
		turn("AB")
		sizePanel(b, 200)
		register(b, "B")
		turn("B")
		a.SetOnResize(func() { calls += "A"; sizePanel(b, 200) })
		sizePanel(a, 400)
		sizePanel(b, 250)
		turn("A")
		turn("")
		// A new interval after nil is outside the current snapshot.
		a.SetOnResize(func() {
			calls += "A"
			b.SetOnResize(nil)
			register(b, "N")
			sizePanel(b, 260)
		})
		sizePanel(b, 250)
		sizePanel(a, 450)
		turn("A")
		turn("N")
		// Canceling A releases its resize slot to B, ahead of X.
		r.enqueueEvent(func() bool { a.SetOnResize(nil); return true })
		sizePanel(a, 500)
		r.enqueueEvent(func() bool { calls += "X"; return true })
		sizePanel(b, 310)
		turn("NX")
	}
	require(f.Run() == nil)
}

func resizeLife() {
	d, f, a, b := resizeFixture()
	d.loop = func() {
		r := f.runtime.(*application)
		r.now = func() time.Time { return time.Time{} }
		count := 0
		a.SetOnResize(func() {
			require(r.depth == 1)
			count++
			if count == 1 {
				sizePanel(a, 300)
				require(r.dispatch() == nil && count == 1)
			} else {
				sizePanel(a, 320)
				sizePanel(a, 300)
			}
		})
		require(a.SetBounds(7, 8, 200, 100) == nil && a.SetAnchors(AnchorBottom) == nil)
		require(!r.hasWork())
		sizePanel(a, 250)
		for _, want := range []int{1, 2, 2} {
			require(d.dispatch() == nil && count == want)
		}

		b.SetOnResize(func() { panic("stale") })
		sizePanel(b, 210)
		require(b.SetParent(a) == nil)
		b.SetOnResize(func() { count++ })
		require(d.dispatch() == nil && count == 3)
		sizePanel(b, 220)
		require(a.SetParent(nil) == nil)
		require(d.dispatch() == nil && count == 3)
		a.SetOnResize(nil)
		require(a.SetParent(f) == nil)
		require(d.dispatch() == nil && count == 4)
		sizePanel(b, 230)
		a.Destroy()
		require(d.dispatch() == nil && count == 4)

		// New panels join the next turn. Keep both queues busy and
		// verify a resize callback consumes one call from the budget.
		posts, resizes := 0, 0
		for range 40 {
			require(Post(func() { posts++ }) == nil)
		}
		r.enqueueEvent(func() bool {
			for range 40 {
				p := NewPanel(f)
				p.SetOnResize(func() { resizes++ })
				require(p.SetParent(f) == nil)
			}
			return true
		})
		require(d.dispatch() == nil && resizes == 0 && posts == turnLimit-1)
		require(d.dispatch() == nil && posts == 40 && posts+resizes == 2*turnLimit-1)
		require(d.dispatch() == nil && resizes == 40 && !r.hasWork())
	}
	require(f.Run() == nil)
}

func resizePanic() {
	d, f, a, _ := resizeFixture()
	f.SetOnResize(func() { panic("resize failure") })
	delivered := false
	a.SetOnResize(func() { delivered = true })
	d.loop = func() { require(d.dispatch() != nil) }
	err := f.Run()
	require(err != nil && strings.Contains(err.Error(), "resize failure") && !delivered)
}

func TestPanelClippingAloneDoesNotResize(t *testing.T) { runGraphScenario(t, "resize-clip") }
func resizeClip() {
	d, f, a, b := resizeFixture()
	require(a.SetBounds(0, 0, 250, 300) == nil && b.SetBounds(0, 0, 400, 300) == nil && b.SetParent(a) == nil)
	var c Container = b
	calls := 0
	c.SetOnResize(func() { calls++ })
	d.loop = func() {
		for _, width := range []int{250, 400, 250} {
			require(a.SetBounds(0, 0, width, 300) == nil && d.dispatch() == nil)
			w, h := c.ClientSize()
			require(w == 400 && h == 300 && calls == 1)
		}
	}
	require(f.Run() == nil)
}
