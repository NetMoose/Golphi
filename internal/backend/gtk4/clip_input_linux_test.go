//go:build linux && amd64

package gtk4

import (
	"fmt"
	"image"
	"strings"

	"github.com/ebitengine/purego"
)

type clipSelection struct{ caret, lo, hi int32 }

func (p *clipProbe) input(kind string) {
	a := &p.d.api
	edit := a.entryNew()
	const text = "0123456789012345678901234567890123456789"
	a.editText(edit, text)
	b := image.Rect(30, 30, 530, 80)
	h := p.wrap(kind, p.root, edit, b, b)
	p.pump(100)
	a.grabFocus(edit)
	a.selectRegion(edit, 3, 8)
	read := func() (s clipSelection) {
		s.caret = a.position(a.editableDelegate(edit))
		s.lo, s.hi = s.caret, s.caret
		a.selection(edit, &s.lo, &s.hi)
		return s
	}
	record := func(stage, want string) clipSelection {
		p.pump(100)
		focus, got, s := a.windowFocus(p.win), a.getEdit(edit), read()
		p.t.Logf("%s 6 %s text=%q focus=%x inEdit=%t selection=%+v", kind, stage, got, focus, p.d.descendant(focus, edit), s)
		p.check(got == want, "6 %s want %q", stage, want)
		return s
	}
	initial := record("full", text)
	p.check(initial.lo == 3 && initial.hi == 8 && p.d.descendant(a.windowFocus(p.win), edit), "6 setup")
	h.place(b, image.Rect(30, 30, 180, 80))
	record("narrow", text)
	h.place(b, b)
	s := record("restored", text)
	if !p.d.descendant(a.windowFocus(p.win), edit) {
		a.grabFocus(edit)
		s = record("refocused", text)
	}
	p.key('x', true)
	p.key('x', false)
	record("typed", text[:s.lo]+"x"+text[s.hi:])
	h.remove()

	// Recreate each baseline and clipped control with identical initial scroll.
	var lines strings.Builder
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&lines, "%03d abcdefghijklmnopqrstuvwxyz\n", i)
	}
	newMemo := func() (uintptr, uintptr) {
		scroll, view := a.scrollNew(), a.textViewNew()
		a.scrollChild(scroll, view)
		a.bufferSetText(a.textBuffer(view), lines.String(), -1)
		return scroll, view
	}
	var baseline [2]clipSelection
	for _, inset := range []int{0, 150} {
		edit = a.entryNew()
		a.editText(edit, text)
		h = p.wrap(kind, p.root, edit, b, image.Rect(30+inset, 30, 530, 80))
		p.pump(100)
		a.grabFocus(edit)
		a.selectRegion(edit, 0, 0)
		e := p.clipDrag("Edit", inset, image.Pt(200, 55), image.Pt(310, 55), read)
		h.remove()

		scroll, view := newMemo()
		h = p.wrap(kind, p.root, scroll, image.Rect(30, 100, 530, 500), image.Rect(30, 100+inset, 530, 500))
		p.pump(120)
		m := p.clipDrag("Memo", inset, image.Pt(95, 295), image.Pt(185, 375), p.memoSelection(a.textBuffer(view)))
		h.remove()
		if inset == 0 {
			baseline = [2]clipSelection{e, m}
		} else {
			p.check(baseline == [2]clipSelection{e, m}, "6a %s mismatched selection", kind)
		}
	}
	first, view := newMemo()
	second, _ := newMemo()
	p.clipWheel(kind, first, second, view, int32(lines.Len()))
}

// GtkTextIter is opaque. Reserve aligned storage larger than its amd64 ABI.
func (p *clipProbe) memoSelection(buffer uintptr) func() clipSelection {
	type iter [16]uint64
	var insert func(uintptr) uintptr
	var atMark func(uintptr, *iter, uintptr)
	var bounds func(uintptr, *iter, *iter) int32
	var offset func(*iter) int32
	p.bind(&insert, "gtk_text_buffer_get_insert")
	p.bind(&atMark, "gtk_text_buffer_get_iter_at_mark")
	p.bind(&bounds, "gtk_text_buffer_get_selection_bounds")
	p.bind(&offset, "gtk_text_iter_get_offset")
	return func() clipSelection {
		var caret, lo, hi iter
		atMark(buffer, &caret, insert(buffer))
		bounds(buffer, &lo, &hi)
		return clipSelection{offset(&caret), offset(&lo), offset(&hi)}
	}
}

func (p *clipProbe) clipDrag(name string, inset int, from, to image.Point, read func() clipSelection) clipSelection {
	p.click(from.X, from.Y)
	p.pump(450) // separate the drag from a double click
	start := read()
	p.motion(from.X, from.Y)
	p.mouse(1, true)
	for i := 1; i <= 5; i++ {
		pt := from.Add(to.Sub(from).Mul(i).Div(5))
		p.motion(pt.X, pt.Y)
		p.pump(25)
	}
	p.mouse(1, false)
	p.pump(80)
	end := read()
	p.t.Logf("6a %s inset=%d root=%v→%v click=%+v drag=%+v", name, inset, from, to, start, end)
	p.check(start.lo == start.hi && start.caret == end.lo && end.lo < end.hi && end.caret == end.hi, "6a %s click or drag", name)
	return end
}

