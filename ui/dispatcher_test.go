package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() { extraScenarios["dispatch-boundaries"] = dispatchBoundaries }

func TestDispatchBoundaries(t *testing.T) { runGraphScenario(t, "dispatch-boundaries") }

func dispatchBoundaries() {
	d := &dialogDriver{}
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	b := NewButton(f)
	e := NewEdit(f)
	require(b.SetParent(f) == nil && e.SetParent(f) == nil)
	d.loop = func() {
		r := f.runtime.(*application)
		ran, changed := false, false
		r.now = func() time.Time { return time.Time{} }
		e.SetOnChange(func() { require(r.depth == 1 && b.Destroyed()); changed = true })
		f.SetOnCloseQuery(func() bool {
			require(r.depth == 2)
			e.SetText("query")
			require(Post(func() { require(r.depth == 1 && r.peers[&b.component] == 0); ran = true }) == nil)
			require(r.dispatch() == nil && !ran)
			return false
		})
		b.SetOnClick(func() {
			require(r.depth == 1)
			ok, err := f.Close()
			require(ok == CloseCancelled && err == nil && r.depth == 1 && !changed && e.Text() == "query")
			b.Destroy()
			require(r.dispatch() == nil && !ran && r.peers[&b.component] != 0)
		})
		d.cb.Event(backend.Event{Peer: 2, Kind: backend.Click})
		require(!ran && b.Destroyed() && r.depth == 0)
		require(r.dispatch() == nil && ran && changed)
		require(f.OpenFileDialog(FileDialogOptions{}, func(string, error) {
			require(r.depth == 1)
			require(Post(func() { ran = false }) == nil)
			require(r.dispatch() == nil && ran)
		}) == nil)
		d.done("", nil)
		require(r.depth == 0 && r.dispatch() == nil && !ran)
	}
	require(f.Run() == nil)
}

func init() { extraScenarios["dispatch-text"] = dispatchText }

func TestDispatchText(t *testing.T) { runGraphScenario(t, "dispatch-text") }

func dispatchText() {
	d := &dialogDriver{}
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	b, a, m, c := NewButton(f), NewEdit(f), NewMemo(f), NewEdit(f)
	require(b.SetParent(f) == nil && a.SetParent(f) == nil && m.SetParent(f) == nil && c.SetParent(f) == nil)
	d.loop = func() {
		r := f.runtime.(*application)
		var calls string
		a.SetOnChange(func() { require(r.depth == 1); calls += "A"; m.SetText(a.Text()); require(m.Text() == a.Text()) })
		m.SetOnChange(func() { require(r.depth == 1); calls += "M"; c.SetText(m.Text()) })
		c.SetOnChange(func() { require(r.depth == 1); calls += "C" })
		drain := func() {
			for range 5 {
				require(r.dispatch() == nil)
			}
			require(len(r.notifications) == 0)
		}
		a.SetText("first")
		require(calls == "A" && m.Text() == "first")
		drain()
		require(calls == "AMC" && c.Text() == "first")
		for _, source := range []string{"click", "dialog", "post"} {
			calls = ""
			update := func() {
				a.SetText("intermediate")
				a.SetText(source)
				m.SetText(source)
				require(a.Text() == source && m.Text() == source && calls == "")
			}
			switch source {
			case "click":
				b.SetOnClick(update)
				d.cb.Event(backend.Event{Peer: r.peers[&b.component], Kind: backend.Click})
			case "dialog":
				require(f.SaveFileDialog(FileDialogOptions{}, func(string, error) { update() }) == nil)
				d.done("", nil)
			case "post":
				require(Post(update) == nil)
			}
			drain()
			require(calls == "AMC" && c.Text() == source)
		}
		calls = ""
		require(Post(func() { a.SetText("temporary"); a.SetText("post") }) == nil)
		drain()
		require(calls == "")
		b.SetOnClick(func() { a.SetText("queued") })
		b.nativeClick()
		a.nativeText("latest")
		require(calls == "")
		a.SetOnChange(func() { calls = a.Text() })
		drain()
		require(calls == "latest")
	}
	require(f.Run() == nil)
}

func dispatchFixture() (*application, *time.Time) {
	now := time.Unix(0, 0)
	r := &application{running: true}
	r.now = func() time.Time { return now }
	r.queue = backend.NewQueue(func() error { return nil })
	r.queue.Open()
	return r, &now
}

func TestDispatchFairTurns(t *testing.T) {
	r, _ := dispatchFixture()
	var calls string
	var notify func() bool
	notify = func() bool { calls += "N"; r.enqueueEvent(notify); return true }
	var post func()
	post = func() { calls += "P"; require(r.queue.Post(post) == nil) }
	for range 24 {
		r.enqueueEvent(notify)
		require(r.queue.Post(post) == nil)
	}
	for range 4 {
		calls = ""
		require(r.dispatch() == nil)
		if want := strings.Repeat("NNNNNNNNPPPPPPPP", 2); calls != want || !r.hasWork() {
			t.Fatalf("calls=%q, want %q and both queues still ready", calls, want)
		}
	}
}

func TestDispatchPostOnly(t *testing.T) {
	r, _ := dispatchFixture()
	if r.hasWork() {
		t.Fatal("idle queue reports work")
	}
	count := 0
	for i := range 40 {
		require(r.queue.Post(func() { require(i == count); count++ }) == nil)
	}
	require(r.dispatch() == nil && count == 32 && r.hasWork())
	require(r.dispatch() == nil && count == 40 && !r.hasWork())
}

func TestDispatchTimeBudget(t *testing.T) {
	for _, elapsed := range []time.Duration{4 * time.Millisecond, 10 * time.Millisecond} {
		r, now := dispatchFixture()
		var calls string
		r.enqueueEvent(func() bool {
			*now = now.Add(elapsed)
			calls += "N"
			return true
		})
		r.enqueueEvent(func() bool { calls += "n"; return true })
		require(r.queue.Post(func() { calls += "P" }) == nil)
		require(r.dispatch() == nil && calls == "N" && r.hasWork())
		require(r.dispatch() == nil && calls == "NPn" && !r.hasWork())
	}
}

func TestDispatchCrossQueueSnapshot(t *testing.T) {
	r, _ := dispatchFixture()
	var calls string
	r.enqueueEvent(func() bool {
		calls += "N"
		require(r.queue.Post(func() { calls += "p" }) == nil)
		return true
	})
	require(r.queue.Post(func() {
		calls += "P"
		r.enqueueEvent(func() bool { calls += "n"; return true })
	}) == nil)
	require(r.dispatch() == nil && calls == "NP")
	require(r.dispatch() == nil && calls == "NPnp")
}

func TestDispatchNotificationGeneration(t *testing.T) {
	for _, reset := range []bool{false, true} {
		r, _ := dispatchFixture()
		e, _ := eventEdit(t)
		e.runtime = r
		e.SetOnChange(func() { panic("obsolete handler") })
		got := ""
		r.enqueueEvent(func() bool {
			if reset {
				e.SetOnChange(nil)
			}
			e.SetOnChange(func() { got += e.Text() })
			r.call(func() { e.SetText("final") })
			return true
		})
		r.call(func() { e.SetText("initial") })
		require(r.dispatch() == nil)
		if reset {
			require(got == "" && len(r.notifications) == 1)
			require(r.dispatch() == nil)
		}
		require(got == "final" && !r.hasWork())
	}
}
