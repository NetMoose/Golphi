package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

var (
	errModelessCreate  = errors.New("secondary control creation failed")
	errModelessShow    = errors.New("secondary presentation failed")
	errModelessDestroy = errors.New("secondary destruction failed")
)

type modelessDriver struct {
	runFake
	live         map[backend.Peer]bool
	visible      map[backend.Peer]bool
	activated    []backend.Peer
	destroyed    []backend.Peer
	loopCount    int
	dispatch     func() *backend.Panic
	failCreate   bool
	failShow     bool
	destroyError backend.Peer
	destroyPanic backend.Peer
}

func (d *modelessDriver) Create(cfg backend.Config) (backend.Peer, error) {
	p, err := d.runFake.Create(cfg)
	d.live[p] = true
	if d.failCreate && cfg.Kind == backend.Edit {
		return p, errModelessCreate
	}
	return p, err
}

func (d *modelessDriver) Text(p backend.Peer) (string, error) {
	if d.failShow && d.configs[int(p)-1].Kind == backend.Edit {
		return "native attempt readback", nil
	}
	return d.runFake.Text(p)
}

func (d *modelessDriver) Show(p backend.Peer) error {
	require(d.live[p])
	d.visible[p] = true
	d.cb.Event(backend.Event{Kind: backend.Change, Peer: p, Text: "presentation noise"})
	if d.failShow && d.configs[int(p)-1].Kind == backend.Form {
		return errModelessShow
	}
	return d.runFake.Show(p)
}

func (d *modelessDriver) Hide(p backend.Peer) error {
	require(d.live[p] && d.configs[int(p)-1].Kind == backend.Form)
	delete(d.visible, p)
	return nil
}

func (d *modelessDriver) Activate(p backend.Peer) error {
	require(d.live[p] && d.configs[int(p)-1].Kind == backend.Form)
	d.visible[p] = true
	d.activated = append(d.activated, p)
	return nil
}

func (d *modelessDriver) Destroy(p backend.Peer) error {
	require(d.live[p])
	d.destroyed = append(d.destroyed, p)
	if p == d.destroyError {
		return errModelessDestroy
	}
	if p == d.destroyPanic {
		panic("cleanup panic value")
	}
	delete(d.live, p)
	delete(d.visible, p)
	return d.runFake.Destroy(p)
}

func (d *modelessDriver) Run(dispatch func() *backend.Panic) (*backend.Panic, error) {
	d.loopCount++
	d.dispatch = dispatch
	return d.runFake.Run(dispatch)
}

func modelessApplication() (*Application, *Form, *modelessDriver) {
	f := NewForm()
	app := NewApplication()
	app.SetMainForm(f)
	d := &modelessDriver{live: make(map[backend.Peer]bool), visible: make(map[backend.Peer]bool)}
	newDriver = func() backend.Driver { return d }
	return app, f, d
}

func TestApplicationRunAdmission(t *testing.T) { runGraphScenario(t, "application-admission") }
func TestModelessWindowLifecycle(t *testing.T) { runGraphScenario(t, "modeless-lifecycle") }
func TestModelessShowRollback(t *testing.T) {
	for _, mode := range []string{"create", "show", "fatal"} {
		t.Run(mode, func(t *testing.T) { runGraphScenario(t, "modeless-rollback-"+mode) })
	}
}
func TestModelessCloseQueryPanic(t *testing.T) {
	for _, origin := range []string{"native", "programmatic"} {
		t.Run(origin, func(t *testing.T) { runGraphScenario(t, "modeless-query-panic-"+origin) })
	}
}

func init() {
	extraScenarios["application-admission"] = func() {
		app := NewApplication()
		d := &runFake{}
		newDriver = func() backend.Driver { return d }
		require(app.Run() != nil && d.calls == 0 && Post(func() {}) != nil)
		main := NewForm()
		app.SetMainForm(main)
		worker := make(chan error)
		go func() { worker <- app.Run() }()
		require(<-worker != nil && d.calls == 0)
		d.loop = func() {
			require(Post(func() {}) == nil)
			calls := d.calls
			require(main.Run() != nil && app.Run() != nil && d.calls == calls)
		}
		require(app.Run() == nil)
		calls := d.calls
		require(main.Run() != nil && d.calls == calls && Post(func() {}) != nil)
		main.Destroy()
		expectPanic(func() { _ = app.Run() })
	}
	extraScenarios["modeless-lifecycle"] = modelessLifecycle
	for _, mode := range []string{"create", "show", "fatal"} {
		extraScenarios["modeless-rollback-"+mode] = func() { modelessRollback(mode) }
	}
	extraScenarios["modeless-query-panic-native"] = func() { modelessQueryPanic(false) }
	extraScenarios["modeless-query-panic-programmatic"] = func() { modelessQueryPanic(true) }
}

