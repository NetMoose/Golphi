package ui

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

var visibilityModes = []string{"events", "memo", "failure", "fatal", "geometry", "nested", "unsupported", "closing"}

func init() {
	for _, mode := range visibilityModes {
		extraScenarios["visibility-"+mode] = func() { visibilityScenario(mode) }
	}
}

func TestVisibilityIntegration(t *testing.T) {
	for _, mode := range visibilityModes {
		t.Run(mode, func(t *testing.T) { runGraphScenario(t, "visibility-"+mode) })
	}
}

type visibilityFake struct {
	treeFake
	writes, undos int
	reject, fatal bool
	windowHidden  bool
}

func (d *visibilityFake) Hide(backend.Peer) error     { d.windowHidden = true; return nil }
func (d *visibilityFake) Activate(backend.Peer) error { d.windowHidden = false; return nil }

func (d *visibilityFake) SetControlVisible(id backend.Peer, visible bool) (func() error, error) {
	d.writes++
	cfg := &d.configs[id-1]
	old, focus := cfg.Hidden, d.focus
	cfg.Hidden = !visible
	if !visible {
		d.focus = 0
	}
	if d.probe != nil {
		d.probe()
	}
	if !d.reject {
		return nil, nil
	}
	return func() error {
		d.undos++
		if d.fatal {
			return errRestore
		}
		cfg.Hidden, d.focus = old, focus
		return nil
	}, errMutate
}

