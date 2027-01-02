//go:build linux && amd64

package ui

import (
	"errors"
	"fmt"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() {
	extraScenarios["aligned-clips"] = alignedClipsScenario
	extraScenarios["aligned-show"] = alignedShowScenario
}

// Requires an isolated 24-bit Xvfb display without a window manager.
func TestNativeAlignedLayout(t *testing.T) {
	for _, name := range []string{"aligned-clips", "aligned-show"} {
		t.Run(name, func(t *testing.T) { runExtendedControlsScenario(t, name) })
	}
}

type alignedObserver struct{ failingShowObserver }

func (d *alignedObserver) SetAllocation(id backend.Peer, b backend.Bounds, clip *backend.Bounds) error {
	return d.Driver.(backend.Allocation).SetAllocation(id, b, clip)
}

func (d *alignedObserver) SetSiblingOrder(id, before backend.Peer) error {
	return d.Driver.(backend.SiblingOrder).SetSiblingOrder(id, before)
}

func observeAlignment() *alignedObserver {
	d := &alignedObserver{}
	d.nativeObserver = nativeObserver{Driver: newDriver(), destroyed: make(map[backend.Peer]bool), destroyCalls: make(map[backend.Peer]int)}
	newDriver = func() backend.Driver { return d }
	return d
}

func alignedCall(fn func()) {
	done := make(chan struct{})
	require(Post(func() { fn(); close(done) }) == nil)
	<-done
}

const alignedCSS = `
	window > overlay { background: white; }
	button { background: #ff00ff; min-width: 0; min-height: 0; padding: 0;
	         border: 0; border-radius: 0; outline: none; box-shadow: none; transition: none; }
	button.a { background: #00ffff; }
	button.b { background: #ffff00; }`

func alignedClipsScenario() {
	f := NewForm()
	f.SetClientSize(540, 160)
	root, left, top := NewPanel(f), NewPanel(f), NewPanel(f)
	require(root.SetBounds(0, 0, 500, 140) == nil && root.SetParent(f) == nil)
	require(left.SetWidth(200) == nil && left.SetMargins(0, 0, 10, 0) == nil)
	require(left.SetAlign(AlignLeft) == nil && left.SetParent(root) == nil)
	require(top.SetHeight(60) == nil && top.SetAlign(AlignTop) == nil && top.SetParent(left) == nil)
	// Ancestor clipping at x=170 must reach the nested button at local x=145.
	require(top.SetPadding(25, 0, 0, 0) == nil)
	edit := NewEdit(f)
	require(edit.SetAlign(AlignClient) == nil && edit.SetParent(left) == nil)
	nested, a, b := NewButton(f), NewButton(f), NewButton(f)
	buttons := []*Button{nested, a, b}
	var clicks string
	for i, button := range buttons {
		parent := root
		if button == nested {
			parent = top
		}
		require(button.SetAlign(AlignClient) == nil && button.SetParent(parent) == nil)
		button.SetOnClick(func() { clicks += "LAB"[i : i+1] })
	}
	require(a.BringToFront() == nil)
	d := observeAlignment()
	d.start = func() {
		app := f.runtime.(*application)
		window := d.handle(app, &f.component)
		probe := newStackProbeWithCSS(d.library(), alignedCSS)
		color := func() {
			probe.addClass(d.handle(app, &a.component), "a")
			probe.addClass(d.handle(app, &b.component), "b")
		}
		color()
		painted := make(chan struct{}, 1)
		watch := func() {
			afterVisibilityPaint(d.library(), window, func() { painted <- struct{}{} })
		}
		watch()
		go func() {
			x := openExtendedControlInput()
			defer x.close()
			<-painted
			paint := func(fn func()) {
				alignedCall(func() { fn(); watch() })
				<-painted
			}
			colors := map[string]uint32{"L": 0xff00ff, "A": 0x00ffff, "B": 0xffff00, "": 0xffffff}
			check := func(col int32, visible string, edge bool) {
				pixel := probe.pixelAt(x.display, col, 30)
				var picked string
				alignedCall(func() {
					for node := probe.pick(window, float64(col), 30, 0); node != 0; node = probe.parent(node) {
						for i, button := range buttons {
							if node == d.handle(app, &button.component) {
								picked = "LAB"[i : i+1]
							}
						}
					}
				})
				x.click(col, 30)
				alignedCall(func() {
					fmt.Printf("x=%d pixel=#%06x pick=%q clicks=%q\n", col, pixel, picked, clicks)
					require(pixel == colors[visible] && clicks == picked)
					// GTK may include the trailing input edge over a free background.
					require(picked == visible || (edge && picked == "L"))
					clicks = ""
				})
			}
			alignedCall(func() {
				require(left.Width() == 200 && top.Width() == 200 && a.Width() == 290 && b.bounds == a.bounds)
				for _, p := range []*Panel{left, top} {
					p.SetOnResize(func() { panic("clip-only change resized panel") })
				}
			})
			check(199, "L", false)
			check(200, "", true)
			check(201, "", false)
			check(210, "A", false)

			x.click(80, 95)
			x.key("x")
			x.key("Shift_L", "Left")
			input := func() backend.InputState {
				state, err := d.SnapshotInput(app.peers[&edit.component])
				require(err == nil && state.Focused && state.Text == "x")
				return state
			}
			var before backend.InputState
			paint(func() {
				before = input()
				require(before.Anchor != before.Caret)
				require(root.SetWidth(180) == nil)
				require(left.Width() == 200 && top.Width() == 200 && nested.Width() == 175)
				require(a.Visible() && b.Visible() && a.Width() == 1 && a.bounds == b.bounds)
				fmt.Printf("compressed left=%v nested=%v clients=%v input=%+v\n", left.bounds, nested.bounds, a.bounds, before)
			})
			alignedCall(func() { require(input() == before) })
			check(169, "L", false)
			check(170, "", true)
			check(171, "", false)
			check(180, "", false)
			check(181, "", false)
			check(210, "", false)

			x.click(80, 95)
			x.key("End")
			paint(func() {
				before = input()
				require(root.SetWidth(500) == nil)
				require(a.Width() == 290 && a.bounds == b.bounds && a.ZIndex() > b.ZIndex())
			})
			alignedCall(func() { require(input() == before) })
			x.key("z")
			alignedCall(func() {
				fmt.Printf("focused Edit after restore %q\n", edit.Text())
				require(edit.Text() == "xz")
			})
			check(199, "L", false)
			check(210, "A", false)
			paint(func() {
				require(left.SetMargins(0, 0, 0, 0) == nil && b.BringToFront() == nil)
			})
			check(199, "L", false)
			check(200, "B", false)
			check(201, "B", false)
			// Materialize with an already clipped ancestor and empty clients.
			// Replaying Bounds alone here would expose the nested button at x=171.
			paint(func() {
				require(left.SetMargins(0, 0, 10, 0) == nil && root.SetWidth(180) == nil)
				left.SetOnResize(nil)
				top.SetOnResize(nil)
				old := app.peers[&b.component]
				require(root.SetParent(nil) == nil && root.SetParent(f) == nil)
				require(app.peers[&b.component] != old && root.Control(2) == b)
				color()
			})
			check(169, "L", false)
			check(171, "", false)
			check(180, "", false)
			paint(func() { require(root.SetWidth(500) == nil) })
			check(210, "B", false)
			alignedCall(f.Destroy)
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
}

func alignedShowScenario() {
	f := NewForm()
	f.SetClientSize(400, 200)
	root := NewPanel(f)
	require(root.SetBounds(0, 0, 300, 180) == nil && root.SetParent(f) == nil)
	a, b, c, client := NewPanel(f), NewPanel(f), NewPanel(f), NewPanel(f)
	var notices string
	for i, panel := range []*Panel{a, b, c, client} {
		if panel == client {
			require(panel.SetAlign(AlignClient) == nil)
		} else {
			require(panel.SetHeight(40) == nil && panel.SetAlign(AlignTop) == nil)
		}
		require(panel.SetParent(root) == nil)
		panel.SetOnResize(func() { notices += "ABCD"[i : i+1] })
	}
	require(c.LayoutBefore(b) == nil && c.SendToBack() == nil)
	marker := NewButton(f)
	require(marker.SetAlign(AlignClient) == nil && marker.SetParent(a) == nil)
	d := observeAlignment()
	d.start = func() {
		app := f.runtime.(*application)
		window := d.handle(app, &f.component)
		probe := newStackProbeWithCSS(d.library(), alignedCSS)
		x := openExtendedControlInput()
		// Read inside the very first after-paint callback. A later frame
		// could conceal a stale placement on show.
		type frame [5]uint32
		painted := make(chan frame, 1)
		watch := func() {
			afterVisibilityPaint(d.library(), window, func() {
				pixel := func(col, row int32) uint32 { return probe.pixelAt(x.display, col, row) }
				painted <- frame{pixel(20, 20), pixel(9, 100), pixel(10, 100), pixel(329, 100), pixel(330, 100)}
			})
		}
		watch()
		go func() {
			defer x.close()
			const white, pink = 0xffffff, 0xff00ff
			require(<-painted == (frame{pink, white, white, white, white}))
			alignedCall(func() {
				require(notices == "ABCD")
				notices = ""
				old := a.bounds
				require(a.SetVisible(false) == nil && root.SetWidth(340) == nil)
				require(root.SetPadding(10, 5, 10, 5) == nil)
				require(b.LayoutBefore(c) == nil && a.LayoutAfter(c) == nil)
				require(a.bounds == old && marker.Width() == 300 && a.pendingResize == nil)
				require(client.Top() == 85 && client.Height() == 90)
				d.reject = true
				require(errors.Is(a.SetVisible(true), errAfterShow))
				require(!a.Visible() && a.bounds == old && marker.Width() == 300 && a.pendingResize == nil)
				require(client.Top() == 85 && client.Height() == 90)
				watch()
			})
			require(<-painted == (frame{white, white, white, white, white}))
			alignedCall(func() {
				fmt.Printf("hidden A=%v notifications=%q\n", a.bounds, notices)
				require(notices == "BCD")
				notices = ""
				require(a.SetVisible(true) == nil)
				require(a.bounds == (backend.Bounds{X: 10, Y: 85, Width: 320, Height: 40}) && marker.Width() == 320)
				require(client.Top() == 125 && client.Height() == 50)
				watch()
			})
			first := <-painted
			alignedCall(func() {
				fmt.Printf("first show A=%v pixels=%06x notifications=%q\n", a.bounds, first, notices)
				require(first == (frame{white, white, pink, pink, white}) && notices == "AD")
				f.Destroy()
			})
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
}
