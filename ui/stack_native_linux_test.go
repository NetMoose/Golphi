//go:build linux && amd64

package ui

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

func init() { extraScenarios["control-stack"] = controlStackScenario }

// Requires an isolated 24-bit Xvfb display without a window manager.
func TestNativeControlStack(t *testing.T) {
	runExtendedControlsScenario(t, "control-stack")
}

type stackDriver struct{ nativeObserver }

func (d *stackDriver) PrepareTree(c backend.TreeChange) (backend.TreeTransaction, error) {
	if c.FromAttached && c.ToAttached {
		// GTK removes B before looking up the destination. A missing target
		// forces native rollback before the peer generation changes.
		c.Target = ^backend.Peer(0)
	}
	return d.Driver.PrepareTree(c)
}

func controlStackScenario() {
	f := NewForm()
	f.SetClientSize(320, 180)
	panel := NewPanel(f)
	require(panel.SetBounds(20, 20, 280, 140) == nil && panel.SetParent(f) == nil)
	a, b := NewButton(f), NewButton(f)
	a.SetText("A")
	b.SetText("B")
	require(a.SetBounds(60, 20, 180, 90) == nil && b.SetBounds(10, 20, 180, 90) == nil)
	require(b.SetParent(panel) == nil && a.SetParent(panel) == nil)
	snapshot := panel.Controls()
	var clicks string
	a.SetOnClick(func() { clicks += "A" })
	b.SetOnClick(func() { clicks += "B" })

	d := &stackDriver{nativeObserver{Driver: newDriver(), destroyed: make(map[backend.Peer]bool), destroyCalls: make(map[backend.Peer]int)}}
	newDriver = func() backend.Driver { return d }
	d.start = func() {
		app := f.runtime.(*application)
		state := reflect.ValueOf(d.Driver).Elem()
		handle := func(c *component) uintptr {
			id := app.peers[c]
			return uintptr(state.FieldByName("peers").MapIndex(reflect.ValueOf(id)).Elem().FieldByName("handle").Uint())
		}
		probe := newStackProbe(uintptr(state.FieldByName("library").Uint()))
		go func() {
			x := openExtendedControlInput()
			defer x.close()
			call := func(fn func()) {
				done := make(chan struct{})
				require(Post(func() { fn(); close(done) }) == nil)
				<-done
			}
			// A different color for each phase excludes stale frames.
			for _, phase := range []struct {
				name  string
				color uint32
			}{{"startup", 0xff00ff}, {"reattach", 0x00ffff}, {"rollback", 0xffff00}} {
				call(func() {
					switch phase.name {
					case "reattach":
						require(panel.SetParent(nil) == nil && panel.SetParent(f) == nil)
					case "rollback":
						var failure *backend.TreeFailure
						require(errors.As(b.SetParent(f), &failure) && !failure.Fatal())
						require(failure.Cause.Error() == "unknown GTK peer" && b.Parent() == panel)
					}
					require(slices.Equal(snapshot, []Control{b, a}) && slices.Equal(panel.Controls(), snapshot))
					require(panel.Control(0) == b && panel.Control(1) == a)
					probe.addClass(handle(&a.component), phase.name)
					clicks = ""
				})
				// Sample the overlap and a point where only B should be visible.
				deadline := time.Now().Add(2 * time.Second)
				for {
					time.Sleep(15 * time.Millisecond)
					pixel, rear := probe.pixel(x.display, stackX), probe.pixel(x.display, 50)
					if pixel == phase.color && rear == 0x0000ff {
						break
					}
					if time.Now().After(deadline) {
						panic(fmt.Sprintf("%s overlap/B pixels #%06x/#%06x, want #%06x/#0000ff", phase.name, pixel, rear, phase.color))
					}
				}
				call(func() {
					target := probe.pick(handle(&f.component), stackX, stackY, 0)
					for target != 0 && target != handle(&a.component) {
						target = probe.parent(target)
					}
					require(target != 0 && clicks == "")
				})
				x.click(stackX, stackY)
				call(func() {
					fmt.Printf("%s: B,A pixel=#%06x pick=A clicks=%q\n", phase.name, phase.color, clicks)
					require(clicks == "A")
				})
			}
			call(f.Destroy)
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
}

// Inside both buttons, clear of their labels and focus outlines.
const stackX, stackY = 140, 62

type stackProbe struct {
	addClass func(uintptr, string)
	pick     func(uintptr, float64, float64, uint32) uintptr
	parent   func(uintptr) uintptr
	pixel    func(uintptr, int32) uint32
}

func newStackProbe(lib uintptr) stackProbe {
	bind := func(fn any, name string) { purego.RegisterLibFunc(fn, lib, name) }
	var p stackProbe
	bind(&p.addClass, "gtk_widget_add_css_class")
	bind(&p.pick, "gtk_widget_pick")
	bind(&p.parent, "gtk_widget_get_parent")
	var cssNew, display func() uintptr
	var load func(uintptr, string, int64)
	var add func(uintptr, uintptr, uint32)
	var unref func(uintptr)
	bind(&cssNew, "gtk_css_provider_new")
	bind(&display, "gdk_display_get_default")
	bind(&load, "gtk_css_provider_load_from_data")
	bind(&add, "gtk_style_context_add_provider_for_display")
	bind(&unref, "g_object_unref")
	css := cssNew()
	load(css, "button {background: #0000ff; transition: none;} button.startup {background: #ff00ff;} button.reattach {background: #00ffff;} button.rollback {background: #ffff00;}", -1)
	add(display(), css, 800)
	unref(css)

	// XImage prefix for Linux/amd64, as in the GTK fraction pixel tests.
	type xImage struct {
		width, height, offset, format                   int32
		data                                            *uint32
		order, unit, bitOrder, pad, depth, stride, bits int32
	}
	var root func(uintptr) uintptr
	var get func(uintptr, uintptr, int32, int32, uint32, uint32, uintptr, int32) *xImage
	var destroy func(*xImage) int32
	bind(&root, "XDefaultRootWindow")
	bind(&get, "XGetImage")
	bind(&destroy, "XDestroyImage")
	p.pixel = func(d uintptr, x int32) uint32 {
		const zPixmap = 2
		im := get(d, root(d), x, stackY, 1, 1, ^uintptr(0), zPixmap)
		require(im != nil)
		defer destroy(im)
		require(im.depth == 24 && im.bits == 32 && im.order == 0)
		return *im.data & 0xffffff
	}
	return p
}
