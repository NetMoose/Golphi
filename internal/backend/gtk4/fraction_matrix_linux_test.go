//go:build linux && amd64

package gtk4

import "image"

// Build a physical-pixel reference from two independent full-size controls.
// The captured background is preserved outside each intended crop.
func (p *clipProbe) fractionReference(scale int, area image.Rectangle, clips []image.Rectangle, pair string, visible int) []uint32 {
	a := &p.d.api
	want := p.fractionPixels(scale, area)
	stride := area.Dx() * scale
	for i, r := range clips {
		if visible&(1<<i) == 0 {
			continue
		}
		b := r
		if pair[i] == 'K' {
			b = r.Inset(-12)
		}
		button := p.fractionButton(i, b)
		a.put(p.root, button, float64(b.Min.X), float64(b.Min.Y))
		src := p.fractionPixels(scale, r)
		for y := 0; y < r.Dy()*scale; y++ {
			dst := ((r.Min.Y-area.Min.Y)*scale+y)*stride + (r.Min.X-area.Min.X)*scale
			width := r.Dx() * scale
			copy(want[dst:dst+width], src[y*width:(y+1)*width])
		}
		a.remove(p.root, button)
	}
	return want
}

func (p *clipProbe) fractionMatrix(scale int, area image.Rectangle, kind string) {
	for _, axis := range []string{"X", "Y"} {
		first := image.Rect(420, 420, 500, 500)
		offset := image.Pt(80, 0)
		if axis == "Y" {
			offset = image.Pt(0, 80)
		}
		clips := []image.Rectangle{first, first.Add(offset)}
		for _, pair := range []string{"OO", "KO", "OK", "KK"} {
			// Isolated and joint references, in logical order regardless of stacking.
			var refs [4][]uint32
			for _, mask := range []int{1, 2, 3} {
				refs[mask] = p.fractionReference(scale, area, clips, pair, mask)
			}
			for _, eps := range []float64{.001, .01, .0625, .125} {
				for _, order := range [][]int{{0}, {1}, {0, 1}, {1, 0}} {
					// Reuse each isolated measurement across pairs with the same participant.
					if len(order) == 1 && pair != "KK" && pair != "OO" {
						continue
					}
					p.fractionCase(scale, area, kind, axis, pair, eps, order, clips, refs)
				}
			}
		}
	}
}

func (p *clipProbe) fractionCase(scale int, area image.Rectangle, kind, axis, pair string, eps float64, order []int, clips []image.Rectangle, refs [4][]uint32) {
	a := &p.d.api
	p.t.Logf("case scale=%d %s %g %s %s order=%v", scale, kind, eps, axis, pair, order)
	p.failed = false
	var buttons, hosts []uintptr
	var visible []image.Rectangle
	var edges [][4]float64
	mask := 0
	for _, i := range order {
		r := clips[i]
		bounds := r
		if pair[i] == 'K' {
			bounds = r.Inset(-12)
		}
		b := p.fractionButton(i, bounds)
		host, f := b, rectEdges(r)
		if pair[i] == 'K' {
			host, f = p.fractional(kind, eps, b, bounds, r)
		} else {
			a.put(p.root, b, float64(r.Min.X), float64(r.Min.Y))
		}
		mask |= 1 << i
		hosts = append(hosts, host)
		buttons = append(buttons, b)
		edges = append(edges, f)
		visible = append(visible, r)
	}
	pixels := p.compareFractionPixels(scale, area, p.fractionPixels(scale, area), refs[mask])
	misses := p.fractionPick(eps, buttons, visible, edges)
	wrong := 0
	for _, delta := range []int{-1, 0, 1} {
		x, y := 500*scale+delta, 460*scale
		if axis == "Y" {
			x, y = y, x
		}
		before := [2]int{}
		for j, b := range buttons {
			before[order[j]] = p.clicks[b]
		}
		p.click(x, y)
		var got, want [2]int
		for j, b := range buttons {
			i := order[j]
			got[i] = p.clicks[b] - before[i]
			if image.Pt(x/scale, y/scale).In(clips[i]) {
				want[i] = 1
			}
		}
		if got != want {
			wrong++
		}
		p.t.Logf("physical=(%d,%d) want=%v got=%v", x, y, want, got)
	}
	// Probe a representable point between the nominal corrected and original edge.
	u, v := 500-eps/2, 460.
	if axis == "Y" {
		u, v = v, u
	}
	target := p.target(p.client, u, v, 0)
	owner := -1
	if target != 0 && target != p.root && target != p.client {
		owner = -2
	} // wrapper
	for j, b := range buttons {
		if p.d.descendant(target, b) {
			owner = order[j]
		}
	}
	p.t.Logf("RESULT %d %s %g %s %s %v geometryFail=%v pixels=%d pick=%d clicks=%d midpoint=%g owner=%d", scale, kind, eps, axis, pair, order, p.failed, pixels, misses, wrong, 500-eps/2, owner)
	for _, h := range hosts {
		a.remove(p.root, h)
	}
}
