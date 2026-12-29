//go:build linux && amd64

package gtk4

import (
	"image"
	"math"
)

func rectEdges(r image.Rectangle) [4]float64 {
	return [4]float64{float64(r.Min.X), float64(r.Min.Y), float64(r.Max.X), float64(r.Max.Y)}
}

// Transform both endpoints directly. Reconstructing the far edge from a
// rounded width would add another rounding step precisely at the test point.
func (p *clipProbe) windowEdges(w uintptr) [4]float64 {
	var point func(uintptr, uintptr, *[2]float32, *[2]float32) int32
	p.bind(&point, "gtk_widget_compute_point")
	a := &p.d.api
	var lo, hi [2]float32
	size := [2]float32{float32(a.width(w)), float32(a.height(w))}
	if point(w, p.win, &[2]float32{}, &lo) == 0 || point(w, p.win, &size, &hi) == 0 {
		p.t.Fatal("cannot map allocation into window")
	}
	return [4]float64{float64(lo[0]), float64(lo[1]), float64(hi[0]), float64(hi[1])}
}

func (p *clipProbe) fractional(kind string, eps float64, widget uintptr, bounds, clip image.Rectangle) (uintptr, [4]float64) {
	return p.fractionalAgainst(kind, eps, widget, bounds, clip, rectEdges(bounds))
}

func (p *clipProbe) fractionalAgainst(kind string, eps float64, widget uintptr, bounds, clip image.Rectangle, reference [4]float64) (uintptr, [4]float64) {
	a := &p.d.api
	p.t.Logf("%s eps=%g Bounds=%v Clip=%v", kind, eps, bounds, clip)
	parent, request, local := p.root, bounds, clip
	var outer uintptr
	if kind == "B3" {
		outer, parent = a.overlayNew(), a.fixedNew()
		a.overlayAdd(outer, parent)
		a.overlayClip(outer, parent, 1)
		p.overflow(outer, 1)
		a.size(outer, int32(clip.Dx()), int32(clip.Dy()))
		a.put(p.root, outer, float64(clip.Min.X), float64(clip.Min.Y))
		request, local = bounds.Sub(clip.Min), clip.Sub(clip.Min)
	}
	h := p.wrap("AH", parent, widget, request, local)
	host := h.host
	if outer != 0 {
		host = outer
	}
	if clip.Empty() {
		a.visible(host, 0)
		return host, [4]float64{}
	}
	x, y := float64(local.Min.X), float64(local.Min.Y)
	d := bounds.Min.Sub(clip.Min)
	dx, dy := float64(d.X), float64(d.Y)
	want := rectEdges(clip)
	switch kind {
	case "AH":
	case "B1", "B3":
		a.move(parent, h.host, x-eps, y-eps)
		a.move(h.canvas, widget, dx+eps, dy+eps)
		for i := range want {
			want[i] -= eps
		}
	case "B2":
		var scale func(uintptr, float32, float32) uintptr
		var set func(uintptr, uintptr, uintptr)
		var unref func(uintptr)
		p.bind(&scale, "gsk_transform_scale")
		p.bind(&set, "gtk_fixed_set_child_transform")
		p.bind(&unref, "gsk_transform_unref")
		// Scale consumes the translation. GtkFixed keeps its own reference.
		apply := func(fixed, child uintptr, tx, ty, sx, sy float64) {
			tr := a.translate(0, &[2]float32{float32(tx), float32(ty)})
			tr = scale(tr, float32(sx), float32(sy))
			set(fixed, child, tr)
			unref(tr)
		}
		w, height := float64(clip.Dx()), float64(clip.Dy())
		sx, sy := (w-eps)/w, (height-eps)/height
		apply(parent, h.host, x, y, sx, sy)
		apply(h.canvas, widget, dx/sx, dy/sy, 1/sx, 1/sy)
		want[2] -= eps
		want[3] -= eps
	default:
		p.t.Fatal(kind)
	}
	p.pump(45)
	measure := func(name string, w uintptr, expected [4]float64) [4]float64 {
		got := p.windowEdges(w)
		var localBounds [4]float32
		p.check(a.computeBounds(w, a.widgetParent(w), &localBounds) != 0, "missing local bounds")
		width, height := clip.Dx(), clip.Dy()
		if name == "content" {
			p.check(float64(a.width(w)) == reference[2]-reference[0] && float64(a.height(w)) == reference[3]-reference[1], "content native size")
		} else {
			p.check(a.width(w) == int32(width) && a.height(w) == int32(height), "wrapper native size")
		}
		p.t.Logf("%s allocation=%dx%d parentXYWH=%v windowLTRB=%v want=%v", name, a.width(w), a.height(w), localBounds, got, expected)
		for i, v := range got {
			// Allow float32 composition error below the smallest correction.
			tolerance := 0.0002
			if kind == "AH" || name == "outer" {
				tolerance = 0
			}
			p.check(math.Abs(v-expected[i]) <= tolerance, "%s edge=%d got=%g want=%g", name, i, v, expected[i])
		}
		return got
	}
	edge := measure("host", h.host, want)
	if outer != 0 {
		o := measure("outer", outer, rectEdges(clip))
		edge = [4]float64{max(edge[0], o[0]), max(edge[1], o[1]), min(edge[2], o[2]), min(edge[3], o[3])}
		p.t.Logf("B3 intersection=%v", edge)
	}
	measure("content", widget, reference)
	return host, edge
}

func (p *clipProbe) fractionalMinimum() {
	a := &p.d.api
	var setChild func(uintptr, uintptr)
	p.bind(&setChild, "gtk_button_set_child")
	run := func(id string, bounds, clip image.Rectangle, minimum image.Point) {
		p.t.Logf("%s minimum=%v", id, minimum)
		button := func() uintptr {
			b, child := p.button(), a.fixedNew()
			a.size(child, int32(minimum.X), int32(minimum.Y))
			setChild(b, child)
			return b
		}
		b := button()
		a.size(b, int32(bounds.Dx()), int32(bounds.Dy()))
		a.put(p.root, b, float64(bounds.Min.X), float64(bounds.Min.Y))
		p.pump(45)
		ref := p.windowEdges(b)
		a.remove(p.root, b)
		want := bounds
		want.Max = bounds.Min.Add(image.Pt(max(bounds.Dx(), minimum.X), max(bounds.Dy(), minimum.Y)))
		p.check(ref == rectEdges(want), "%s unwrapped reference=%v want=%v", id, ref, want)
		for _, kind := range []string{"B1", "B3", "B2"} {
			host, _ := p.fractionalAgainst(kind, .01, button(), bounds, clip, ref)
			a.remove(p.root, host)
		}
	}
	run("9", image.Rect(20, 20, 820, 640), image.Rect(20, 20, 270, 180), image.Pt(900, 700))
	for _, axis := range []string{"X", "Y"} {
		size := func(n int) image.Point {
			if axis == "Y" {
				return image.Pt(100, n)
			}
			return image.Pt(n, 100)
		}
		rect := func(n int) image.Rectangle {
			return image.Rectangle{Max: size(n)}.Add(image.Pt(20, 20))
		}
		for _, row := range [][2]int{{100, 250}, {300, 250}, {500, 250}, {500, 400}} {
			run("9a "+axis, rect(400), rect(row[1]), size(row[0]))
		}
	}
}
