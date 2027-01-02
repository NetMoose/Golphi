//go:build linux && amd64

package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() {
	for _, axis := range []string{"X", "Y"} {
		extraScenarios["z-boundary-"+axis] = func() { zBoundaryScenario(axis) }
	}
}

// Requires an isolated 24-bit Xvfb display without a window manager.
func TestNativeZBoundary(t *testing.T) {
	for _, axis := range []string{"X", "Y"} {
		t.Run(axis, func(t *testing.T) { runExtendedControlsScenario(t, "z-boundary-"+axis) })
	}
}

func zBoundaryScenario(axis string) {
	xy := func(along, across int) (int, int) {
		if axis == "Y" {
			return across, along
		}
		return along, across
	}
	f := NewForm()
	f.SetClientSize(320, 320)
	const edge, size = 100, 80
	pairs := []struct {
		name string
		gap  int
		a, b *Button
	}{
		{"overlap", -20, NewButton(f), NewButton(f)},
		{"seam", 0, NewButton(f), NewButton(f)},
		{"background", 20, NewButton(f), NewButton(f)},
	}
	var clicks string
	for i, pair := range pairs {
		place := func(b *Button, start int, name string) {
			x, y := xy(start, 20+i*100)
			require(b.SetBounds(x, y, size, size) == nil && b.SetParent(f) == nil)
			b.SetOnClick(func() { clicks += name })
		}
		place(pair.a, edge-size, "A")
		place(pair.b, edge+pair.gap, "B")
	}

	d := &stackZDriver{nativeObserver{Driver: newDriver(), destroyed: make(map[backend.Peer]bool), destroyCalls: make(map[backend.Peer]int)}}
	newDriver = func() backend.Driver { return d }
	d.start = func() {
		app := f.runtime.(*application)
		handle := func(c *component) uintptr { return d.handle(app, c) }
		// Remove theme decorations without changing native hit testing.
		p := newStackProbeWithCSS(d.library(), `
			window > overlay { background: white; }
			button { background: #00ffff; min-width: 0; min-height: 0; padding: 0;
			         border: 0; border-radius: 0; outline: none; box-shadow: none; transition: none; }
			button.first { background: #ff00ff; }`)
		for _, pair := range pairs {
			p.addClass(handle(&pair.a.component), "first")
		}
		go func() {
			x := openExtendedControlInput()
			defer x.close()
			call := func(fn func()) {
				done := make(chan struct{})
				require(Post(func() { fn(); close(done) }) == nil)
				<-done
			}

			for _, order := range []string{"AB", "BA"} {
				if order == "BA" {
					call(func() {
						for _, pair := range pairs {
							require(pair.a.MoveAbove(pair.b) == nil)
						}
					})
				}
				// The overlap changes color on reorder. Wait for the new frame
				// before sampling the seam and background in that same frame.
				col, row := xy(edge-1, 60)
				deadline := time.Now().Add(2 * time.Second)
				for p.pixelAt(x.display, int32(col), int32(row)) != zBoundaryColors[order[1:]] {
					if time.Now().After(deadline) {
						panic("missing overlap frame " + axis + " " + order)
					}
					time.Sleep(15 * time.Millisecond)
				}
				for i, pair := range pairs {
					for _, delta := range []int{-1, 0, 1} {
						col, row := xy(edge+delta, 60+i*100)
						pixel := p.pixelAt(x.display, int32(col), int32(row))
						var picked, candidates string
						call(func() {
							a, b := handle(&pair.a.component), handle(&pair.b.component)
							// Probe each button separately in local coordinates.
							// GTK may include the right/bottom edge of A.
							ax, ay := xy(size+delta, size/2)
							bx, by := xy(delta-pair.gap, size/2)
							if p.pick(a, float64(ax), float64(ay), 0) != 0 {
								candidates += "A"
							}
							if p.pick(b, float64(bx), float64(by), 0) != 0 {
								candidates += "B"
							}
							picked = p.pickButton(handle(&f.component), a, b, col, row)
							require(clicks == "")
						})
						x.click(int32(col), int32(row))
						call(func() {
							fmt.Printf("%s %s %s (%d,%d) pixel=#%06x candidates=%q pick=%q clicks=%q\n", axis, pair.name, order, col, row, pixel, candidates, picked, clicks)
							checkZBoundary(order, delta, pair.gap, pixel, candidates, picked, clicks)
							clicks = ""
						})
					}
				}
			}
			call(f.Destroy)
		}()
	}
	if err := f.Run(); err != nil {
		panic(err)
	}
}

func (p stackProbe) pickButton(window, a, b uintptr, col, row int) string {
	for target := p.pick(window, float64(col), float64(row), 0); target != 0; target = p.parent(target) {
		switch target {
		case a:
			return "A"
		case b:
			return "B"
		}
	}
	return ""
}

var zBoundaryColors = map[string]uint32{"A": 0xff00ff, "B": 0x00ffff, "": 0xffffff}

func checkZBoundary(order string, delta, gap int, pixel uint32, candidates, picked, clicks string) {
	// Pixels are always half-open. Only input at delta=0
	// may additionally include the trailing edge of A.
	visible := ""
	if delta < 0 {
		visible += "A"
	}
	if delta >= gap {
		visible += "B"
	}
	require(candidates == visible || (delta == 0 && candidates == "A"+visible))
	top := func(set string) string {
		if set == "AB" {
			return order[1:]
		}
		return set
	}
	require(pixel == zBoundaryColors[top(visible)] && picked == top(candidates) && clicks == picked)
}
