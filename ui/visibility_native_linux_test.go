//go:build linux && amd64

package ui

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

func init() { extraScenarios["control-visibility"] = controlVisibilityScenario }

// Requires an isolated 24-bit Xvfb display without a window manager.
func TestNativeControlVisibility(t *testing.T) {
	runExtendedControlsScenario(t, "control-visibility")
}

type visibilityObserver struct{ nativeObserver }

func (d *visibilityObserver) SetControlVisible(id backend.Peer, visible bool) (func() error, error) {
	return d.Driver.(backend.ControlVisibility).SetControlVisible(id, visible)
}

func (d *visibilityObserver) SetBounds(id backend.Peer, bounds backend.Bounds) error {
	return d.Driver.(backend.Geometry).SetBounds(id, bounds)
}

// Sample the first paint, even if a later frame would correct the pixels.
// Flush GTK's connection before reading the root via a second X11 connection.
func afterVisibilityPaint(lib, window uintptr, sample func()) {
	var clockOf, displayOf func(uintptr) uintptr
	var sync func(uintptr)
	var connect func(uintptr, string, uintptr, uintptr, uintptr, uint32) uint64
	var disconnect func(uintptr, uint64)
	purego.RegisterLibFunc(&clockOf, lib, "gtk_widget_get_frame_clock")
	purego.RegisterLibFunc(&displayOf, lib, "gtk_widget_get_display")
	purego.RegisterLibFunc(&sync, lib, "gdk_display_sync")
	purego.RegisterLibFunc(&connect, lib, "g_signal_connect_data")
	purego.RegisterLibFunc(&disconnect, lib, "g_signal_handler_disconnect")
	clock := clockOf(window)
	require(clock != 0)
	var id uint64
	id = connect(clock, "after-paint", purego.NewCallback(func(uintptr, uintptr) {
		disconnect(clock, id)
		sync(displayOf(window))
		sample()
	}), 0, 0, 0)
	require(id != 0)
}

type visibilityTreeDriver struct {
	visibilityObserver
	failPrepare bool
}

func (d *visibilityTreeDriver) PrepareTree(c backend.TreeChange) (backend.TreeTransaction, error) {
	if d.failPrepare {
		d.failPrepare = false
		c.Nodes = slices.Clone(c.Nodes)
		c.Nodes[len(c.Nodes)-1].Bounds.Width = 0 // Force GTK validation to fail inside its fence.
	}
	return d.Driver.PrepareTree(c)
}

