//go:build linux && amd64

package gtk4

import "image"

type clipHost struct {
	p                            *clipProbe
	parent, host, canvas, widget uintptr
}

func (p *clipProbe) wrap(kind string, parent, widget uintptr, bounds, clip image.Rectangle) *clipHost {
	a := &p.d.api
	h := &clipHost{p: p, parent: parent, canvas: a.fixedNew(), widget: widget}

	switch kind {
	case "A", "AI", "AH":
		h.host = a.overlayNew()
		a.overlayAdd(h.host, h.canvas)
		a.overlayClip(h.host, h.canvas, 1)
		if kind == "AI" {
			p.overflow(h.canvas, 1)
		}
		if kind == "AH" {
			p.overflow(h.host, 1)
		}
	case "B":
		h.host = h.canvas
		p.overflow(h.host, 1)
	case "C":
		h.host = a.scrollNew()
		a.scrollPolicy(h.host, 3, 3)
		a.scrollChild(h.host, h.canvas)
		a.scrollFocus(a.scrollGetChild(h.host), 0)
	default:
		p.t.Fatal(kind)
	}
	a.put(h.canvas, widget, 0, 0)
	a.put(parent, h.host, 0, 0)
	h.place(bounds, clip)
	return h
}
func (h *clipHost) place(bounds, clip image.Rectangle) {
	a := &h.p.d.api
	offset := bounds.Min.Sub(clip.Min)
	a.size(h.widget, int32(bounds.Dx()), int32(bounds.Dy()))
	a.move(h.canvas, h.widget, float64(offset.X), float64(offset.Y))
	a.size(h.host, int32(clip.Dx()), int32(clip.Dy()))
	a.move(h.parent, h.host, float64(clip.Min.X), float64(clip.Min.Y))
	if clip.Empty() {
		a.visible(h.host, 0)
	} else {
		a.visible(h.host, 1)
	}
}
func (h *clipHost) remove() { h.p.d.api.remove(h.parent, h.host) }

// Compare the entire marker against the assigned rectangle, independently
// of GTK picking. The window origin is (0,0) in the private X server.
func (p *clipProbe) marker(w uintptr, want image.Rectangle) {
	p.pump(55)
	p.snapshot()
	var extra, missing int
	for y := 0; y < len(p.pixels)/(4*p.stride); y++ {
		for x := 0; x < p.stride; x++ {
			in := image.Pt(x, y).In(want)
			if p.ink(x, y) != in {
				if in {
					missing++
				} else {
					extra++
				}
			}
		}
	}
	var r [4]float32
	p.d.api.computeBounds(w, p.root, &r)
	p.t.Logf("clip=%v widget=%v extra=%d missing=%d", want, r, extra, missing)
	p.check(extra+missing == 0, "pixels outside=%d missing=%d", extra, missing)
}
func (p *clipProbe) hit(w uintptr, x, y int, want bool) {
	before := p.clicks[w]
	picked := p.d.descendant(p.pick(x, y), w)
	p.click(x, y)
	n := p.clicks[w] - before
	p.t.Logf("point=%d,%d pick=%v clicks=%d", x, y, picked, n)
	p.check(picked == want && (want && n == 1 || !want && n == 0), "input at %d,%d want=%v", x, y, want)
}
func (p *clipProbe) basic(kind string) {
	a := &p.d.api
	b := p.button()
	bounds := image.Rect(250, 20, 650, 420)
	right := image.Rect(250, 20, 500, 420)
	h := p.wrap(kind, p.root, b, bounds, right)
	for _, clip := range []image.Rectangle{right, image.Rect(400, 20, 650, 420), image.Rect(250, 170, 650, 420), image.Rect(250, 20, 650, 270)} {
		h.place(bounds, clip)
		p.marker(b, clip)
		p.t.Logf("host=%dx%d canvas=%dx%d", a.width(h.host), a.height(h.host), a.width(h.canvas), a.height(h.canvas))
		var r [4]float32
		a.computeBounds(b, p.root, &r)
		p.check(r == [4]float32{250, 20, 400, 400}, "displaced logical widget")
		p.hit(b, 450, 220, true)
		x, y := 250, 20
		if clip.Min == bounds.Min {
			x, y = 649, 419
		}
		p.hit(b, x, y, false)
		if clip == right {
			for _, i := range []int{499, 500, 501} {
				p.hit(b, i, 110, i < 500)
			}
		}
	}
	// First observe native zero requests, then exercise the visibility fallback.
	for _, empty := range []image.Rectangle{image.Rect(250, 20, 250, 420), image.Rect(250, 20, 650, 20), image.Rect(250, 20, 250, 20)} {
		h.place(bounds, right)
		p.pump(55)
		h.place(bounds, empty)
		a.visible(h.host, 1)
		p.pump(55)
		p.snapshot()
		raw := p.clicks[b]
		p.click(250, 20)
		p.t.Logf("raw origin ink=%v clicks=%d", p.ink(250, 20), p.clicks[b]-raw)
		a.setFocus(p.win, b)
		p.check(a.windowFocus(p.win) == b, "focus before hiding")
		p.t.Logf("zero request %v raw host=%dx%d pick=%v", empty, a.width(h.host), a.height(h.host), p.d.descendant(p.pick(250, 20), b))
		a.visible(h.host, 0)
		p.marker(b, empty)
		focus := a.windowFocus(p.win)
		before := p.clicks[b]
		p.key(0x20, true)
		p.key(0x20, false)
		p.pump(400)
		p.t.Logf("empty focus=%x space clicks=%d", focus, p.clicks[b]-before)
		p.hit(b, 250, 20, false)
	}
	h.place(bounds, bounds)
	p.marker(b, bounds)
	p.hit(b, 550, 60, true)
	h.remove()
	for _, first := range []bool{false, true} {
		b = p.button()
		neighbor := p.button()
		add := func() { a.size(neighbor, 150, 400); a.put(p.root, neighbor, 500, 20) }
		if first {
			add()
		}
		h = p.wrap(kind, p.root, b, bounds, right)
		if !first {
			add()
		}
		p.pump(60)
		p.t.Logf("neighbor below host=%v", first)
		p.hit(b, 499, 100, true)
		p.check(p.clicks[neighbor] == 0, "neighbor got inside click")
		p.hit(neighbor, 500, 100, true)
		p.t.Logf("x500 hostClicks=%d neighborClicks=%d", p.clicks[b]-1, p.clicks[neighbor])
		p.check(p.clicks[b] == 1, "button got outside click")
		h.remove()
		a.remove(p.root, neighbor)
	}
}
