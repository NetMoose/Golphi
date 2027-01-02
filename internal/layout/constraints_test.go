package layout

import (
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func TestConstrainedAnchorCombinations(t *testing.T) {
	// Negative near insets on both axes. Single far anchors keep the original
	// far edge relative to the moving content even when the size is clamped.
	old, next := rect(16, 20, 600, 500), rect(24, 16, 610, 480)
	base := rect(0, 10, 200, 80)
	c := Constraints{Limits{MaxWidth: 150, MinHeight: 101}, JustifyCenter, JustifyEnd}
	for _, h := range []struct {
		a Anchors
		x int
	}{{0, 0}, {Left, 8}, {Right, 68}, {Left | Right, 38}} {
		for _, v := range []struct {
			a Anchors
			y int
		}{{0, 10}, {Top, 6}, {Bottom, -35}, {Top | Bottom, -35}} {
			got := c.ResolveContent(base, old, next, h.a|v.a)
			if want := rect(h.x, v.y, 150, 101); got != want {
				t.Errorf("%04b: got %v want %v", h.a|v.a, got, want)
			}
		}
	}
}

func TestConstrainedAnchorRoundTrip(t *testing.T) {
	base, old := rect(20, 20, 560, 560), rect(0, 0, 600, 600)
	for j := JustifyStart; j <= JustifyEnd; j++ {
		c := Constraints{Limits{300, 300, 700, 700}, j, j}
		for _, step := range []struct {
			parent, size int
			start        [3]int
		}{
			{600, 560, [3]int{20, 20, 20}},
			{1000, 700, [3]int{20, 150, 280}},
			{1200, 700, [3]int{20, 250, 480}},
			{500, 460, [3]int{20, 20, 20}},
			{250, 300, [3]int{20, -25, -70}},
			{19, 300, [3]int{20, -141, -301}}, // Desired span is -21.
			{600, 560, [3]int{20, 20, 20}},
		} {
			got := c.ResolveContent(base, old, rect(0, 0, step.parent, step.parent), Left|Right|Top|Bottom)
			if want := rect(step.start[j], step.start[j], step.size, step.size); got != want {
				t.Errorf("justify %d parent %d: got %v want %v", j, step.parent, got, want)
			}
		}
	}
}

func TestConstrainedEdges(t *testing.T) {
	for _, step := range []struct{ limit, width int }{{200, 200}, {400, 300}} {
		c := Constraints{Limits: Limits{MaxWidth: step.limit}}
		b, clip, rest := c.Strip(rect(0, 0, 800, 600), AlignLeft, 300, 1, Insets{})
		if b != rect(0, 0, step.width, 600) || clip != b || rest != rect(step.width, 0, 800-step.width, 600) {
			t.Errorf("max %d: got %v clip %v rest %v", step.limit, b, clip, rest)
		}
	}
	for j := JustifyStart; j <= JustifyEnd; j++ {
		c := Constraints{Limits{MaxWidth: 400}, j, j}
		b, clip, rest := c.Strip(rect(0, 0, 800, 600), AlignTop, 1, 48, Insets{})
		if b != rect(int(j)*200, 0, 400, 48) || clip != b || rest != rect(0, 48, 800, 552) {
			t.Errorf("toolbar %d: got %v clip %v rest %v", j, b, clip, rest)
		}
		for _, tc := range []struct {
			align      Align
			want, rest backend.Bounds
		}{
			{AlignLeft, rect(10, 20, 300, 300), rect(210, 20, 0, 200)},
			{AlignRight, rect(-90, 20, 300, 300), rect(10, 20, 0, 200)},
			{AlignTop, rect(10, 20, 300, 300), rect(10, 220, 200, 0)},
			{AlignBottom, rect(10, -80, 300, 300), rect(10, 20, 200, 0)},
		} {
			area := rect(10, 20, 200, 200)
			c.Limits = Limits{MinWidth: 300, MinHeight: 300}
			want := tc.want
			if tc.align == AlignLeft || tc.align == AlignRight {
				want.Y -= int(j) * 50
			} else {
				want.X -= int(j) * 50
			}
			b, clip, rest := c.Strip(area, tc.align, 1, 1, Insets{})
			if b != want || clip != area || rest != tc.rest {
				t.Errorf("edge %d justify %d: got %v clip %v rest %v want %v %v %v", tc.align, j, b, clip, rest, want, area, tc.rest)
			}
		}
	}
}

func TestClientJustification(t *testing.T) {
	for _, tc := range []struct {
		width, left, right int
		x                  [3]int
	}{
		{800, 20, 40, [3]int{20, 190, 360}},
		{249, 0, 0, [3]int{0, -76, -151}},
		{551, 0, 0, [3]int{0, 75, 151}},
	} {
		for j := JustifyStart; j <= JustifyEnd; j++ {
			c := Constraints{Limits{MinWidth: 400, MaxWidth: 400}, j, JustifyStart}
			area := rect(0, 0, tc.width, 100)
			b, clip, rest := c.Strip(area, AlignClient, 1, 1, Insets{Left: tc.left, Right: tc.right})
			visible := rect(tc.x[j], 0, 400, 100)
			if tc.width < 400 {
				visible = area
			}
			if b != rect(tc.x[j], 0, 400, 100) || clip != visible || rest != area {
				t.Errorf("width %d justify %d: got %v clip %v rest %v", tc.width, j, b, clip, rest)
			}
		}
	}
}

func TestConstrainedSharedRemainder(t *testing.T) {
	client := rect(0, 0, 800, 600)
	for _, width := range []int{400, 600} {
		c := Constraints{Limits{MaxWidth: width}, JustifyCenter, JustifyStart}
		b, clip, rest := c.Strip(client, AlignClient, 1, 1, Insets{})
		if b != rect((800-width)/2, 0, width, 600) || clip != b || rest != client {
			t.Fatalf("client %v clip %v rest %v", b, clip, rest)
		}
		client = rest
	}
	_, _, rest := Strip(client, AlignLeft, 250, 1, Insets{})
	_, _, rest = Strip(rest, AlignRight, 300, 1, Insets{})
	if rest != rect(250, 0, 250, 600) {
		t.Fatal(rest)
	}
	c := Constraints{Limits{MinWidth: 400}, JustifyCenter, JustifyStart}
	for _, step := range []struct {
		width, x, visible int
	}{{250, 175, 230}, {270, 185, 250}, {15, 60, 0}, {270, 185, 250}, {250, 175, 230}} {
		rest.Width = step.width
		b, clip, next := c.Strip(rest, AlignClient, 1, 1, Insets{Left: 10, Right: 10})
		if b != rect(step.x, 0, 400, 600) || clip != rect(260, 0, step.visible, 600) || next != rest {
			t.Errorf("width %d: got %v clip %v rest %v", step.width, b, clip, next)
		}
	}
}
