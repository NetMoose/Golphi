package ui

import (
	"errors"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

type destroyAlignmentFake struct {
	treeFake
	beforeWrite          func(backend.Peer)
	failPeer             backend.Peer
	failed               bool
	restoreErr, closeErr error
}

func (d *destroyAlignmentFake) SetAllocation(id backend.Peer, b backend.Bounds, clip *backend.Bounds) error {
	if d.beforeWrite != nil {
		d.beforeWrite(id)
	}
	if id == d.failPeer && d.failed && d.restoreErr != nil {
		return d.restoreErr // The failed restoration leaves the peer at the new size.
	}
	if err := d.SetBounds(id, b); err != nil {
		return err
	}
	d.configs[id-1].Clip = clip
	if id == d.failPeer && !d.failed {
		d.failed = true
		return errMutate
	}
	return nil
}

func (d *destroyAlignmentFake) Close() error {
	return errors.Join(d.treeFake.Close(), d.closeErr)
}

func TestAlignmentLifecycle(t *testing.T) {
	for _, name := range []string{"precedence", "destroy", "destroy-failure", "destroy-rollback-failure"} {
		t.Run(name, func(t *testing.T) { runGraphScenario(t, "alignment-"+name) })
	}
}

func init() {
	extraScenarios["alignment-precedence"] = alignmentPrecedence
	extraScenarios["alignment-destroy"] = func() { alignmentDestroy(false, false) }
	extraScenarios["alignment-destroy-failure"] = func() { alignmentDestroy(true, false) }
	extraScenarios["alignment-destroy-rollback-failure"] = func() { alignmentDestroy(true, true) }
}

func alignmentPrecedence() {
	d := &destroyAlignmentFake{}
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	f.SetClientSize(200, 100)
	p := NewPanel(f)
	require(p.SetParent(f) == nil && p.SetAlign(AlignClient) == nil)
	d.loop = func() {
		setters := []func(int) error{
			func(v int) error { return p.SetBounds(v, v, v, v) },
			p.SetLeft, p.SetTop, p.SetWidth, p.SetHeight,
		}
		checkPanic := func(want string, offThread bool) {
			for _, set := range setters {
				call := func() *backend.Panic { return backend.Capture(func() { _ = set(-1) }) }
				var caught *backend.Panic
				if offThread {
					result := make(chan *backend.Panic, 1)
					go func() { result <- call() }()
					caught = <-result
				} else {
					caught = call()
				}
				require(caught != nil && caught.Value == want)
			}
		}
		before, calls := p.placement, d.calls
		for _, set := range setters {
			require(errors.Is(set(1), ErrLayoutManaged))
		}
		f.closing = true
		for _, set := range setters {
			require(errors.Is(set(1), errClosing))
		}
		checkPanic("ui: bounds require nonnegative coordinates and positive size", false)
		checkPanic("ui: operation requires the UI thread during Run", true)
		f.closing = false
		require(d.calls == calls && p.placement == before)

		// A computed negative coordinate must survive a valid single-field write.
		require(p.SetAlign(AlignRight) == nil && p.SetWidth(250) == nil && p.Left() == -50)
		require(p.SetAlign(AlignNone) == nil && p.SetHeight(80) == nil && p.Left() == -50)
		require(p.SetAlign(AlignClient) == nil)
		p.Destroy()
		calls = d.calls
		f.closing = true
		checkPanic("ui: operation on destroyed component", true)
		checkPanic("ui: operation on destroyed component", false)
		f.closing = false
		require(d.calls == calls)
	}
	require(f.Run() == nil)
}

func alignmentDestroy(fail, failRestore bool) {
	d := &destroyAlignmentFake{}
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	f.SetClientSize(640, 240)
	left, right := NewPanel(f), NewPanel(f)
	for i, p := range []*Panel{left, right} {
		require(p.SetParent(f) == nil && p.SetBounds(300*i, 0, 300, 200) == nil)
	}
	pending := NewPanel(f)
	require(pending.SetParent(f) == nil && pending.SetBounds(0, 200, 100, 10) == nil)
	strip := NewPanel(f)
	// The trigger is both owned and parented by the strip. A second strip
	// belongs to the same owner but occupies space in a surviving container.
	trigger, external, visualOnly := NewButton(strip), NewPanel(strip), NewEdit(f)
	require(strip.SetParent(left) == nil && strip.SetAlign(AlignLeft) == nil && strip.SetWidth(80) == nil)
	require(trigger.SetParent(strip) == nil && visualOnly.SetParent(strip) == nil)
	// This also marks the destroyed strip itself for reflow. Its children
	// must never receive geometry writes during the cascade.
	require(trigger.SetAlign(AlignTop) == nil && visualOnly.SetAlign(AlignClient) == nil)
	require(external.SetParent(right) == nil && external.SetAlign(AlignTop) == nil && external.SetHeight(50) == nil)
	a, b := NewPanel(f), NewPanel(f)
	require(a.SetParent(left) == nil && a.SetAlign(AlignClient) == nil)
	require(b.SetParent(right) == nil && b.SetAlign(AlignClient) == nil)
	var finished, posted bool
	var resized [3]int
	destroyed := func() bool {
		return strip.Destroyed() && trigger.Destroyed() && external.Destroyed() && visualOnly.Destroyed()
	}
	trigger.SetOnClick(func() {
		require(Post(func() { posted = true }) == nil)
		// Queue a notification independent of the pending strip removals.
		require(pending.SetHeight(20) == nil)
		strip.Destroy()
		require(destroyed() && left.ControlCount() == 1 && right.ControlCount() == 1)
		require(left.Control(0) == a && right.Control(0) == b && a.LayoutIndex() == 0 && b.LayoutIndex() == 0)
		if !fail {
			require(a.Width() == 300 && b.Height() == 200)
		}
		strip.Destroy()
		trigger.Destroy()
		require(len(d.released) == 0)
		finished = true
	})
	d.loop = func() {
		require(d.dispatch() == nil)
		r := f.runtime.(*application)
		pa, pb := r.peers[&a.component], r.peers[&b.component]
		require(a.Width() == 220 && b.Height() == 150)
		for i, panel := range []*Panel{pending, a, b} {
			panel.SetOnResize(func() { resized[i]++ })
		}
		if fail {
			d.failPeer = pb
			d.closeErr = errors.New("alignment cleanup failure")
			if failRestore {
				d.restoreErr = errRestore
			}
		}
		d.beforeWrite = func(id backend.Peer) {
			require(id == pa || id == pb)
			require(destroyed())
		}
		d.inside = true
		d.cb.Event(backend.Event{Kind: backend.Click, Peer: r.peers[&trigger.component]})
		d.inside = false
		require(finished && destroyed() && !posted && resized == [3]int{})
		if fail {
			require(b.Height() == 150)
			if failRestore {
				require(d.configs[pb-1].Bounds.Height == 200)
			} else {
				require(d.configs[pb-1].Bounds == b.bounds)
			}
			require(d.failed && !r.running && errors.Is(Post(func() { posted = true }), ErrNotRunning))
			return
		}
		require(a.bounds == (backend.Bounds{Width: 300, Height: 200}) && b.bounds == (backend.Bounds{Width: 300, Height: 200}))
		for _, id := range []backend.Peer{pa, pb} {
			cfg := d.configs[id-1]
			require(cfg.Bounds == a.bounds && sameClip(cfg.Clip, &cfg.Bounds))
		}
		require(d.dispatch() == nil && posted && resized == [3]int{1, 1, 1})
	}
	err := f.Run()
	if fail {
		require(errors.Is(err, errMutate) && errors.Is(err, d.closeErr) && errors.Is(err, errRestore) == failRestore)
		require(!posted && resized == [3]int{})
	} else {
		require(err == nil && resized == [3]int{1, 1, 1})
	}
	for i := range d.configs {
		require(d.released[backend.Peer(i+1)] == 1)
	}
}
