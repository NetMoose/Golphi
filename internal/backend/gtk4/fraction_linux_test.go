//go:build linux && amd64

package gtk4

import (
	"image"
	"os"
	"slices"
	"strconv"
)

// Coordinates are logical except XTEST and screen captures, which use physical pixels.
func (p *clipProbe) runFraction(stage string) {
	var factor func(uintptr) int32
	p.bind(&factor, "gtk_widget_get_scale_factor")
	scale := int(factor(p.client))
	if (scale != 1 && scale != 2) || strconv.Itoa(scale) != os.Getenv("GDK_SCALE") {
		p.t.Fatal("unexpected GTK scale", scale)
	}
	p.t.Logf("scale=%d client=800x620", scale)
	a := &p.d.api
	b := p.button()
	a.size(b, 400, 80)
	a.put(p.root, b, 250, 20)
	area := image.Rect(400, 400, 605, 605)
	p.pump(60)
	p.click(550*scale, 60*scale)
	if p.clicks[b] != 1 || p.fractionPixels(scale, image.Rect(550, 60, 551, 61))[0] != 0xff00ff {
		p.t.Fatal("unclipped control")
	}
	a.remove(p.root, b)
	// Verify the origin and scale against both edges of an untransformed marker.
	r := image.Rect(420, 420, 500, 500)
	b = p.fractionButton(0, r)
	a.put(p.root, b, 420, 420)
	pixels := p.fractionPixels(scale, area)
	if !slices.Equal(pixels, p.fractionPixels(scale, area)) {
		p.t.Fatal("unstable reference")
	}
	for i, c := range pixels {
		x, y := i%(area.Dx()*scale), i/(area.Dx()*scale)
		inside := image.Pt(x/scale+400, y/scale+400).In(r)
		if (c != 0xffffff) != inside {
			p.t.Fatalf("physical calibration %d,%d=%x", x, y, c)
		}
	}
	a.remove(p.root, b)
	bounds := r.Inset(-12)
	for _, kind := range []string{"AH", "B1"} {
		eps := 0.0
		if kind == "B1" {
			eps = .002
		}
		b = p.fractionButton(0, bounds)
		host, edge := p.fractional(kind, eps, b, bounds, r)
		p.pump(45)
		p.fractionPick(eps, []uintptr{b}, []image.Rectangle{r}, [][4]float64{edge})
		for _, vertical := range []bool{false, true} {
			for _, x := range []float64{499.997, 499.999, 500, 500.001} {
				u, v := x, 460.0
				if vertical {
					u, v = v, u
				}
				picked := p.d.descendant(p.target(p.client, u, v, 0), b)
				p.t.Logf("calibration %s (%g,%g) picked=%v", kind, u, v, picked)
				if kind == "B1" && (x == 499.997 && !picked || x == 499.999 && picked) {
					p.t.Fatal("control gap not detected")
				}
			}
			for _, dx := range []int{-1, 0, 1} {
				x, y := 500*scale+dx, 460*scale
				if vertical {
					x, y = y, x
				}
				before := p.clicks[b]
				p.click(x, y)
				count := p.clicks[b] - before
				p.t.Logf("%s physical=(%d,%d) clicks=%d", kind, x, y, count)
				if kind == "AH" && scale == 1 && ((dx <= 0 && count != 1) || (dx > 0 && count != 0)) {
					p.t.Fatal("AH control")
				}
			}
		}
		a.remove(p.root, host)
	}
	if p.failed {
		p.t.Fatal("calibration failed")
	}
	if stage != "fraction-control" {
		p.fractionMatrix(scale, area, stage)
		return
	}
	p.fractionalMinimum()
	if p.failed {
		p.t.Fatal("geometry calibration failed")
	}
}

func (p *clipProbe) fractionButton(index int, r image.Rectangle) uintptr {
	b := p.button()
	if index == 1 {
		var addClass func(uintptr, string)
		p.bind(&addClass, "gtk_widget_add_css_class")
		addClass(b, "fraction-second")
	}
	p.d.api.buttonText(b, []string{"L→7", "2↙R"}[index])
	p.d.api.size(b, int32(r.Dx()), int32(r.Dy()))
	return b
}
