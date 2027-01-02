package ui

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"sync/atomic"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/uithread"
)

var runUsed atomic.Bool
var runActive atomic.Bool

// Run запускает единственный native UI на startup-потоке. Уничтоженная форма
// вызывает panic прежде любых проверок. Отклонённый вызов живой формы возвращает
// error без расхода допуска; прошедшая проверки попытка расходуется навсегда.
func (f *Form) Run() error {
	return (&Application{main: f}).Run()
}

// Run starts the native UI on the startup thread. A validated attempt is shared
// with Form.Run and can be made once per process.
func (a *Application) Run() (err error) {
	f := a.main
	if f == nil {
		return errors.New("ui: Run requires a main form")
	}
	f.guardAlive()
	if !uithread.IsUI() {
		return errors.New("ui: Run requires the startup UI thread")
	}
	if !runUsed.CompareAndSwap(false, true) {
		return errors.New("ui: Run attempt already used")
	}
	runActive.Store(true)
	defer runActive.Store(false)
	r := &application{
		form: f, peers: make(map[*component]backend.Peer),
		components: make(map[backend.Peer]*component), bindingGenerations: make(map[backend.Peer]uint64),
	}
	a.runtime = r
	participants := formParticipants(f)
	for _, c := range participants {
		c.started = true
	}
	var attempt []preparedPeer
	defer func() {
		r.stop()
		if r.driver != nil {
			r.cleanupOp("quit", func() error { r.driver.Quit(); return nil })
			r.destroyPrepared(attempt)
			for i := len(r.created) - 1; i >= 0; i-- {
				r.destroyPeer(r.created[i])
			}
			r.cleanupOp("close", r.driver.Close)
		}
		for _, c := range r.participants {
			if c.form != nil {
				c.form.closing = false
				c.form.approved = false
			}
			c.runtime = nil
		}
		a.runtime = nil
		err = errors.Join(err, errors.Join(r.failures...))
	}()
	r.driver = newDriver()
	r.queue = backend.NewQueueWithCapacity(r.driver.Wake, a.postQueueCapacity)
	if err = r.driver.Init(backend.Callbacks{Event: r.event, Failure: r.failure, HasWork: r.hasWork}); err != nil || r.failed {
		return err
	}
	if err = r.prepareForm(f, &attempt); err != nil || r.failed {
		return err
	}
	r.publishForm(participants, attempt)
	attempt = nil
	r.running = true
	r.queue.Open()
	postQueue.Store(r.queue)
	p, e := r.driver.Run(r.dispatch)
	if p != nil {
		r.failure(p)
	}
	return e
}

// formParticipants includes detached owned controls so stop and cascade
// share the same logical membership as an attached tree.
func formParticipants(f *Form) []*component {
	var participants []*component
	// Every non-form has exactly one owner in this form, even when detached.
	var collect func(*component)
	collect = func(c *component) {
		participants = append(participants, c)
		for child := range c.owned {
			collect(child)
		}
	}
	collect(&f.component)
	sort.Slice(participants, func(i, j int) bool { return participants[i].order < participants[j].order })
	return participants
}

type preparedPeer struct {
	component *component
	peer      backend.Peer
	text      string
}

// prepareForm leaves bindings and logical properties untouched until every
// presentation request succeeds. The caller owns all returned attempt peers.
func (r *application) prepareForm(f *Form, attempt *[]preparedPeer) error {
	if _, ok := r.driver.(backend.Geometry); !ok && (f.resizable || f.minimum.Width != 0) {
		return errors.New("ui: backend does not support configurable window geometry")
	}
	var create func(*component, backend.Peer) error
	create = func(c *component, parent backend.Peer) error {
		if _, ok := r.driver.(backend.ControlVisibility); c.hidden && !ok {
			return errVisibilityUnsupported
		}
		if _, ok := r.driver.(backend.Allocation); c.clip != nil && !ok {
			return errAllocationUnsupported
		}
		cfg := backend.Config{Clip: c.clip, Hidden: c.hidden, Kind: c.kind, Parent: parent, Text: c.text, Bounds: c.bounds, Input: c.copySavedInput(), Control: c.controlState}
		if c.form != nil {
			cfg.Resizable = f.resizable
			cfg.MinClientSize = f.minimum
		}
		p, err := r.driver.Create(cfg)
		if p != 0 {
			*attempt = append(*attempt, preparedPeer{component: c, peer: p})
		}
		if err != nil || r.failed {
			return err
		}
		if p == 0 {
			return errors.New("ui: backend returned zero peer")
		}
		if c.canvas != nil {
			if err := r.attachDesignerSurface(c, p); err != nil || r.failed {
				return err
			}
		}
		for _, child := range c.children {
			if err := create(child, p); err != nil || r.failed {
				return err
			}
		}
		return nil
	}
	if err := create(&f.component, 0); err != nil || r.failed {
		return err
	}
	for i := range *attempt {
		node := &(*attempt)[i]
		actual, err := r.driver.Text(node.peer)
		if err != nil || r.failed {
			return err
		}
		node.text = actual
	}
	for _, node := range *attempt {
		if node.component.hidden {
			continue
		}
		if err := r.driver.Show(node.peer); err != nil || r.failed {
			return err
		}
	}
	return nil
}

