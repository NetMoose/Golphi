package ui

import "github.com/NetMoose/Golphi/internal/backend"

// eventDispatcher belongs to one Run. Only the Post queue crosses threads.
// Notifications validate their generation and report whether user code ran.
type eventDispatcher struct {
	queue         *backend.Queue
	notifications []func() bool
	depth         int
	dispatching   bool
}

func (d *eventDispatcher) inCallback() bool { return d.depth != 0 }

func (d *eventDispatcher) call(fn func()) {
	d.depth++
	defer func() { d.depth-- }()
	fn()
}

func (d *eventDispatcher) enqueueEvent(fn func() bool) {
	d.notifications = append(d.notifications, fn)
}

func (d *eventDispatcher) popNotification() func() bool {
	fn := d.notifications[0]
	d.notifications[0] = nil
	d.notifications = d.notifications[1:]
	if len(d.notifications) == 0 {
		d.notifications = nil
	}
	return fn
}

// dispatch is entered from the outer native loop only. A synchronous close
// query may reenter application code, but cannot start another deferred turn.
func (r *application) dispatch() *backend.Panic {
	if !r.eventsRunning() || r.dispatching || r.depth != 0 {
		return r.primary
	}
	r.dispatching = true
	defer func() { r.dispatching = false }()
	if p := backend.Capture(r.turn); p != nil {
		r.failure(p)
		r.driver.Quit()
	}
	return r.primary
}

func (r *application) turn() {
	for r.running {
		r.cleanupPending()
		if !r.running {
			return
		}
		if len(r.notifications) > 0 {
			r.popNotification()()
		} else if fn := r.queue.Pop(); fn != nil {
			r.call(fn)
		} else {
			return
		}
	}
}
