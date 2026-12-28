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
