package layout

import (
	"math"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func rect(x, y, w, h int) backend.Bounds {
	return backend.Bounds{X: x, Y: y, Width: w, Height: h}
}

func TestContent(t *testing.T) {
	padding := Insets{16, 8, 24, 12}
	if !padding.Valid() || !(Insets{}).Valid() {
		t.Fatal("valid insets rejected")
	}
	for _, margins := range []Insets{{Left: -1}, {Top: -1}, {Right: -1}, {Bottom: -1}} {
		if margins.Valid() {
			t.Errorf("accepted negative margins %v", margins)
		}
	}
	if got := Content(400, 300, padding); got != rect(16, 8, 360, 280) {
		t.Fatal(got)
	}
	padding.Right, padding.Bottom = math.MaxInt, math.MaxInt
	if got := Content(10, 5, padding); got != rect(16, 8, 0, 0) {
		t.Fatal(got)
	}
}

func TestStripOrder(t *testing.T) {
	content := Content(800, 600, Insets{16, 16, 16, 16})
	client := rect(216, 64, 568, 520)
	for _, tc := range []struct {
		first, second Align
		a, b          backend.Bounds
	}{
		{AlignTop, AlignLeft, rect(16, 16, 768, 48), rect(16, 64, 200, 520)},
		{AlignLeft, AlignTop, rect(16, 16, 200, 568), rect(216, 16, 568, 48)},
	} {
		rest := content
		for _, step := range []struct {
			align Align
			want  backend.Bounds
		}{
			{tc.first, tc.a}, {tc.second, tc.b}, {AlignClient, client}, {AlignClient, client},
		} {
			bounds, clip, next := Strip(rest, step.align, 200, 48, Insets{})
			if bounds != step.want || clip != step.want {
				t.Errorf("align %d in %v: got %v clip %v want %v", step.align, rest, bounds, clip, step.want)
			}
			rest = next
		}
		if rest != client {
			t.Fatal(rest)
		}
	}
}

func TestAdjacentMargins(t *testing.T) {
	content := rect(0, 0, 500, 100)
	_, _, rest := Strip(content, AlignLeft, 200, 1, Insets{Right: 8})
	for _, tc := range []struct{ area, want backend.Bounds }{
		{rest, rect(220, 0, 280, 100)},
		{content, rect(12, 0, 488, 100)},
	} {
		b, c, r := Strip(tc.area, AlignClient, 1, 1, Insets{Left: 12})
		if b != tc.want || c != b || r != tc.area {
			t.Fatalf("got %v clip %v rest %v", b, c, r)
		}
	}
}

func TestStripClipping(t *testing.T) {
	for _, tc := range []struct{ width, visible, rest int }{
		{500, 200, 290}, {180, 170, 0}, {500, 200, 290},
	} {
		b, c, r := Strip(rect(0, 0, tc.width, 100), AlignLeft, 200, 1, Insets{Right: 10})
		if b != rect(0, 0, 200, 100) || c != rect(0, 0, tc.visible, 100) || r != rect(tc.width-tc.rest, 0, tc.rest, 100) {
			t.Fatalf("got %v clip %v rest %v", b, c, r)
		}
		client, clip, _ := Strip(r, AlignClient, 1, 1, Insets{})
		if clip != r || client != rect(r.X, 0, max(1, tc.rest), 100) {
			t.Fatalf("client %v clip %v", client, clip)
		}
	}
}

func TestFarEdges(t *testing.T) {
	for _, tc := range []struct {
		align            Align
		width, height    int
		want, clip, rest backend.Bounds
	}{
		{AlignRight, 50, 1, rect(140, 24, 50, 80), rect(140, 24, 50, 80), rect(10, 20, 124, 100)},
		{AlignRight, 200, 1, rect(-10, 24, 200, 80), rect(16, 24, 174, 80), rect(10, 20, 0, 100)},
		{AlignBottom, 1, 30, rect(16, 74, 174, 30), rect(16, 74, 174, 30), rect(10, 20, 200, 50)},
		{AlignBottom, 1, 130, rect(16, -26, 174, 130), rect(16, 24, 174, 80), rect(10, 20, 200, 0)},
	} {
		b, c, r := Strip(rect(10, 20, 200, 100), tc.align, tc.width, tc.height, Insets{6, 4, 20, 16})
		if b != tc.want || c != tc.clip || r != tc.rest {
			t.Errorf("%+v: got %v clip %v rest %v", tc, b, c, r)
		}
	}
}

func TestContentAnchors(t *testing.T) {
	base := rect(0, 10, 30, 40)
	old := rect(16, 16, 100, 100)
	content := rect(24, 12, 80, 50)
	for _, h := range []struct {
		a    Anchors
		x, w int
	}{
		{0, 0, 30}, {Left, 8, 30}, {Right, -12, 30}, {Left | Right, 8, 10},
	} {
		for _, v := range []struct {
			a    Anchors
			y, h int
		}{
			{0, 10, 40}, {Top, 6, 40}, {Bottom, -44, 40}, {Top | Bottom, 6, 1},
		} {
			got := ResolveContent(base, old, content, h.a|v.a)
			if want := rect(h.x, v.y, h.w, v.h); got != want {
				t.Errorf("%04b: got %v want %v", h.a|v.a, got, want)
			}
		}
	}
}
