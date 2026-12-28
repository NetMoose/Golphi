package ui

import (
	"errors"
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func TestCloseRequest(t *testing.T) {
	for _, name := range []string{"query", "local", "destroy-before", "destroy-during", "panic"} {
		t.Run(name, func(t *testing.T) { runGraphScenario(t, "close-request-"+name) })
	}
}

func init() {
	for _, name := range []string{"query", "local", "destroy-before", "destroy-during", "panic"} {
		extraScenarios["close-request-"+name] = func() { testCloseRequest(name) }
	}
}

func testCloseRequest(mode string) {
	app, main, d := modelessApplication()
	f := NewForm()
	e := NewEdit(f)
	require(e.SetParent(f) == nil)
	e.SetOnChange(func() { panic("unexpected ordinary change") })
	var q *CloseRequest
	var calls string
	var peer backend.Peer
	fail := func(CloseResult, error) { panic("unexpected completion") }
	require(f.CloseAsync(fail) != nil)
	d.loop = func() {
		require(app.Show(f) == nil && f.CloseAsync(nil) != nil)
		r := f.runtime.(*application)
		peer = r.formPeer(f)
		query := func(req *CloseRequest) {
			require(q == nil && req.Reason() == CloseReasonForm)
			q = req
			req.Defer()
			result, err := f.Close()
			require(result == CloseCancelled && err != nil && f.CloseAsync(fail) != nil)
		}
		f.SetOnCloseQuery(func() bool { panic("replaced handler") })
		f.SetOnCloseRequest(query)
		d.cb.Event(backend.Event{Peer: peer, Kind: backend.CloseRequest})
		d.cb.Event(backend.Event{Peer: peer, Kind: backend.CloseRequest})
		result, err := f.Close()
		require(result == ClosePending && err == nil && q != nil)
		done := func(id string) func(CloseResult, error) {
			return func(result CloseResult, err error) {
				require(err == nil && !f.Destroyed() && r.depth == 1)
				calls += id
				if mode == "query" {
					require(result == CloseCancelled)
					return
				}
				require(result == CloseAccepted)
				if id != "A" {
					return
				}
				switch mode {
				case "destroy-during":
					f.Destroy()
					f.Destroy()
					require(f.Destroyed() && e.Destroyed())
					calls += "!"
				case "panic":
					panic("close callback failed")
				case "local":
					e.SetText("silent")
					require(e.Text() == "silent" && !e.pending)
					result, err := f.Close()
					require(result == CloseAccepted && err == nil && f.CloseAsync(fail) != nil)
					require(f.Hide() != nil && app.Show(f) != nil && e.SetBounds(1, 1, 1, 1) != nil && e.SetAnchors(0) != nil && e.SetParent(nil) != nil)
					require(f.OpenFileDialog(FileDialogOptions{}, func(string, error) { panic("unexpected dialog") }) != nil)
					require(main.Hide() == nil && app.Show(main) == nil && Post(func() { calls += "P" }) == nil)
				}
			}
		}
		require(f.CloseAsync(done("A")) == nil && f.CloseAsync(done("B")) == nil)
		if mode == "query" {
			q.Cancel()
			q.Accept()
			require(calls == "" && !f.Destroyed() && d.dispatch() == nil && calls == "AB")
			f.SetOnCloseRequest(func(*CloseRequest) {})
			result, err = f.Close()
			require(result == CloseCancelled && err == nil)
			f.SetOnCloseQuery(nil)
			result, err = f.Close()
			require(result == CloseAccepted && err == nil && f.Destroyed())
			q.Accept()
			return
		}
		r.call(func() {
			e.SetText("pending")
			require(e.pending)
			q.Accept()
			q.Cancel()
			require(!e.pending && !f.Destroyed() && calls == "")
			if mode == "destroy-before" {
				f.Destroy()
				require(f.Destroyed())
			}
		})
		if mode == "panic" {
			require(d.dispatch() != nil && calls == "A")
			return
		}
		require(d.dispatch() == nil && f.Destroyed() && !d.live[peer])
		switch mode {
		case "local":
			require(calls == "AB" && d.dispatch() == nil && calls == "ABP")
		case "destroy-before":
			require(calls == "")
		case "destroy-during":
			require(calls == "A!")
		}
	}
	err := app.Run()
	if mode == "panic" {
		var diag *panicDiagnostic
		require(errors.As(err, &diag) && diag.panic.Value == "close callback failed" && len(diag.panic.Stack) > 0)
	} else {
		require(err == nil)
	}
	require(slices.Contains(d.destroyed, peer) && len(d.destroyed) == 3 && len(d.live) == 0)
}
