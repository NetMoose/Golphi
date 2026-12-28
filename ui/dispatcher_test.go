package ui

import (
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func init() { extraScenarios["dispatch-boundaries"] = dispatchBoundaries }

func TestDispatchBoundaries(t *testing.T) { runGraphScenario(t, "dispatch-boundaries") }

func dispatchBoundaries() {
	d := &dialogDriver{}
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	b := NewButton(f)
	require(b.SetParent(f) == nil)
	d.loop = func() {
		r := f.runtime.(*application)
		ran := false
		f.SetOnCloseQuery(func() bool {
			require(r.depth == 2)
			require(Post(func() { require(r.depth == 1 && r.peers[&b.component] == 0); ran = true }) == nil)
			require(r.dispatch() == nil && !ran)
			return false
		})
		b.SetOnClick(func() {
			require(r.depth == 1)
			ok, err := f.Close()
			require(!ok && err == nil && r.depth == 1)
			b.Destroy()
			require(r.dispatch() == nil && !ran && r.peers[&b.component] != 0)
		})
		d.cb.Event(backend.Event{Peer: 2, Kind: backend.Click})
		require(!ran && b.Destroyed() && r.depth == 0)
		require(r.dispatch() == nil && ran)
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
