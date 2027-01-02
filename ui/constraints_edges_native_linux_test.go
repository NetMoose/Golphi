//go:build linux && amd64

package ui

import (
	"fmt"
	"os"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

func init() {
	extraScenarios["constraints-edges"] = func() { edgesScenario(false) }
	extraScenarios["constraints-natural"] = func() { edgesScenario(true) }
	extraScenarios["constraints-tree"] = edgesTreeScenario
}

// Use an isolated 24-bit Xvfb without a window manager, at least 600×600 logical pixels.
func TestNativeConstraintsEdges(t *testing.T) {
	for _, name := range []string{"constraints-edges", "constraints-natural", "constraints-tree"} {
		t.Run(name, func(t *testing.T) { cyclesRun(t, name) })
	}
}

func edgesScale(lib, window uintptr) int32 {
	var factor func(uintptr) int32
	purego.RegisterLibFunc(&factor, lib, "gtk_widget_get_scale_factor")
	scale := factor(window)
	require(fmt.Sprint(scale) == os.Getenv("GDK_SCALE"))
	return scale
}

// Observe the XTest press before GTK decides whether to emit clicked on release.
func edgesObserve(lib uintptr, presses, signals *string) func(widget uintptr, name string) {
	var legacy func() uintptr
	var phase func(uintptr, int32)
	var add func(uintptr, uintptr)
	var eventType func(uintptr) int32
	var connect func(uintptr, string, uintptr, uintptr, uintptr, uint32) uint64
	purego.RegisterLibFunc(&legacy, lib, "gtk_event_controller_legacy_new")
	purego.RegisterLibFunc(&phase, lib, "gtk_event_controller_set_propagation_phase")
	purego.RegisterLibFunc(&add, lib, "gtk_widget_add_controller")
	purego.RegisterLibFunc(&eventType, lib, "gdk_event_get_event_type")
	purego.RegisterLibFunc(&connect, lib, "g_signal_connect_data")
	return func(widget uintptr, name string) {
		c := legacy()
		phase(c, 1) // GTK_PHASE_CAPTURE
		callback := purego.NewCallback(func(_, event, _ uintptr) int32 {
			if eventType(event) == 2 { // GDK_BUTTON_PRESS
				*presses += name
			}
			return 0
		})
		require(connect(c, "event", callback, 0, 0, 0) != 0)
		add(widget, c)
		clicked := purego.NewCallback(func(uintptr, uintptr) { *signals += name })
		require(connect(widget, "clicked", clicked, 0, 0, 0) != 0)
	}
}

func edgesScenario(natural bool) {
	f := NewForm()
	f.SetClientSize(600, 600)
	a := NewButton(f)
	require(a.SetAlign(AlignClient) == nil && a.SetMargins(250, 250, 100, 100) == nil)
	require(a.SetConstraints(Constraints{MinWidth: 401, MinHeight: 401}) == nil)
	require(a.SetHorizontalAlignment(JustifyCenter) == nil && a.SetVerticalAlignment(JustifyCenter) == nil)
	require(a.SetParent(f) == nil)
	var clicks string
	a.SetOnClick(func() { clicks += "A" })
	// Compare B's natural 80×80 edge with a 100×100 button clipped
	// to the same 80×80 slot. The two can differ on activation.
	type seam struct {
		name string
		x, y int
		b    *Button
	}
	seams := []seam{
		{"left", 170, 335, NewButton(f)},
		{"right", 500, 335, NewButton(f)},
		{"top", 335, 170, NewButton(f)},
		{"bottom", 335, 500, NewButton(f)},
	}
	for _, s := range seams {
		if natural {
			require(s.b.SetBounds(s.x, s.y, 80, 80) == nil && s.b.SetParent(f) == nil)
		} else {
			require(s.b.SetAlign(AlignClient) == nil && s.b.SetMargins(s.x, s.y, 520-s.x, 520-s.y) == nil)
			require(s.b.SetConstraints(Constraints{MinWidth: 100, MinHeight: 100}) == nil && s.b.SetParent(f) == nil)
		}
		s.b.SetOnClick(func() { clicks += "B" })
	}
	d := observeAlignment()
	d.start = func() {
		app := f.runtime.(*application)
		handle := func(c *component) uintptr { return d.handle(app, c) }
		window := handle(&f.component)
		scale := edgesScale(d.library(), window)
		p := newStackProbeWithCSS(d.library(), alignedCSS)
		var presses, signals string
		observe := edgesObserve(d.library(), &presses, &signals)
		observe(handle(&a.component), "A")
		for _, s := range seams {
			observe(handle(&s.b.component), "B")
			p.addClass(handle(&s.b.component), "a")
		}
		painted := make(chan struct{}, 1)
		watch := func() { afterVisibilityPaint(d.library(), window, func() { painted <- struct{}{} }) }
		watch()
		go func() {
			x := openExtendedControlInput()
			defer x.close()
			<-painted
			alignedCall(func() {
				fmt.Printf("scale=%d A=%v clip=%v\n", scale, a.bounds, a.clip)
				require(a.bounds == (backend.Bounds{X: 174, Y: 174, Width: 401, Height: 401}) && *a.clip == (backend.Bounds{X: 250, Y: 250, Width: 250, Height: 250}))
			})
			check := func(s seam, neighbor bool, order string, delta int) {
				start := s.name == "left" || s.name == "top"
				col, row := 500+delta, 375
				if start {
					col = 250 + delta
				}
				if s.name == "top" || s.name == "bottom" {
					col, row = row, col
				}
				px, py := int32(col)*scale, int32(row)*scale
				pixel := p.pixelAt(x.display, px, py)
				for dx := range scale {
					for dy := range scale {
						require(p.pixelAt(x.display, px+dx, py+dy) == pixel)
					}
				}
				visible := ""
				if col >= 250 && col < 500 && row >= 250 && row < 500 {
					visible = "A"
				} else if neighbor {
					visible = "B"
				}
				var candidates, picked string
				alignedCall(func() {
					// Pick each clip host independently, in its own local coordinates.
					hit := func(c *component, left, top int) bool {
						host := p.parent(p.parent(handle(c)))
						return p.pickButton(host, handle(c), 0, col-left, row-top) == "A"
					}
					if hit(&a.component, 250, 250) {
						candidates += "A"
					}
					if neighbor && hit(&s.b.component, s.x, s.y) {
						candidates += "B"
					}
					picked = p.pickButton(window, handle(&a.component), handle(&s.b.component), col, row)
				})
				x.click(px, py)
				alignedCall(func() {
					fmt.Printf("%s neighbor=%t order=%s (%d,%d) #%06x candidates=%q pick=%q press=%q clicked=%q clicks=%q\n", s.name, neighbor, order, col, row, pixel, candidates, picked, presses, signals, clicks)
					require(pixel == zBoundaryColors[visible])
					if delta == 0 && neighbor {
						require(candidates == visible || candidates == "AB")
					} else {
						require(candidates == visible || (delta == 0 && !start && candidates == "A"))
					}
					expected := candidates
					if candidates == "AB" {
						expected = order[1:]
					}
					require(picked == expected && presses == picked && signals == clicks)
					// GTK can deliver a press at the natural trailing edge of B
					// without activating it. A must never receive the click in this case.
					if natural && start && delta == 0 && picked == "B" {
						require(clicks == "" || clicks == picked)
					} else {
						require(clicks == picked)
					}
					presses, signals, clicks = "", "", ""
				})
			}
			for _, neighbor := range []bool{true, false} {
				if natural && !neighbor {
					break
				}
				for _, order := range []string{"BA", "AB"} {
					alignedCall(func() {
						for _, s := range seams {
							require(s.b.SetVisible(neighbor) == nil)
						}
						if order == "BA" {
							require(a.BringToFront() == nil)
						} else {
							require(a.SendToBack() == nil)
						}
						watch()
					})
					<-painted
					for _, s := range seams {
						for _, delta := range []int{-1, 0, 1} {
							check(s, neighbor, order, delta)
						}
					}
				}
			}
			alignedCall(f.Destroy)
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
}

func edgesTreeScenario() {
	f := NewForm()
	f.SetClientSize(520, 240)
	left, right := NewPanel(f), NewPanel(f)
	var hits string
	for i, parent := range []*Panel{left, right} {
		require(parent.SetBounds(260*i, 0, 240, 210) == nil && parent.SetParent(f) == nil)
		bg := NewButton(f)
		require(bg.SetAlign(AlignClient) == nil && bg.SetParent(parent) == nil)
		bg.SetOnClick(func() { hits += "LR"[i : i+1] })
	}
	outer := NewPanel(f)
	inner := NewPanel(outer)
	require(outer.SetAlign(AlignClient) == nil && outer.SetMargins(20, 20, 20, 20) == nil)
	require(outer.SetConstraints(Constraints{MinWidth: 300, MinHeight: 240}) == nil)
	require(outer.SetHorizontalAlignment(JustifyCenter) == nil && outer.SetVerticalAlignment(JustifyCenter) == nil)
	require(outer.SetParent(left) == nil && inner.SetAlign(AlignClient) == nil && inner.SetParent(outer) == nil)
	edit, memo := NewEdit(inner), NewMemo(inner)
	require(edit.SetBounds(40, 40, 240, 50) == nil && edit.SetParent(inner) == nil)
	require(memo.SetBounds(40, 110, 240, 110) == nil && memo.SetParent(inner) == nil)
	var changes string
	edit.SetOnChange(func() { changes += "E" })
	memo.SetOnChange(func() { changes += "M" })
	d := observeAlignment()
	d.start = func() {
		app := f.runtime.(*application)
		window := d.handle(app, &f.component)
		scale := edgesScale(d.library(), window)
		p := newStackProbeWithCSS(d.library(), alignedCSS)
		painted := make(chan struct{}, 1)
		watch := func() { afterVisibilityPaint(d.library(), window, func() { painted <- struct{}{} }) }
		watch()
		go func() {
			x := openExtendedControlInput()
			defer x.close()
			<-painted
			paint := func(fn func()) { alignedCall(func() { fn(); watch() }); <-painted }
			peers := map[*component]backend.Peer{}
			var track func() (int, int, bool)
			alignedCall(func() {
				for _, c := range []*component{&outer.component, &inner.component, &edit.component, &memo.component} {
					peers[c] = app.peers[c]
				}
				for _, panel := range []*Panel{outer, inner} {
					panel.SetOnResize(func() { panic("unexpected panel resize") })
				}
				track = cyclesTrack(d.library(), p.parent(p.parent(d.handle(app, &outer.component))))
			})
			check := func(stage, e, m, events string) {
				alignedCall(func() {
					for c, id := range peers {
						require(id != 0 && app.peers[c] == id)
					}
					_, _, same := track()
					require(same)
					native := func(c *component) string {
						text, err := d.Driver.Text(peers[c])
						require(err == nil)
						return text
					}
					state, err := d.SnapshotInput(peers[&edit.component])
					require(err == nil)
					fmt.Printf("%s outer=%v clip=%v edit=%q focused=%t memo=%q changes=%q\n", stage, outer.bounds, outer.clip, edit.Text(), state.Focused, memo.Text(), changes)
					require(edit.Text() == e && native(&edit.component) == e && memo.Text() == m && native(&memo.component) == m && changes == events)
				})
			}
			click := func(col, row int32) { x.click(col*scale, row*scale) }
			background := func(col, row int32, button string) {
				require(p.pixelAt(x.display, col*scale, row*scale) == zBoundaryColors["A"])
				click(col, row)
				alignedCall(func() { require(hits == button); hits = "" })
			}
			check("partial", "", "", "")
			background(15, 50, "L")
			click(80, 140)
			x.key("m")
			click(80, 50)
			x.key("e")
			check("before empty", "e", "m", "ME")
			paint(func() {
				state, err := d.SnapshotInput(peers[&edit.component])
				require(err == nil && state.Focused)
				require(outer.SetMargins(220, 20, 20, 20) == nil)
				require(outer.Visible() && outer.clip.Width == 0 && inner.clip.Width == 0)
			})
			check("empty", "e", "m", "ME")
			background(220, 50, "L")
			background(80, 140, "L")
			paint(func() { require(outer.SetMargins(20, 20, 20, 20) == nil) })
			click(80, 50)
			x.key("End")
			x.key("x")
			check("restored", "ex", "m", "MEE")
			paint(func() { require(outer.SetVisible(false) == nil) })
			background(80, 50, "L")
			paint(func() { require(outer.SetVisible(true) == nil) })
			click(80, 140)
			x.key("Control_L", "End")
			x.key("y")
			check("shown", "ex", "my", "MEEM")
			paint(func() { require(outer.SetParent(right) == nil) })
			background(80, 140, "L")
			alignedCall(func() {
				// The GTK tree transaction replaces peers on reparenting a subtree containing Edit.
				total, released, _ := track()
				fmt.Printf("reparent released GTK widgets=%d/%d\n", released, total)
				require(total == released)
				for c, id := range peers {
					require(app.peers[c] != id)
					peers[c] = app.peers[c]
				}
				track = cyclesTrack(d.library(), p.parent(p.parent(d.handle(app, &outer.component))))
			})
			check("reparented", "ex", "my", "MEEM")
			click(340, 50)
			x.key("End")
			x.key("z")
			check("moved", "exz", "my", "MEEME")
			paint(func() { require(outer.SendToBack() == nil) })
			background(340, 140, "R")
			paint(func() { require(outer.BringToFront() == nil) })
			click(340, 140)
			x.key("Control_L", "End")
			x.key("a")
			check("raised", "exz", "mya", "MEEMEM")
			background(275, 50, "R")
			paint(outer.Destroy)
			background(340, 140, "R")
			alignedCall(func() {
				for c, id := range peers {
					require(c.Destroyed() && app.peers[c] == 0 && d.destroyed[id] && d.destroyCalls[id] == 1)
				}
				total, released, _ := track()
				fmt.Printf("released GTK widgets=%d/%d peers=%d changes=%q\n", released, total, len(peers), changes)
				require(total == released && changes == "MEEMEM")
				f.Destroy()
			})
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
}
