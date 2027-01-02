//go:build linux && amd64

package ui

import (
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

func init() { extraScenarios["constraints-cycles"] = cyclesScenario }

func TestNativeConstraintsCycles(t *testing.T) { cyclesRun(t, "constraints-cycles") }

// XImage prefix on Linux/amd64. Read the entire form in device pixels.
func cyclesScreenshot(lib, display uintptr, scale int32) func() []uint32 {
	type xImage struct {
		width, height, offset, format                   int32
		data                                            *uint32
		order, unit, bitOrder, pad, depth, stride, bits int32
	}
	var root func(uintptr) uintptr
	var get func(uintptr, uintptr, int32, int32, uint32, uint32, uintptr, int32) *xImage
	var destroy func(*xImage) int32
	purego.RegisterLibFunc(&root, lib, "XDefaultRootWindow")
	purego.RegisterLibFunc(&get, lib, "XGetImage")
	purego.RegisterLibFunc(&destroy, lib, "XDestroyImage")
	size := uint32(scale * 400)
	return func() []uint32 {
		im := get(display, root(display), 0, 0, size, size, ^uintptr(0), 2)
		require(im != nil)
		defer destroy(im)
		require(im.depth == 24 && im.bits == 32 && im.order == 0 && im.stride == int32(size)*4)
		pixels := slices.Clone(unsafe.Slice(im.data, size*size))
		for i := range pixels {
			pixels[i] &= 0xffffff
		}
		return pixels
	}
}

func cyclesScenario() {
	f := NewForm()
	f.SetClientSize(400, 400)
	root, outer, inner := NewPanel(f), NewPanel(f), NewPanel(f)
	require(root.SetBounds(0, 0, 400, 400) == nil && root.SetParent(f) == nil)
	center := func(p, parent *Panel, lo, hi int) {
		require(p.SetConstraints(Constraints{MinWidth: lo, MinHeight: lo, MaxWidth: hi, MaxHeight: hi}) == nil)
		require(p.SetHorizontalAlignment(JustifyCenter) == nil && p.SetVerticalAlignment(JustifyCenter) == nil)
		require(p.SetAlign(AlignClient) == nil && p.SetParent(parent) == nil)
	}
	center(outer, root, 250, 360)
	center(inner, outer, 260, 330)
	edit := NewEdit(f)
	edit.SetText("Golphi 123")
	require(edit.SetBounds(20, 105, 215, 42) == nil && edit.SetParent(inner) == nil)
	buttons := [2]*Button{NewButton(f), NewButton(f)}
	clicks := make(chan int, 4)
	for i, b := range buttons {
		require(b.SetBounds(20+110*i, 175, 90, 50) == nil && b.SetParent(inner) == nil)
		b.SetOnClick(func() { clicks <- i })
	}
	d := observeAlignment()
	d.start = func() {
		app := f.runtime.(*application)
		lib := d.library()
		handle := func(c *component) uintptr { return d.handle(app, c) }
		window := handle(&f.component)
		probe := newStackProbeWithCSS(lib, alignedCSS)
		bind := func(fn any, name string) { purego.RegisterLibFunc(fn, lib, name) }
		var sync func(uintptr, int32) int32
		var settings func() uintptr
		var set func(uintptr, string, int32, uintptr)
		var focusOnClick func(uintptr, int32)
		var factor func(uintptr) int32
		var delegate func(uintptr) uintptr
		var cursor func(uintptr, uintptr, *[4]float32, uintptr)
		var point func(uintptr, uintptr, *[2]float32, *[2]float32) int32
		var width, height func(uintptr) int32
		bind(&sync, "XSync")
		bind(&settings, "gtk_settings_get_default")
		bind(&set, "g_object_set")
		bind(&focusOnClick, "gtk_widget_set_focus_on_click")
		bind(&factor, "gtk_widget_get_scale_factor")
		bind(&delegate, "gtk_editable_get_delegate")
		bind(&cursor, "gtk_text_compute_cursor_extents")
		bind(&point, "gtk_widget_compute_point")
		bind(&width, "gtk_widget_get_width")
		bind(&height, "gtk_widget_get_height")
		set(settings(), "gtk-cursor-blink", 0, 0)
		set(settings(), "gtk-enable-animations", 0, 0)
		for _, b := range buttons {
			focusOnClick(handle(&b.component), 0)
		}
		probe.addClass(handle(&buttons[1].component), "a")
		scale := factor(window)
		require(fmt.Sprint(scale) == os.Getenv("GDK_SCALE"))
		host := func(c *component) uintptr { return probe.parent(probe.parent(handle(c))) }
		track := cyclesTrack(lib, host(&root.component))
		controls := []*component{&root.component, &outer.component, &inner.component, &edit.component, &buttons[0].component, &buttons[1].component}
		var ids []backend.Peer
		for _, c := range controls {
			ids = append(ids, app.peers[c])
		}
		identity := func() bool {
			_, _, same := track()
			for i, c := range controls {
				same = same && app.peers[c] == ids[i]
			}
			return same
		}
		position := func(w uintptr, x, y float32) [2]float32 {
			var pos [2]float32
			require(point(w, window, &[2]float32{x, y}, &pos) != 0)
			return pos
		}
		// Sample both ends of each allocation and the text and caret origins.
		geometry := func(caret int) []float32 {
			var v []float32
			for _, c := range controls {
				for _, r := range []*backend.Bounds{&c.bounds, c.clip} {
					if r != nil {
						v = append(v, float32(r.X), float32(r.Y), float32(r.Width), float32(r.Height))
					}
				}
				for _, w := range []uintptr{host(c), handle(c)} {
					a, b := position(w, 0, 0), position(w, float32(width(w)), float32(height(w)))
					v = append(v, a[0], a[1], b[0], b[1])
				}
			}
			text := delegate(handle(&edit.component))
			for _, index := range []int{0, caret} {
				var rect [4]float32
				cursor(text, uintptr(index), &rect, 0)
				p := position(text, rect[0], rect[1])
				v = append(v, p[0], p[1], rect[2], rect[3])
			}
			return v
		}
		painted := make(chan struct{}, 1)
		watch := func() { afterVisibilityPaint(lib, window, func() { painted <- struct{}{} }) }
		watch()
		go func() {
			x := openExtendedControlInput()
			defer x.close()
			<-painted
			screenshot := cyclesScreenshot(lib, x.display, scale)
			x.click(190*scale, 160*scale)
			x.key("End")
			x.key("Left")
			var reference []float32
			var image []uint32
			var state backend.InputState
			var maxDelta float64
			var maxPixels, first int
			for cycle := 0; cycle <= 100; cycle++ {
				same := true
				if cycle > 0 {
					for _, n := range []int{399, 251, 250, 127, 1, 250, 400} {
						alignedCall(func() { require(root.SetBounds(0, 0, n, n) == nil); watch() })
						<-painted
						alignedCall(func() {
							same = identity() && same
							if cycle == 1 {
								fmt.Printf("size=%d outer=%v clip=%v inner=%v clip=%v\n", n, outer.bounds, *outer.clip, inner.bounds, *inner.clip)
							}
						})
					}
				}
				var input backend.InputState
				var g []float32
				picks := [2]int{-1, -1}
				alignedCall(func() {
					var err error
					input, err = d.SnapshotInput(app.peers[&edit.component])
					require(err == nil && edit.Text() == input.Text)
					g = geometry(input.Caret)
					for i := range buttons {
						for w := probe.pick(window, float64(100+110*i), 235, 0); w != 0; w = probe.parent(w) {
							for j, b := range buttons {
								if w == handle(&b.component) {
									picks[i] = j
								}
							}
						}
					}
				})
				pixels := screenshot()
				if cycle == 0 {
					require(input.Focused && input.Text == "Golphi 123" && input.Caret == 9 && input.Anchor == 9)
					require(pixels[235*scale*400*scale+100*scale] == 0xff00ff && pixels[235*scale*400*scale+210*scale] == 0xffff)
					reference, image, state = g, pixels, input
					fmt.Printf("scale=%d geometry=%v input=%+v\n", scale, g, input)
				}
				var delta float64
				require(len(g) == len(reference))
				for i, v := range g {
					delta = max(delta, math.Abs(float64(v-reference[i])))
				}
				changed := 0
				for i, v := range pixels {
					if v != image[i] {
						changed++
					}
				}
				actual := [2]int{-1, -1}
				for i := range buttons {
					require(x.motion(x.display, 0, int32(100+110*i)*scale, 235*scale, 0) != 0)
					require(x.button(x.display, 1, 1, 0) != 0 && x.button(x.display, 1, 0, 0) != 0)
					sync(x.display, 0)
					select {
					case actual[i] = <-clicks:
					case <-time.After(time.Second):
					}
				}
				fmt.Printf("cycle=%d delta=%g pixels=%d input=%+v picks=%v clicks=%v identity=%t\n", cycle, delta, changed, input, picks, actual, same)
				maxDelta, maxPixels = max(maxDelta, delta), max(maxPixels, changed)
				if !same || delta != 0 || changed != 0 || input != state || picks != [2]int{0, 1} || actual != picks {
					if cycle == 0 {
						panic("bad reference")
					}
					if first == 0 {
						first = cycle
						fmt.Printf("first mismatch geometry=%v\n", g)
					}
				}
			}
			x.delay(x.motion(x.display, 0, 450*scale, 450*scale, 0))
			alignedCall(func() {
				root.Destroy()
				watch()
			})
			<-painted
			alignedCall(func() {
				for i, c := range controls {
					require(c.Destroyed() && app.peers[c] == 0 && d.destroyed[ids[i]] && d.destroyCalls[ids[i]] == 1)
				}
				total, released, _ := track()
				fmt.Printf("after removal released=%d/%d\n", released, total)
			})
			// GTK can retain the last click target (a button label) until the
			// next click. Exercise the now empty form before closing it.
			x.click(210*scale, 235*scale)
			alignedCall(func() {
				require(len(clicks) == 0)
				total, released, _ := track()
				fmt.Printf("scale=%d returns=100 first=%d maxDelta=%g maxPixels=%d released=%d/%d\n", scale, first, maxDelta, maxPixels, released, total)
				require(released == total && first == 0)
				f.Destroy()
			})
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
}
