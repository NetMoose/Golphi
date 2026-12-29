//go:build linux && amd64

package gtk4

import (
	"image"
	"time"
	"unsafe"
)

// Capture the actual Xvfb framebuffer. The probe verifies the window origin
// separately and keeps (0,0) clear of buttons to make hover reproducible.
func (p *clipProbe) fractionPixels(scale int, area image.Rectangle) []uint32 {
	p.t.Helper()
	p.motion(0, 0)
	var clockOf func(uintptr) uintptr
	var counter func(uintptr) int64
	var redraw func(uintptr)
	p.bind(&clockOf, "gtk_widget_get_frame_clock")
	p.bind(&counter, "gdk_frame_clock_get_frame_counter")
	p.bind(&redraw, "gtk_widget_queue_draw")
	clock := clockOf(p.win)
	before := counter(clock)
	redraw(p.win)
	deadline := time.Now().Add(2 * time.Second)
	for counter(clock) == before {
		if time.Now().After(deadline) {
			p.t.Fatal("timed out waiting for GTK redraw")
		}
		p.pump(1)
	}

	// XImage prefix on Linux/amd64. Only accept tightly packed XRGB8888.
	type xImage struct {
		width, height, offset, format                   int32
		data                                            *uint32
		order, unit, bitOrder, pad, depth, stride, bits int32
		red, green, blue                                uintptr
	}
	var display func() uintptr
	var xdisplay, root func(uintptr) uintptr
	var get func(uintptr, uintptr, int32, int32, uint32, uint32, uintptr, int32) *xImage
	var destroy func(*xImage) int32
	p.bind(&display, "gdk_display_get_default")
	p.bind(&xdisplay, "gdk_x11_display_get_xdisplay")
	p.bind(&root, "XDefaultRootWindow")
	p.bind(&get, "XGetImage")
	p.bind(&destroy, "XDestroyImage")
	d := xdisplay(display())
	x, y := area.Min.X*scale, area.Min.Y*scale
	w, h := area.Dx()*scale, area.Dy()*scale
	const zPixmap = 2
	im := get(d, root(d), int32(x), int32(y), uint32(w), uint32(h), ^uintptr(0), zPixmap)
	if im == nil {
		p.t.Fatalf("XGetImage failed for %v scale=%d", area, scale)
	}
	defer destroy(im)
	if int(im.width) != w || int(im.height) != h || im.offset != 0 || im.format != zPixmap ||
		im.depth != 24 || im.order != 0 || im.bits != 32 || int(im.stride) != w*4 ||
		im.red != 0xff0000 || im.green != 0xff00 || im.blue != 0xff {
		p.t.Fatalf("unsupported Xvfb image: %+v", im)
	}
	out := make([]uint32, w*h)
	for i, pixel := range unsafe.Slice(im.data, len(out)) {
		out[i] = pixel & 0xffffff
	}
	return out
}

func (p *clipProbe) compareFractionPixels(scale int, area image.Rectangle, got, want []uint32) int {
	p.t.Helper()
	w, h := area.Dx()*scale, area.Dy()*scale
	if len(got) != w*h || len(want) != w*h {
		p.t.Fatalf("invalid %dx%d capture lengths got=%d want=%d", w, h, len(got), len(want))
	}
	first, count := -1, 0
	for i, pixel := range got {
		if pixel != want[i] {
			if first < 0 {
				first = i
			}
			count++
		}
	}
	if count > 0 {
		at := area.Min.Mul(scale).Add(image.Pt(first%w, first/w))
		p.t.Logf("different pixels=%d/%d first physical=%v got=#%06x want=#%06x", count, len(got), at, got[first], want[first])
	}
	return count
}
