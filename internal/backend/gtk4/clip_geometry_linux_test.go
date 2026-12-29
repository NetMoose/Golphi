//go:build linux && amd64

package gtk4

import "image"

func (p *clipProbe) geometry(kind string) {
	a := &p.d.api
	allocation := func(widget, parent uintptr) image.Rectangle {
		var b [4]float32
		p.check(a.computeBounds(widget, parent, &b) != 0, "missing allocation")
		return image.Rect(int(b[0]), int(b[1]), int(b[0]+b[2]), int(b[1]+b[3]))
	}
	probe := func(w uintptr, pt image.Point, want bool) {
		ink := p.ink(pt.X, pt.Y)
		hit := p.d.descendant(p.pick(pt.X, pt.Y), w)
		p.t.Logf("point=%v ink=%t pick=%t want=%t", pt, ink, hit, want)
		p.check(ink == want && hit == want, "pixel/pick at %v", pt)
	}

	// 8. Outer panel clips X, inner panel clips Y. Both children
	// straddle edges of the intersection in window coordinates.
	panel := func(parent uintptr, bounds, clip image.Rectangle) (*clipHost, uintptr) {
		scroll, fixed := a.scrollNew(), a.fixedNew()
		a.scrollPolicy(scroll, 3, 3)
		a.scrollChild(scroll, fixed)
		a.scrollFocus(a.scrollGetChild(scroll), 0)
		return p.wrap(kind, parent, scroll, bounds, clip), fixed
	}
	outer, root := panel(p.root, image.Rect(50, 50, 550, 450), image.Rect(150, 50, 460, 450))
	_, inner := panel(root, image.Rect(50, 40, 450, 360), image.Rect(50, 100, 450, 300))
	marker, button := p.button(), p.button()
	a.size(marker, 100, 110)
	a.put(inner, marker, 0, 0)
	a.size(button, 400, 200)
	a.put(inner, button, 0, 120)
	p.pump(100)
	p.snapshot()
	localMarker, localButton := allocation(marker, inner), allocation(button, inner)
	p.t.Logf("8 intersection=(150,150)-(460,350) local marker=%v button=%v", localMarker, localButton)
	p.check(localMarker == image.Rect(0, 0, 100, 110) && localButton == image.Rect(0, 120, 400, 320), "nested local coordinates")
	probe(marker, image.Pt(170, 149), false)
	probe(marker, image.Pt(149, 170), false)
	probe(marker, image.Pt(170, 170), true)
	for _, pt := range []image.Point{{149, 270}, {150, 270}, {459, 270}, {460, 270}, {461, 270}, {300, 349}, {300, 350}, {300, 351}} {
		want := pt.In(image.Rect(150, 150, 460, 350))
		probe(button, pt, want)
		before := p.clicks[button]
		p.click(pt.X, pt.Y)
		delta := p.clicks[button] - before
		p.t.Logf("8 point=%v clicks=%d", pt, delta)
		p.check((want && delta == 1) || (!want && delta == 0), "nested click %v", pt)
	}
	outer.remove()

	// Measure the native minimum before the host requests logical Bounds.
	var setChild func(uintptr, uintptr)
	var measure func(uintptr, int32, int32, *int32, *int32, *int32, *int32)
	p.bind(&setChild, "gtk_button_set_child")
	p.bind(&measure, "gtk_widget_measure")
	sized := func(w, h int32) uintptr {
		b, child := p.button(), a.fixedNew()
		a.size(child, w, h)
		setChild(b, child)
		var x, y int32
		measure(b, 0, -1, &x, nil, nil, nil)
		measure(b, 1, -1, &y, nil, nil, nil)
		p.t.Logf("native minimum=%dx%d", x, y)
		p.check(x == w && y == h, "expected native minimum %dx%d", w, h)
		return b
	}

	// 9. Request less than the explicit client minimum.
	big := sized(900, 700)
	bounds, clip := image.Rect(20, 20, 820, 640), image.Rect(20, 20, 270, 180)
	h := p.wrap(kind, p.root, big, bounds, clip)
	a.size(p.client, 320, 240)
	a.windowSize(p.win, 1, 1)
	p.pump(200)
	client, host, handle := allocation(p.client, p.win), allocation(h.host, p.root), allocation(big, p.root)
	p.t.Logf("9 min=320x240 client=%v Bounds=%v Clip=%v host=%v handle=%v", client, bounds, clip, host, handle)
	p.check(client == image.Rect(0, 0, 320, 240) && host == clip && handle == image.Rect(20, 20, 920, 720), "client minimum or large child allocation")
	h.remove()
	a.size(p.client, -1, -1)
	a.windowSize(p.win, 800, 620)
	p.pump(200)
	if a.width(p.client) != 800 || a.height(p.client) != 620 {
		p.t.Fatal("9 failed to restore client before 9a")
	}

	// 9a. Transpose the same setup for Y. Check free background first,
	// then add a neighbour behind the host to avoid masking input leaks.
	for _, axis := range []string{"X", "Y"} {
		point := func(u, v int) image.Point {
			if axis == "Y" {
				return image.Pt(v, u)
			}
			return image.Pt(u, v)
		}
		rect := func(n int) image.Rectangle { return image.Rectangle{Min: image.Pt(20, 20), Max: point(20+n, 120)} }
		for _, row := range [][2]int{{100, 250}, {300, 250}, {500, 250}, {500, 400}} {
			minimum, edge := row[0], row[1]
			size := point(minimum, 100)
			n := p.button()
			a.visible(n, 0)
			a.size(n, 100, 100)
			pos := point(20+edge, 20)
			a.put(p.root, n, float64(pos.X), float64(pos.Y))
			w := sized(int32(size.X), int32(size.Y))
			bounds, clip := rect(400), rect(edge)
			h := p.wrap(kind, p.root, w, bounds, clip)
			p.pump(80)
			p.snapshot()
			host, handle := allocation(h.host, p.root), allocation(w, p.root)
			p.t.Logf("9a %s Bounds=%v minimum=%d Clip=%v host=%v handle=%v", axis, bounds, minimum, clip, host, handle)
			p.check(host == clip && handle == rect(max(minimum, 400)), "9a %s allocation", axis)
			probe(w, point(20+edge-1, 70), true)
			probe(w, point(20+edge, 70), false)
			probe(w, point(20+edge+1, 70), false)
			if minimum > 400 {
				probe(w, point(20+450, 70), false)
				probe(w, point(20+499, 70), false)
			}
			a.visible(n, 1)
			p.pump(80)
			for _, offset := range []int{0, 1, 50} {
				at := point(20+edge+offset, 70)
				beforeW, beforeN := p.clicks[w], p.clicks[n]
				p.click(at.X, at.Y)
				dw, dn := p.clicks[w]-beforeW, p.clicks[n]-beforeN
				p.t.Logf("9a %s point=%v button=%d neighbour=%d", axis, at, dw, dn)
				p.check(dw == 0 && dn == 1, "9a %s neighbour click %v", axis, at)
			}
			a.remove(p.root, n)
			h.remove()
		}
	}
}