func controlVisibilityScenario() {
	f := NewForm()
	f.SetClientSize(460, 220)
	buttons, left, hidden, inner := NewPanel(f), NewPanel(f), NewPanel(f), NewPanel(f)
	require(buttons.SetBounds(10, 10, 180, 90) == nil && buttons.SetParent(f) == nil)
	require(left.SetBounds(10, 110, 230, 100) == nil && left.SetParent(f) == nil)
	require(hidden.SetVisible(false) == nil && hidden.SetBounds(240, 110, 210, 100) == nil && hidden.SetParent(f) == nil)
	require(inner.SetBounds(0, 0, 210, 100) == nil && inner.SetParent(left) == nil)
	edit, other := NewEdit(f), NewEdit(f)
	require(edit.SetBounds(0, 0, 100, 40) == nil && edit.SetParent(inner) == nil)
	require(other.SetBounds(260, 10, 160, 40) == nil && other.SetParent(f) == nil)

	rear, front := NewButton(f), NewButton(f)
	require(front.SetVisible(false) == nil)
	for _, b := range []*Button{rear, front} {
		require(b.SetBounds(0, 0, 160, 80) == nil && b.SetParent(buttons) == nil)
	}
	var clicks string
	rear.SetOnClick(func() { clicks += "A" })
	front.SetOnClick(func() { clicks += "B" })

	d := &visibilityTreeDriver{}
	d.nativeObserver = nativeObserver{Driver: newDriver(), destroyed: make(map[backend.Peer]bool), destroyCalls: make(map[backend.Peer]int)}
	newDriver = func() backend.Driver { return d }
	var destroyed, closed []backend.Peer
	d.start = func() {
		app := f.runtime.(*application)
		handle := func(c *component) uintptr { return d.handle(app, c) }
		window := handle(&f.component)
		probe := newStackProbeWithCSS(d.library(), `
			button { background: #ff00ff; transition: none; }
			button.front { background: #00ffff; }`)
		probe.addClass(handle(&front.component), "front")
		x := openExtendedControlInput()
		first := make(chan uint32, 1)
		afterVisibilityPaint(d.library(), window, func() { first <- probe.pixelAt(x.display, 60, 40) })
		var mapped func(uintptr) int32
		purego.RegisterLibFunc(&mapped, d.library(), "gtk_widget_get_mapped")
		input := func(e *Edit) backend.InputState {
			s, err := d.SnapshotInput(app.peers[&e.component])
			require(err == nil && s.Text == e.Text())
			return s
		}
		identity := func() [4]uintptr {
			return [4]uintptr{handle(&front.component), handle(&buttons.component), handle(&inner.component), handle(&edit.component)}
		}
		initial := identity()
		changes := 0
		edit.SetOnChange(func() {
			changes++
			require(changes == 1 && d.callbackDepth > 0 && input(edit).Focused && edit.Text() == "x")
			require(inner.SetVisible(false) == nil && !input(edit).Focused && edit.Visible())
		})

		go func() {
			defer x.close()
			call := func(fn func()) {
				done := make(chan struct{})
				require(Post(func() { fn(); close(done) }) == nil)
				<-done
			}
			paint := func(fn func()) uint32 {
				call(func() {
					fn()
					afterVisibilityPaint(d.library(), window, func() { first <- probe.pixelAt(x.display, 60, 40) })
				})
				return <-first
			}
			checkButton := func(pixel uint32, want string) {
				call(func() {
					a, b := handle(&rear.component), handle(&front.component)
					pick := probe.pickButton(window, a, b, 60, 40)
					fmt.Printf("overlap pixel=#%06x pick=%s want=%s\n", pixel, pick, want)
					require(pixel == zBoundaryColors[want] && pick == want && clicks == "")
					require(identity() == initial && buttons.Control(0) == rear && front.ZIndex() == 1)
				})
				x.click(60, 40)
				call(func() { require(clicks == want); clicks = "" })
			}
			checkButton(<-first, "A")
			checkButton(paint(func() { require(front.SetVisible(true) == nil) }), "B")
			x.click(300, 30)
			checkButton(paint(func() {
				require(input(other).Focused)
				require(front.SetVisible(false) == nil && front.SetVisible(false) == nil && input(other).Focused)
			}), "A")
			checkButton(paint(func() {
				require(front.SetVisible(true) == nil && front.SetBounds(200, 0, 160, 80) == nil)
			}), "A")
			checkButton(paint(func() {
				require(front.Visible() && mapped(handle(&front.component)) != 0)
				require(probe.pixelAt(x.display, 225, 40) != zBoundaryColors["B"])
				require(front.SetBounds(0, 0, 160, 80) == nil)
			}), "B")

			x.click(45, 130)
			x.key("x")
			call(func() { require(!inner.Visible() && mapped(handle(&edit.component)) == 0) })
			x.click(300, 30)
			x.key("y")
			paint(func() {
				require(input(other).Focused && input(edit).Text == "x" && other.Text() == "y")
				require(edit.SetBounds(100, 50, 100, 40) == nil && inner.SetVisible(true) == nil)
				require(input(other).Focused && !input(edit).Focused && identity() == initial)
			})
			x.key("z")
			call(func() { require(other.Text() == "yz" && changes == 1) })
			x.click(150, 180)
			x.key("Control_L", "a")
			call(func() {
				before := input(edit)
				require(before.Focused && before.Anchor != before.Caret)
				for _, inject := range []bool{true, false} {
					d.failPrepare = inject
					var failure *backend.TreeFailure
					var target Container = hidden
					if inject {
						// A hidden target would fail the focus check before validation.
						target = f
					}
					err := inner.SetParent(target)
					fmt.Printf("move focused subtree, injected preparation error=%v: %v\n", inject, err)
					require(errors.As(err, &failure) && !failure.Fatal() && !d.failPrepare)
					require(inner.Parent() == left && inner.Visible() && input(edit) == before && identity() == initial)
				}
			})
			x.click(300, 30)
			call(func() {
				require(input(other).Focused && inner.SetParent(hidden) == nil)
				require(inner.Visible() && edit.Visible() && mapped(handle(&edit.component)) == 0)
				require(input(other).Focused && input(edit).Text == "x")
			})
			paint(func() { require(inner.SetParent(left) == nil) })
			call(func() {
				require(mapped(handle(&edit.component)) != 0 && input(other).Focused)
				old := app.peers[&edit.component]
				require(inner.SetVisible(false) == nil && inner.SetParent(nil) == nil && !inner.Visible())
				require(app.peers[&edit.component] == 0 && edit.Text() == "x")
				require(inner.SetParent(left) == nil && app.peers[&edit.component] != old)
				require(!inner.Visible() && edit.Visible() && mapped(handle(&edit.component)) == 0)
			})
			paint(func() { require(inner.SetVisible(true) == nil) })
			call(func() {
				require(mapped(handle(&edit.component)) != 0 && input(edit).Text == "x" && changes == 1)
				require(inner.SetVisible(false) == nil && front.SetVisible(false) == nil)
				destroyed = []backend.Peer{app.peers[&inner.component], app.peers[&edit.component]}
				closed = []backend.Peer{app.peers[&front.component], app.peers[&hidden.component]}
				inner.Destroy()
			})
			call(func() {
				for _, id := range destroyed {
					require(d.destroyed[id] && d.destroyCalls[id] == 1)
				}
				result, err := f.Close()
				require(result == CloseAccepted && err == nil)
			})
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
	for _, id := range append(destroyed, closed...) {
		require(d.destroyed[id] && d.destroyCalls[id] == 1)
	}
	driver := reflect.ValueOf(d.Driver).Elem()
	require(driver.FieldByName("peers").Len() == 0 && driver.FieldByName("retired").Len() == 0)
	fmt.Println("Edit x, external yz, hidden detach/reattach, Destroy and close released all GTK peers")
}
