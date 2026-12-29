//go:build linux && amd64

package gtk4

import (
	"image"
	"slices"
	"time"

	"github.com/ebitengine/purego"
)

// Include GTK's internal children (labels, scrollbars, etc.) in both counts.
func (p *clipProbe) clipWidgets() []uintptr {
	var first, next func(uintptr) uintptr
	p.bind(&first, "gtk_widget_get_first_child")
	p.bind(&next, "gtk_widget_get_next_sibling")
	var widgets []uintptr
	var visit func(uintptr)
	visit = func(parent uintptr) {
		for child := first(parent); child != 0; child = next(child) {
			widgets = append(widgets, child)
			visit(child)
		}
	}
	visit(p.root)
	return widgets
}

func (p *clipProbe) stress(kind string) {
	bounds := image.Rect(100, 100, 500, 180)
	button := p.button()
	h := p.wrap(kind, p.root, button, bounds, bounds)
	p.pump(60)
	initial := p.clipWidgets()
	var weak func(uintptr, uintptr, uintptr)
	p.bind(&weak, "g_object_weak_ref")
	released := 0
	gone := purego.NewCallback(func(uintptr, uintptr) { released++ })
	for _, w := range initial {
		weak(w, gone, 0)
	}

	changes, errors := 0, 0
	for range 100 {
		for _, clip := range []image.Rectangle{bounds, image.Rect(250, 100, 500, 180), {}} {
			h.place(bounds, clip)
			p.pump(35)
			if !slices.Equal(initial, p.clipWidgets()) || released != 0 {
				changes++
			}
			want := p.clicks[button]
			if !clip.Empty() {
				want++
			}
			p.click(300, 140)
			if p.clicks[button] != want {
				errors++
			}
		}
	}
	p.d.api.setFocus(p.win, 0)
	h.remove()
	p.pump(100)
	p.t.Logf("10 %s cycles=100 identityChanges=%d clicks=%d/200 deliveryErrors=%d released=%d/%d",
		kind, changes, p.clicks[button], errors, released, len(initial))
	p.check(changes == 0 && errors == 0 && released == len(initial) && len(p.clipWidgets()) == 0,
		"10 %s widget identity, click delivery or teardown failed", kind)
}

func (p *clipProbe) cost(kind string) {
	// Wait for real layout and paint, without charging a fixed pump delay per step.
	a := &p.d.api
	var getClock func(uintptr) uintptr
	p.bind(&getClock, "gtk_widget_get_frame_clock")
	clock := getClock(p.win)
	painted := false
	id := a.connect(clock, "after-paint", purego.NewCallback(func(uintptr, uintptr) {
		painted = true
	}), 0, 0, 0)
	defer a.disconnect(clock, id)
	wait := func() {
		painted = false
		deadline := time.Now().Add(2 * time.Second)
		for !painted {
			if time.Now().After(deadline) {
				p.t.Fatalf("11 %s timed out waiting for paint", kind)
			}
			if a.iteration(0, 0) == 0 {
				time.Sleep(100 * time.Microsecond)
			}
		}
	}

	var creation, updates []time.Duration
	for run := 0; run <= 3; run++ {
		var buttons [100]uintptr
		var hosts [100]*clipHost
		layout := func(step int) {
			for i := range buttons {
				x, y := i%10*80+step%2, i/10*60+step%2
				w, h := 70+step%2, 50+step%2
				r := image.Rect(x, y, x+w, y+h)
				if step == 0 {
					buttons[i] = a.buttonNew("Test")
				}
				if kind == "direct" {
					a.size(buttons[i], int32(w), int32(h))
					move := a.move
					if step == 0 {
						move = a.put
					}
					move(p.root, buttons[i], float64(x), float64(y))
				} else if step == 0 {
					hosts[i] = p.wrap(kind, p.root, buttons[i], r, r)
				} else {
					hosts[i].place(r, r)
				}
			}
			wait()
		}
		start := time.Now()
		layout(0)
		created := time.Now()
		for step := 1; step <= 100; step++ {
			layout(step)
		}
		elapsed := time.Since(created)
		if run > 0 {
			creation = append(creation, created.Sub(start))
			updates = append(updates, elapsed)
			p.t.Logf("11 %s run=%d widgets=%d creation=%v updates=%v",
				kind, run, len(p.clipWidgets()), created.Sub(start), elapsed)
		}
		for i, b := range buttons {
			if kind == "direct" {
				a.remove(p.root, b)
			} else {
				hosts[i].remove()
			}
		}
		p.pump(60)
		p.check(len(p.clipWidgets()) == 0, "11 %s leftover widgets", kind)
	}
	slices.Sort(creation)
	slices.Sort(updates)
	p.t.Logf("11 %s medians creation=%v updates=%v", kind, creation[1], updates[1])
}