func modelessLifecycle() {
	app, main, d := modelessApplication()
	edit := NewEdit(main)
	require(edit.SetParent(main) == nil)
	changes := 0
	edit.SetOnChange(func() {
		changes++
		if changes == 1 {
			edit.SetText("pending")
		}
	})
	d.loop = func() {
		edit.SetText("first")
		settings := NewForm()
		settings.SetClientSize(200, 150)
		button := NewButton(settings)
		require(button.SetParent(settings) == nil)
		button.SetBounds(1, 2, 80, 30)
		button.SetText("prepared")
		clicks := 0
		button.SetOnClick(func() { clicks++ })
		require(len(d.live) == 2 && app.Show(settings) == nil && clicks == 0)
		peer := main.runtime.(*application).peers[&settings.component]
		buttonPeer := main.runtime.(*application).peers[&button.component]
		require(d.visible[peer] && d.configs[int(buttonPeer)-1].Parent == peer)
		require(d.configs[int(peer)-1].Bounds == (backend.Bounds{Width: 200, Height: 150}))
		require(d.configs[int(buttonPeer)-1].Bounds == (backend.Bounds{X: 1, Y: 2, Width: 80, Height: 30}))

		queries, posted := 0, 0
		settings.SetOnCloseQuery(func() bool {
			queries++
			settings.SetTitle("kept")
			closed, err := settings.Close()
			require(closed == CloseCancelled && err != nil)
			return false
		})
		require(Post(func() { posted++ }) == nil)
		d.cb.Event(backend.Event{Kind: backend.CloseRequest, Peer: buttonPeer})
		d.cb.Event(backend.Event{Kind: backend.CloseRequest, Peer: peer, Generation: 1})
		require(queries == 0)
		d.cb.Event(backend.Event{Kind: backend.CloseRequest, Peer: peer})
		require(queries == 1 && d.visible[peer] && settings.Title() == "kept" && !settings.Destroyed())
		require(edit.pending && d.dispatch() == nil && posted == 1 && changes == 2)
		require(settings.Hide() == nil && !d.visible[peer] && queries == 1)
		require(settings.ControlCount() == 1 && settings.Control(0) == button)
		expectPanic(func() { settings.SetClientSize(250, 180) })
		require(button.SetBounds(2, 2, 80, 30) == nil && button.SetAnchors(AnchorRight) == nil)
		require(!d.visible[peer] && button.bounds.X == 2 && d.configs[int(buttonPeer)-1].Bounds == button.bounds)
		require(app.Show(settings) == nil && app.Show(settings) == nil)
		require(d.visible[peer] && slices.Equal(d.activated, []backend.Peer{peer, peer}) && button.Text() == "prepared")
		d.cb.Event(backend.Event{Kind: backend.Click, Peer: buttonPeer})
		require(clicks == 1)
		settings.SetOnCloseQuery(func() bool { queries += 10; return false })
		closed, err := settings.Close()
		require(closed == CloseCancelled && err == nil && queries == 11)
		settings.SetOnCloseQuery(nil)
		d.inside = true
		closed, err = settings.Close()
		require(closed == CloseAccepted && err == nil && settings.Destroyed() && button.Destroyed() && d.live[peer])
		d.cb.Event(backend.Event{Kind: backend.Click, Peer: buttonPeer})
		d.cb.Event(backend.Event{Kind: backend.CloseRequest, Peer: peer})
		require(clicks == 1 && queries == 11)
		d.inside = false
		expectPanic(func() { _ = app.Show(settings) })
		require(d.dispatch() == nil && !d.live[peer] && !d.live[buttonPeer])

		require(main.Hide() == nil && len(d.visible) == 1) // Existing main Edit remains a native child.
		require(Post(func() { require(app.Show(main) == nil && d.visible[1]); posted++ }) == nil)
		require(d.dispatch() == nil && posted == 2)
		other, hidden := NewForm(), NewForm()
		for _, form := range []*Form{other, hidden} {
			form.SetTitle("kept")
			form.SetOnCloseQuery(func() bool { queries++; return true })
			require(app.Show(form) == nil)
		}
		r := main.runtime.(*application)
		require(r.peers[&other.component] != r.peers[&hidden.component])
		require(hidden.Hide() == nil)
		require(Post(func() { panic("post ran after main close") }) == nil)
		closed, err = main.Close()
		require(closed == CloseAccepted && err == nil && Post(func() {}) != nil)
		require(queries == 13 && len(d.destroyed) == 2)
	}
	require(app.Run() == nil && d.loopCount == 1 && len(d.live) == 0 && len(d.destroyed) == 6)
}

