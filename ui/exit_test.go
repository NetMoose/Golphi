package ui

import (
	"errors"
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

type exitDriver struct {
	*modelessDriver
	blocked map[backend.Peer]bool
	quit    bool
}

func (d *exitDriver) SetInputEnabled(id backend.Peer, enabled bool) error {
	d.check()
	require(d.live[id] && d.configs[id-1].Kind == backend.Form)
	d.blocked[id] = !enabled
	return nil
}

func (d *exitDriver) Quit() {
	d.quit = true
	d.modelessDriver.Quit()
}

// A slow turn may split the independent and application callbacks.
func (d *exitDriver) drain(main *Form) {
	r := main.runtime.(*application)
	for range 10 {
		if !r.hasWork() {
			return
		}
		require(d.dispatch() == nil)
	}
	panic("exit callbacks did not drain")
}

var exitCases = []string{
	"approval", "independent-accept", "independent-cancel",
	"destroy-independent", "destroy-participant", "destroy-main-deferred", "destroy-main-callback", "destroy-main-sync",
}

func TestApplicationExit(t *testing.T) {
	for _, name := range exitCases {
		t.Run(name, func(t *testing.T) { runGraphScenario(t, "exit-"+name) })
	}
}

func init() {
	for _, name := range exitCases {
		extraScenarios["exit-"+name] = func() {
			app, main, fake := modelessApplication()
			d := &exitDriver{modelessDriver: fake, blocked: make(map[backend.Peer]bool)}
			newDriver = func() backend.Driver { return d }
			d.loop = func() {
				switch name {
				case "approval":
					testExitApproval(app, main, d)
				case "independent-accept", "independent-cancel", "destroy-independent":
					testIndependentExit(app, main, d, name)
				case "destroy-participant":
					testDestroyedParticipant(app, main, d)
				default:
					testDestroyedMain(app, main, d, name)
				}
			}
			require(app.Run() == nil && len(d.live) == 0 && len(d.destroyed) == len(d.configs))
		}
	}
}

func testExitApproval(app *Application, main *Form, d *exitDriver) {
	last, first := NewForm(), NewForm()
	edit := NewEdit(first)
	require(edit.SetParent(first) == nil)
	require(app.Show(first) == nil && app.Show(last) == nil && app.Show(first) == nil && last.Hide() == nil)
	r := main.runtime.(*application)
	var order string
	var pending *CloseRequest
	main.SetOnCloseQuery(func() bool { order += "M"; return true })
	first.SetOnCloseRequest(func(q *CloseRequest) {
		require(q.Reason() == CloseReasonApplication)
		order += "F"
		q.Accept()
	})
	last.SetOnCloseRequest(func(q *CloseRequest) {
		require(q.Reason() == CloseReasonApplication)
		order += "L"
		pending = q
		q.Defer()
	})
	for range 2 {
		res, err := main.Close()
		require(err == nil && res == ClosePending && order == "MFL")
	}
	require(app.Show(NewForm()) != nil)
	require(Post(func() {
		require(d.blocked[r.formPeer(main)] && d.blocked[r.formPeer(first)] && !d.blocked[r.formPeer(last)])
		edit.SetText("saved")
		text, err := d.Text(r.peers[&edit.component])
		require(err == nil && text == "saved")
		pending.Cancel()
	}) == nil)
	require(d.dispatch() == nil && edit.Text() == "saved" && !d.quit)
	require(!d.blocked[r.formPeer(main)] && !d.blocked[r.formPeer(first)])
	last.SetOnCloseQuery(func() bool { order += "L"; return true })
	res, err := main.Close()
	require(res == CloseAccepted && err == nil && order == "MFLMFL")
}

func testIndependentExit(app *Application, main *Form, d *exitDriver, mode string) {
	settings, other, document := NewForm(), NewForm(), NewForm()
	require(app.Show(settings) == nil && app.Show(other) == nil && app.Show(document) == nil)
	var queries string
	main.SetOnCloseQuery(func() bool { queries += "M"; return true })
	document.SetOnCloseQuery(func() bool { queries += "D"; return false })
	var results []CloseResult
	record := func(result CloseResult, err error) {
		require(err == nil)
		results = append(results, result)
	}
	start := func(f *Form) *CloseRequest {
		var request *CloseRequest
		f.SetOnCloseRequest(func(q *CloseRequest) {
			require(request == nil && q.Reason() == CloseReasonForm)
			request = q
			q.Defer()
		})
		require(f.CloseAsync(record) == nil && request != nil)
		return request
	}
	a, b := start(settings), start(other)
	var exit []CloseResult
	require(main.CloseAsync(func(result CloseResult, err error) {
		require(err == nil)
		exit = append(exit, result)
	}) == nil)
	require(queries == "" && a.Reason() == CloseReasonForm && b.Reason() == CloseReasonForm)
	switch mode {
	case "independent-cancel":
		b.Cancel()
		d.drain(main)
		require(slices.Equal(exit, []CloseResult{CloseCancelled}))
		require(!other.Destroyed() && !settings.Destroyed() && queries == "")
	case "destroy-independent":
		other.Destroy()
		b.Cancel()
		b.Accept()
		require(other.Destroyed() && d.dispatch() == nil && len(exit) == 0 && len(results) == 0 && queries == "")
	default:
		b.Accept()
		require(d.dispatch() == nil && other.Destroyed() && len(exit) == 0 && queries == "")
	}
	a.Accept()
	d.drain(main)
	require(settings.Destroyed())
	require(!d.quit && !main.Destroyed() && !document.Destroyed() && slices.Equal(exit, []CloseResult{CloseCancelled}))
	switch mode {
	case "independent-cancel":
		require(queries == "" && slices.Equal(results, []CloseResult{CloseCancelled, CloseAccepted}))
	case "destroy-independent":
		require(queries == "MD" && slices.Equal(results, []CloseResult{CloseAccepted}))
	default:
		require(queries == "MD" && slices.Equal(results, []CloseResult{CloseAccepted, CloseAccepted}))
	}
}

func testDestroyedParticipant(app *Application, main *Form, d *exitDriver) {
	first, last := NewForm(), NewForm()
	require(app.Show(first) == nil && app.Show(last) == nil)
	var pending *CloseRequest
	var queries string
	first.SetOnCloseRequest(func(q *CloseRequest) {
		queries += "F"
		q.Defer()
		pending = q
	})
	last.SetOnCloseQuery(func() bool { queries += "L"; return false })
	var results []CloseResult
	require(main.CloseAsync(func(result CloseResult, err error) {
		require(err == nil)
		results = append(results, result)
	}) == nil)
	require(queries == "F")
	first.Destroy()
	pending.Accept()
	pending.Cancel()
	d.drain(main)
	require(queries == "FL")
	require(first.Destroyed() && !last.Destroyed() && !main.Destroyed() && !d.quit)
	require(slices.Equal(results, []CloseResult{CloseCancelled}))
}

func testDestroyedMain(app *Application, main *Form, d *exitDriver, mode string) {
	require(app.Show(NewForm()) == nil)
	if mode == "destroy-main-sync" {
		main.SetOnCloseRequest(func(q *CloseRequest) { main.Destroy() })
		result, err := main.Close()
		require(result == CloseAccepted && err == nil && main.Destroyed() && d.quit)
		return
	}
	var pending *CloseRequest
	main.SetOnCloseRequest(func(q *CloseRequest) {
		pending = q
		q.Defer()
	})
	calls := 0
	require(main.CloseAsync(func(result CloseResult, err error) {
		require(mode == "destroy-main-callback" && err == nil && result == CloseAccepted)
		main.Destroy()
		require(main.Destroyed())
		calls++
	}) == nil)
	require(main.CloseAsync(func(CloseResult, error) { panic("callback after main destruction") }) == nil)
	if mode == "destroy-main-deferred" {
		main.Destroy()
		pending.Accept()
		require(d.dispatch() == nil && calls == 0)
	} else {
		pending.Accept()
		require(d.dispatch() == nil && calls == 1)
	}
	require(main.Destroyed() && d.quit && Post(func() {}) != nil)
}

func TestGlobalClosing(t *testing.T) {
	for _, name := range []string{"cleanup", "panic"} {
		t.Run(name, func(t *testing.T) { runGraphScenario(t, "closing-"+name) })
	}
}

func init() {
	for _, name := range []string{"cleanup", "panic"} {
		extraScenarios["closing-"+name] = func() {
			app, main, d := modelessApplication()
			app.SetPostQueueCapacity(1)
			edit := NewEdit(main)
			require(edit.SetParent(main) == nil)
			edit.SetOnChange(func() { panic("unexpected change") })
			var q *CloseRequest
			main.SetOnCloseRequest(func(req *CloseRequest) { q = req; q.Defer() })
			calls := ""
			d.loop = func() {
				d.destroyError = 1
				fail := func() { panic("ordinary task after exit") }
				require(Post(fail) == nil && Post(fail) == ErrPostQueueFull)
				require(main.CloseAsync(func(result CloseResult, err error) {
					require(err == nil && result == CloseAccepted && !main.Destroyed() && d.live[1])
					calls += "A"
					edit.SetText("silent")
					require(edit.Text() == "silent" && !edit.pending && Post(fail) == ErrNotRunning)
					require(main.Hide() != nil && app.Show(main) != nil && app.Show(NewForm()) != nil)
					require(edit.SetBounds(1, 1, 1, 1) != nil && edit.SetParent(nil) != nil && edit.SetAnchors(0) != nil)
					require(main.OpenFileDialog(FileDialogOptions{}, func(string, error) { fail() }) != nil)
					require(main.CloseAsync(func(CloseResult, error) { fail() }) != nil)
					if name == "panic" {
						panic("closing panic")
					}
				}) == nil)
				require(main.CloseAsync(func(result CloseResult, err error) {
					require(err == nil && result == CloseAccepted)
					calls += "B"
				}) == nil)
				worker := make(chan error, 1)
				go func() { worker <- Post(fail) }()
				q.Accept()
				err := <-worker
				require((err == ErrNotRunning || err == ErrPostQueueFull) && Post(fail) == ErrNotRunning && calls == "")
				for main.runtime.(*application).hasWork() {
					d.dispatch()
				}
			}
			err := app.Run()
			require(errors.Is(err, errModelessDestroy))
			if name == "panic" {
				var diag *panicDiagnostic
				require(calls == "A" && errors.As(err, &diag) && diag.panic.Value == "closing panic" && len(diag.panic.Stack) > 0)
			} else {
				require(calls == "AB")
			}
		}
	}
}