// Observe delivery before GtkScrolledWindow handles the event, even at a limit.
func (p *clipProbe) clipScrollEvents(widgets [2]uintptr) *[2]int {
	var legacy, scrollType func() uintptr
	var phase func(uintptr, int32)
	var add func(uintptr, uintptr)
	var isType func(uintptr, uintptr) int32
	p.bind(&legacy, "gtk_event_controller_legacy_new")
	p.bind(&phase, "gtk_event_controller_set_propagation_phase")
	p.bind(&add, "gtk_widget_add_controller")
	p.bind(&scrollType, "gdk_scroll_event_get_type")
	p.bind(&isType, "g_type_check_instance_is_a")
	count := new([2]int)
	typ := scrollType()
	callback := purego.NewCallback(func(_, event, index uintptr) uintptr {
		if isType(event, typ) != 0 {
			count[index]++
		}
		return 0
	})
	for i, w := range widgets {
		c := legacy()
		phase(c, 1) // GTK_PHASE_CAPTURE
		p.d.api.connect(c, "event", callback, uintptr(i), 0, 0)
		add(w, c)
	}
	return count
}

func (p *clipProbe) clipWheel(kind string, first, second, view uintptr, length int32) {
	a := &p.d.api
	var vadj func(uintptr) uintptr
	var value, upper, page func(uintptr) float64
	var set func(uintptr, float64)
	p.bind(&vadj, "gtk_scrolled_window_get_vadjustment")
	p.bind(&value, "gtk_adjustment_get_value")
	p.bind(&upper, "gtk_adjustment_get_upper")
	p.bind(&page, "gtk_adjustment_get_page_size")
	p.bind(&set, "gtk_adjustment_set_value")
	b := image.Rect(30, 50, 530, 500)
	top, bottom := image.Rect(30, 50, 530, 250), image.Rect(30, 250, 530, 500)
	h := p.wrap(kind, p.root, first, b, top)
	defer h.remove()
	n := p.wrap(kind, p.root, second, bottom, bottom)
	defer n.remove()
	widgets := [2]uintptr{first, second}
	count := p.clipScrollEvents(widgets)
	p.pump(180)
	adj := [2]uintptr{vadj(first), vadj(second)}
	maxY := func(i int) float64 { return upper(adj[i]) - page(adj[i]) }
	inner := func() [2]float64 { return [2]float64{value(adj[0]), value(adj[1])} }
	outer := func() (state [2][3]float64) {
		for i, host := range []uintptr{h.host, n.host} {
			var rect [4]float32
			p.check(a.computeBounds(widgets[i], p.root, &rect) != 0, "7 computeBounds")
			state[i][0], state[i][1] = float64(rect[0]), float64(rect[1])
			if kind == "C" {
				state[i][2] = value(vadj(host))
			}
		}
		return state
	}
	initial := outer()
	wheel := func(stage string, i, dir int) {
		y := [2]int{150, 375}[i]
		p.motion(130, y)
		p.pump(50)
		before, start := inner(), outer()
		*count = [2]int{}
		button := 4
		if dir > 0 {
			button = 5
		}
		p.mouse(button, true)
		p.mouse(button, false)
		p.pump(350)
		after, end := inner(), outer()
		p.t.Logf("%s %s memo=%d dir=%+d events=%v inner=%v→%v outer(x,y,scroll)=%v→%v", kind, stage, i, dir, *count, before, after, start, end)
		canScroll := dir > 0 && before[i] < maxY(i) || dir < 0 && before[i] > 0
		delta := (after[i] - before[i]) * float64(dir)
		p.check(count[i] > 0 && count[1-i] == 0 && after[1-i] == before[1-i] && start == initial && end == start &&
			(canScroll && delta > 0 || !canScroll && delta == 0), "%s wheel memo=%d dir=%d", stage, i, dir)
	}
	a.grabFocus(view)
	wheel("7", 0, 1)
	before := inner()
	p.key(0xffe3, true) // Control_L
	p.key(0xff57, true) // End
	p.key(0xff57, false)
	p.key(0xffe3, false)
	p.pump(500)
	s := p.memoSelection(a.textBuffer(view))()
	after := inner()
	p.t.Logf("%s 7 Ctrl+End caret=%d/%d inner=%v→%v max=%g outer=%v→%v", kind, s.caret, length, before, after, maxY(0), initial, outer())
	p.check(s.caret == length && after[0] == maxY(0) && after[0] > before[0] && after[1] == before[1] && outer() == initial, "7 Ctrl+End")
	for i, v := range adj {
		set(adj[1-i], maxY(1-i)/2)
		for _, fraction := range []float64{0.5, 0, 1} {
			set(v, maxY(i)*fraction)
			p.pump(100)
			p.check(value(v) == maxY(i)*fraction && maxY(i) > 0, "7a initial position")
			dir := -1
			if fraction == 1 {
				dir = 1
			}
			wheel("7a", i, dir)
			wheel("7a", i, -dir)
		}
	}
}
