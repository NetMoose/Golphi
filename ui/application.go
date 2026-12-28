package ui

import (
	"errors"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/uithread"
)

// Application runs a main form and any modeless forms in one native event loop.
type Application struct {
	main              *Form
	runtime           *application
	postQueueCapacity int
}

// NewApplication prepares an application without creating native resources.
func NewApplication() *Application { return &Application{} }

// SetPostQueueCapacity limits accepted Post tasks waiting to start (default
// 1024). A running task no longer counts toward the limit. The method panics
// if n is nonpositive or a Run attempt has passed validation in this process.
func (a *Application) SetPostQueueCapacity(n int) {
	if n <= 0 {
		panic("ui: Post queue capacity must be positive")
	}
	if runUsed.Load() {
		panic("ui: cannot change Post queue capacity once Run has started")
	}
	a.postQueueCapacity = n
}

// SetMainForm assigns the main form before Run. Passing nil clears the assignment.
func (a *Application) SetMainForm(f *Form) {
	guardPreparationThread()
	if a.runtime != nil {
		panic("ui: cannot change the main form during Run")
	}
	if f != nil {
		f.guardAlive()
	}
	a.main = f
}

// Show opens a modeless form or activates its existing window. Call on the UI
// thread during Run. It returns after requesting presentation.
func (a *Application) Show(f *Form) error {
	if f == nil {
		return errors.New("ui: Show requires a form")
	}
	f.guardAlive()
	if !uithread.IsUI() {
		return errors.New("ui: Show requires the UI thread")
	}
	r := a.runtime
	if r == nil || !r.eventsRunning() || f.closing {
		return errors.New("ui: Show requires a running application")
	}
	if f.runtime != nil {
		p := r.formPeer(f)
		if p == 0 {
			return errors.New("ui: form belongs to another application")
		}
		d, ok := r.driver.(backend.WindowVisibility)
		if !ok {
			return errors.New("ui: backend does not support window activation")
		}
		return d.Activate(p)
	}
	if r.exit != nil {
		return errors.New("ui: cannot open a new form during exit approval")
	}
	return r.firstShow(f)
}

func (r *application) firstShow(f *Form) error {
	r.treeChanging = true
	defer func() { r.treeChanging = false }()
	participants := formParticipants(f)
	var attempt []preparedPeer
	var err error
	p := backend.Capture(func() { err = r.prepareForm(f, participants, &attempt) })
	if err == nil && p == nil && !r.failed {
		r.publishForm(participants, attempt)
		return nil
	}

	// Attempt peers never entered the routing tables. Only the driver may
	// retain native resources for cleanup after the callback returns.
	failuresBefore := len(r.failures)
	r.destroyPrepared(attempt)
	if p != nil {
		r.failure(p)
	}
	if len(r.failures) == failuresBefore && !r.failed {
		return err
	}
	r.failed = true
	r.stop()
	if err != nil {
		r.failures = append(r.failures, err)
	}
	r.cleanupOp("quit", func() error { r.driver.Quit(); return nil })
	return errors.Join(r.failures...)
}

// Hide hides a materialized form while preserving its window and components.
// Call on the UI thread during Run.
func (f *Form) Hide() error {
	f.guardAlive()
	r, p, err := f.runningForm("Hide")
	if err != nil {
		return err
	}
	d, ok := r.driver.(backend.WindowVisibility)
	if !ok {
		return errors.New("ui: backend does not support hiding windows")
	}
	return d.Hide(p)
}

func (f *Form) runningForm(operation string) (*application, backend.Peer, error) {
	if !uithread.IsUI() {
		return nil, 0, errors.New("ui: " + operation + " requires the UI thread")
	}
	r, _ := f.runtime.(*application)
	if r != nil && r.eventsRunning() && !f.closing {
		if p := r.formPeer(f); p != 0 {
			return r, p, nil
		}
	}
	return nil, 0, errors.New("ui: " + operation + " requires a running form")
}

func (r *application) formPeer(f *Form) backend.Peer {
	if f.runtime != r {
		return 0
	}
	return r.peers[&f.component]
}
