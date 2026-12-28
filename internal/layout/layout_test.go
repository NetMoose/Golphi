package layout

import (
	"github.com/NetMoose/Golphi/internal/backend"
	"testing"
)

func TestEdges(t *testing.T) {
	b := backend.Bounds{X: 10, Y: 20, Width: 30, Height: 40}
	for _, h := range []struct {
		a    Anchors
		x, w int
	}{{0, 10, 30}, {Left, 10, 30}, {Right, -10, 30}, {Left | Right, 10, 10}} {
		for _, v := range []struct {
			a    Anchors
			y, h int
		}{{0, 20, 40}, {Top, 20, 40}, {Bottom, -30, 40}, {Top | Bottom, 20, 1}} {
			got := Resolve(b, 100, 100, 80, 50, h.a|v.a)
			if want := (backend.Bounds{X: h.x, Y: v.y, Width: h.w, Height: v.h}); got != want {
				t.Errorf("%04b: got %v want %v", h.a|v.a, got, want)
			}
		}
	}
}
func TestNestedRoundTrip(t *testing.T) {
	b := backend.Bounds{X: 250, Y: 80, Width: 630, Height: 470}
	child := backend.Bounds{X: 600, Y: 10, Width: 60, Height: 20}
	for _, s := range [][4]int{{640, 420, 370, 290}, {1, 1, 1, 1}, {900, 600, 630, 470}} {
		p := Resolve(b, 900, 600, s[0], s[1], Left|Top|Right|Bottom)
		if p != (backend.Bounds{X: 250, Y: 80, Width: s[2], Height: s[3]}) {
			t.Fatal(p)
		}
		c := Resolve(child, b.Width, b.Height, p.Width, p.Height, Right)
		if c.X != s[2]-30 || c.Width != 60 {
			t.Fatal(c)
		}
	}
}