func visibilityScenario(mode string) {
	d := &visibilityFake{}
	d.live = make(map[backend.Peer]bool)
	newDriver = func() backend.Driver {
		if mode == "unsupported" {
			return &d.treeFake
		}
		return d
	}
	f := NewForm()
	f.SetClientSize(800, 400)
	f.SetResizable(true)
	app := NewApplication()
	app.SetMainForm(f)
	p := NewPanel(f)
	e := NewEdit(f)
	b := NewButton(f)
	require(p.SetBounds(0, 0, 200, 100) == nil && p.SetAnchors(AnchorLeft|AnchorRight) == nil)
	require(p.SetParent(f) == nil && e.SetParent(p) == nil && b.SetParent(p) == nil)
	e.SetText("А")
	var changes []string
	var widths []int
	clicks := 0
	p.SetOnResize(func() { w, _ := p.ClientSize(); widths = append(widths, w) })
	e.SetOnChange(func() { changes = append(changes, e.Text()) })
	b.SetOnClick(func() { clicks++ })
	complete := false
	d.loop = func() {
		r := f.runtime.(*application)
		r.now = func() time.Time { return time.Time{} }
		pid, eid, bid := r.peers[&p.component], r.peers[&e.component], r.peers[&b.component]
		d.focus = eid
		turn := func() { require(d.dispatch() == nil) }
		turn()
		require(slices.Equal(widths, []int{200}))
		widths = nil
		resize := func(w int) {
			d.cb.Event(backend.Event{Kind: backend.ClientResize, Peer: r.peers[&f.component], Bounds: backend.Bounds{Width: w, Height: 400}})
		}
		stack, base, rect := p.Controls(), p.placement, p.bounds
		switch mode {
		case "memo":
			first, second := NewMemo(f), NewMemo(f)
			require(first.SetParent(f) == nil && second.SetParent(p) == nil)
			first.SetOnChange(func() { require(p.SetVisible(false) == nil) })
			second.SetOnChange(func() { changes = append(changes, second.Text()) })
			for _, memo := range []*Memo{first, second} {
				id := r.peers[&memo.component]
				d.cb.Event(backend.Event{Peer: id, Kind: backend.Change, DeferredChange: true, Generation: r.bindingGenerations[id], Text: "queued"})
			}
			require(!p.Visible() && second.Text() == "queued" && slices.Equal(changes, []string{"queued"}))
		case "events":
			b.SetOnClick(func() {
				clicks++
				e.SetText("Б")
				require(e.pending && e.base == "А" && p.SetVisible(false) == nil)
				e.SetText("В")
				require(e.pending && e.base == "А")
			})
			d.cb.Event(backend.Event{Kind: backend.Click, Peer: bid})
			require(len(changes) == 0 && !p.Visible())
			d.cb.Event(backend.Event{Kind: backend.Click, Peer: bid})
			d.cb.Event(backend.Event{Kind: backend.Change, Peer: eid, Text: "ignored"})
			turn()
			require(slices.Equal(changes, []string{"В"}) && clicks == 1 && e.Text() == "В")
			require(p.SetVisible(true) == nil)
			turn()
			require(len(changes) == 1 && len(widths) == 0)
			r.call(func() {
				e.SetText("Г")
				require(e.pending && p.SetVisible(false) == nil && p.SetParent(nil) == nil && !e.pending)
				require(p.SetParent(f) == nil && p.SetVisible(true) == nil)
			})
			turn()
			require(len(changes) == 1 && clicks == 1)
		case "failure", "fatal":
			d.reject, d.fatal = true, mode == "fatal"
			d.probe = func() {
				require(p.Visible() && slices.Equal(p.Controls(), stack))
				d.cb.Event(backend.Event{Kind: backend.Click, Peer: bid})
				turn()
			}
			r.call(func() { e.SetText("Б") })
			err := p.SetVisible(false)
			require(errors.Is(err, errMutate) && d.writes == 1 && d.undos == 1 && clicks == 0)
			require(p.Visible() && p.bounds == rect && p.placement == base && p.ZIndex() == 0 && slices.Equal(p.Controls(), stack))
			if d.fatal {
				require(errors.Is(err, errRestore) && !r.running && r.failed && p.SetVisible(false) != nil)
				return
			}
			require(d.focus == eid && !d.configs[pid-1].Hidden && e.pending && e.base == "А")
			d.probe = nil
			d.reject = false
			require(p.SetVisible(false) == nil && p.SetVisible(false) == nil && d.writes == 2 && d.focus == 0)
			turn()
			require(slices.Equal(changes, []string{"Б"}) && len(widths) == 0)
		case "geometry":
			require(p.SetVisible(false) == nil)
			for _, w := range []int{900, 800, 900, 1200} {
				resize(w)
				turn()
				require(p.bounds == rect && p.placement == base && len(widths) == 0)
				if w == 800 {
					require(p.SetVisible(true) == nil && p.SetVisible(false) == nil)
				}
			}
			d.reject = true
			require(errors.Is(p.SetVisible(true), errMutate))
			require(!p.Visible() && p.bounds == rect && p.placement == base && d.configs[pid-1].Bounds == rect && d.configs[pid-1].Hidden && !r.hasWork())
			d.reject = false
			require(p.SetVisible(true) == nil && p.bounds.Width == 600 && p.placement == base)
			turn()
			require(slices.Equal(widths, []int{600}))
			require(p.SetVisible(false) == nil && p.SetBounds(1, 2, 100, 100) == nil && p.SetAnchors(AnchorRight) == nil)
			turn()
			require(slices.Equal(widths, []int{600, 100}))
			resize(1250)
			require(p.bounds.X == 1 && p.SetVisible(true) == nil && p.bounds.X == 51)
			turn()
			require(len(widths) == 2)
		case "nested":
			require(e.SetAnchors(AnchorLeft|AnchorRight) == nil && b.SetAnchors(AnchorLeft|AnchorRight) == nil)
			require(b.SetVisible(false) == nil && p.SetVisible(false) == nil)
			require(p.SetBounds(0, 0, 250, 100) == nil)
			require(e.bounds.Width == 170 && b.bounds.Width == 120 && e.Visible() && !b.Visible())
			require(b.SetVisible(true) == nil && b.bounds.Width == 170 && !p.Visible())
			require(p.SetBounds(900, 0, 250, 100) == nil && p.SetVisible(true) == nil)
			require(f.Hide() == nil && d.windowHidden)
			resize(850)
			require(p.Visible() && p.bounds.Width == 300 && e.bounds.Width == 220)
			require(b.SetVisible(false) == nil && app.Show(f) == nil && !d.windowHidden && !b.Visible())
			turn()
			require(slices.Equal(widths, []int{300}))
		case "unsupported":
			require(p.SetVisible(true) == nil && errors.Is(p.SetVisible(false), errVisibilityUnsupported) && p.Visible())
			detached := NewPanel(f)
			require(detached.SetVisible(false) == nil && errors.Is(detached.SetParent(f), errVisibilityUnsupported) && detached.Parent() == nil)
		case "closing":
			require(f.CloseAsync(func(result CloseResult, err error) {
				require(result == CloseAccepted && err == nil && errors.Is(p.SetVisible(false), errClosing) && errors.Is(p.SetVisible(true), errClosing))
				require(p.Visible() && d.writes == 0)
				complete = true
			}) == nil)
			turn()
		}
	}
	err := app.Run()
	if mode == "fatal" {
		require(errors.Is(err, errMutate) && errors.Is(err, errRestore))
	} else {
		require(err == nil)
	}
	if mode == "closing" {
		require(complete)
	}
}