func modelessRollback(mode string) {
	app, main, d := modelessApplication()
	trigger := NewButton(main)
	require(trigger.SetParent(main) == nil)
	mainClicks := 0
	trigger.SetOnClick(func() { mainClicks++ })
	d.loop = func() {
		f := NewForm()
		f.SetTitle("settings")
		first, last := NewButton(f), NewEdit(f)
		require(first.SetParent(f) == nil && last.SetParent(f) == nil)
		clicks, changes := 0, 0
		first.SetOnClick(func() { clicks++ })
		last.SetOnChange(func() { changes++ })
		last.SetText("prepared")
		r := main.runtime.(*application)
		running := 0
		require(Post(func() { running++ }) == nil)
		d.failCreate = mode == "create"
		d.failShow = !d.failCreate
		cause := errModelessShow
		if d.failCreate {
			cause = errModelessCreate
		}
		if mode == "fatal" {
			d.destroyError = 5
		}
		err := app.Show(f)
		require(errors.Is(err, cause) && !f.Destroyed() && last.Text() == "prepared" && changes == 0)
		require(f.runtime == nil && first.runtime == nil && last.runtime == nil && len(r.components) == 2)
		if mode == "fatal" {
			require(errors.Is(err, errModelessDestroy) && Post(func() {}) != nil)
			require(d.live[1] && d.live[2] && d.dispatch() == nil && running == 0)
			return
		}
		require(len(d.live) == 2 && !d.visible[3] && f.Title() == "settings")
		require(slices.Equal(d.destroyed, []backend.Peer{5, 4, 3}))
		require(last.savedInput != nil && last.savedInput.Text == "prepared")
		d.cb.Event(backend.Event{Kind: backend.Click, Peer: 2})
		d.cb.Event(backend.Event{Kind: backend.Click, Peer: 4})
		d.cb.Event(backend.Event{Kind: backend.CloseRequest, Peer: 3})
		require(mainClicks == 1 && clicks == 0 && d.dispatch() == nil && running == 1)
		d.failCreate, d.failShow = false, false
		require(app.Show(f) == nil)
		p := r.peers[&first.component]
		require(p > 4 && last.Text() == "prepared" && changes == 0)
		d.cb.Event(backend.Event{Kind: backend.Click, Peer: p})
		require(clicks == 1)
	}
	err := app.Run()
	if mode == "fatal" {
		require(errors.Is(err, errModelessShow) && errors.Is(err, errModelessDestroy))
		require(!d.live[1] && !d.live[2] && mainClicks == 0)
		return
	}
	require(err == nil && len(d.live) == 0 && mainClicks == 1)
}

func modelessQueryPanic(programmatic bool) {
	app, main, d := modelessApplication()
	edit := NewEdit(main)
	require(edit.SetParent(main) == nil)
	edit.SetOnChange(func() { edit.SetText("pending after change") })
	d.loop = func() {
		secondary := NewForm()
		require(app.Show(secondary) == nil)
		d.destroyError, d.destroyPanic = 1, 3
		secondary.SetOnCloseQuery(func() bool { panic("query panic value") })
		edit.SetText("change")
		require(edit.pending && Post(func() { panic("pending task ran") }) == nil)
		d.inside = true
		if programmatic {
			closed, err := secondary.Close()
			require(closed == CloseCancelled && err != nil)
		} else {
			d.cb.Event(backend.Event{Kind: backend.CloseRequest, Peer: 3})
		}
		require(!edit.pending && Post(func() {}) != nil && len(d.destroyed) == 0 && !secondary.Destroyed())
		d.inside = false
	}
	err := app.Run()
	require(errors.Is(err, errModelessDestroy) && strings.Contains(err.Error(), "query panic value"))
	require(strings.Contains(err.Error(), "cleanup panic value"))
	var diagnostic *panicDiagnostic
	require(errors.As(err, &diagnostic) && diagnostic.phase == "callback")
	require(strings.Contains(string(diagnostic.panic.Stack), "modelessQueryPanic"))
	require(slices.Equal(d.destroyed, []backend.Peer{3, 2, 1}))
}

func TestTreeMovePreservesPendingFormCleanup(t *testing.T) {
	runGraphScenario(t, "modeless-pending-tree-move")
}

func init() {
	extraScenarios["modeless-pending-tree-move"] = func() {
		app := NewApplication()
		main := NewForm()
		app.SetMainForm(main)
		panel, edit := NewPanel(main), NewEdit(main)
		require(panel.SetParent(main) == nil && edit.SetParent(main) == nil)
		d := &treeFake{}
		newDriver = func() backend.Driver { return d }
		d.loop = func() {
			secondary := NewForm()
			button := NewButton(secondary)
			require(button.SetParent(secondary) == nil && app.Show(secondary) == nil)
			r := main.runtime.(*application)
			rootPeer, buttonPeer := r.peers[&secondary.component], r.peers[&button.component]
			d.inside = true
			d.cb.Event(backend.Event{Kind: backend.CloseRequest, Peer: rootPeer})
			require(secondary.Destroyed() && button.Destroyed() && d.released[rootPeer] == 0)
			require(edit.SetParent(panel) == nil && edit.Parent() == panel)
			d.inside = false
			require(d.dispatch() == nil && d.released[rootPeer] == 1 && d.released[buttonPeer] == 1)
		}
		require(app.Run() == nil)
	}
}