func (r *application) publishForm(participants []*component, attempt []preparedPeer) {
	for _, node := range attempt {
		c := node.component
		r.peers[c] = node.peer
		r.components[node.peer] = c
		r.created = append(r.created, c)
		c.text = node.text
		c.savedInput = nil
	}
	for _, c := range participants {
		c.started = true
		c.runtime = r
	}
	r.participants = append(r.participants, participants...)
	for _, node := range attempt {
		c := node.component
		c.rebase()
		c.laidOut = true
		if c.kind == backend.Panel || c.form != nil {
			r.notifyResize(c, backend.Bounds{}, true)
		}
	}
}

func (r *application) destroyPrepared(attempt []preparedPeer) {
	for i := len(attempt) - 1; i >= 0; i-- {
		r.cleanupOp("destroy", func() error { return r.driver.Destroy(attempt[i].peer) })
	}
}

type application struct {
	form   *Form
	driver backend.Driver
	eventDispatcher
	closeCoordinator
	participants, created []*component
	peers                 map[*component]backend.Peer
	components            map[backend.Peer]*component
	bindingGenerations    map[backend.Peer]uint64
	treeChanging          bool
	pendingDestruction    bool
	running, failed       bool
	primary               *backend.Panic
	failures              []error
}
type panicDiagnostic struct {
	phase string
	panic *backend.Panic
}

func (e *panicDiagnostic) Error() string {
	return fmt.Sprintf("ui: %s panic: %v\n%s", e.phase, e.panic.Value, e.panic.Stack)
}
func (r *application) stop() {
	// Queue.Stop is the admission boundary, including workers holding a loaded
	// pointer. Publication is cleared only after its native wakes are fenced.
	if r.queue != nil {
		r.queue.Stop()
		postQueue.CompareAndSwap(r.queue, nil)
	}
	r.running = false
	r.exit = nil
	r.closeWork = nil
	r.notifications = nil
	for _, c := range r.participants {
		if c.form != nil {
			c.form.request = nil
		}
		c.cancelTextNotification()
		r.cancelResize(c)
	}
}
func (r *application) failure(p *backend.Panic) {
	r.failed = true
	r.stop()
	if p != nil && r.primary == nil {
		r.primary = p
		r.failures = append(r.failures, &panicDiagnostic{phase: "callback", panic: p})
	}
}
func (r *application) cleanupOp(name string, fn func() error) {
	var err error
	p := backend.Capture(func() { err = fn() })
	if err != nil {
		r.failures = append(r.failures, fmt.Errorf("ui: %s: %w", name, err))
	}
	if p != nil {
		r.failures = append(r.failures, &panicDiagnostic{phase: name, panic: p})
	}
}
func (r *application) destroyPeer(c *component) {
	p := r.peers[c]
	if p == 0 {
		return
	}
	delete(r.peers, c)
	delete(r.components, p)
	delete(r.bindingGenerations, p)
	r.cleanupOp("destroy", func() error { return r.driver.Destroy(p) })
}
func (r *application) componentDestroyed(c *component) {
	r.cancelResize(c)
	r.pendingDestruction = true
	if c.parent != nil && r.peers[c] != 0 {
		c.releaseParent = r.peers[c.parent.componentIdentity()]
	}
	if c == &r.form.component {
		if r.exit != nil {
			r.exit.result = CloseAccepted
		}
		r.stop()
		r.driver.Quit()
	} else if c.form != nil {
		r.forgetForm(c.form)
	}
	// Resource release happens in outer dispatch or after native Run returns.
}
func (r *application) event(e backend.Event) {
	if !r.eventsRunning() {
		return
	}
	c := r.components[e.Peer]
	if c == nil || c.Destroyed() || r.bindingGenerations[e.Peer] != e.Generation {
		return
	}
	if c.hiddenInTree() && !(e.Kind == backend.Change && e.DeferredChange) {
		return
	}
	if f := c.ownerRoot(); f.closing || (f.approved && e.Kind != backend.ClientResize) {
		return
	}
	if p := backend.Capture(func() {
		switch e.Kind {
		case backend.ClientResize:
			if c.form != nil {
				r.resizeClient(c, e.Bounds.Width, e.Bounds.Height)
			}
		case backend.CloseRequest:
			if c.form != nil {
				_, _ = c.form.Close()
			}
		case backend.Click:
			c.nativeClick()
		case backend.Change:
			c.nativeText(e.Text)
		case backend.CheckedChange, backend.SelectionChange:
			c.nativeControlValue(e)
		}
	}); p != nil {
		r.failure(p)
		r.driver.Quit()
	}
}
func (r *application) cleanupPending() {
	if r.pendingDestruction {
		r.pendingDestruction = false
		for i := len(r.created) - 1; i >= 0; i-- {
			if c := r.created[i]; c.Destroyed() {
				r.destroyPeer(c)
			}
		}
		if len(r.failures) == 0 {
			r.created = slices.DeleteFunc(r.created, (*component).Destroyed)
			r.participants = slices.DeleteFunc(r.participants, func(c *component) bool {
				if !c.Destroyed() {
					return false
				}
				c.runtime = nil
				return true
			})
		}
	}
	if len(r.failures) > 0 {
		r.stop()
		r.driver.Quit()
	}
}
func (r *application) eventsRunning() bool { return r.running && !r.treeChanging && !r.closing }
func (r *application) syncText(c *component, text string) string {
	p := r.peers[c]
	if p == 0 {
		return text
	}
	if err := r.driver.SetText(p, text); err != nil {
		panic(err)
	}
	actual, err := r.driver.Text(p)
	if err != nil {
		panic(err)
	}
	return actual
}
