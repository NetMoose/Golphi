package ui

import (
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

const (
	batchLimit   = 8
	turnLimit    = 32
	turnDuration = 4 * time.Millisecond
)

// eventDispatcher belongs to one Run. Only the Post queue crosses threads.
// Notifications validate their generation and report whether user code ran.
type eventDispatcher struct {
	queue         *backend.Queue
	notifications []notification
	depth         int
	dispatching   bool
	postsNext     bool
	now           func() time.Time
}

func (d *eventDispatcher) inCallback() bool { return d.depth != 0 }

func (d *eventDispatcher) call(fn func()) {
	d.depth++
	defer func() { d.depth-- }()
	fn()
}

func (d *eventDispatcher) enqueueEvent(fn func() bool) {
	d.notifications = append(d.notifications, notification{run: fn})
}

func (d *eventDispatcher) popNotification() func() bool {
	fn := d.notifications[0].run
	d.notifications[0] = notification{}
	d.notifications = d.notifications[1:]
	if len(d.notifications) == 0 {
		d.notifications = nil
	}
	return fn
}

// dispatch is entered from the outer native loop only. A synchronous close
// query may reenter application code, but cannot start another deferred turn.
func (r *application) dispatch() *backend.Panic {
	if !r.running || r.treeChanging || r.dispatching || r.depth != 0 {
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

// hasWork is sampled on the UI thread before blocking in the native loop.
// A concurrent Post after this check wakes the loop through the driver.
func (r *application) hasWork() bool {
	return r.running && (len(r.closeWork) > 0 || r.pendingDestruction || len(r.notifications) > 0 || r.queue.Len() > 0)
}

func (r *application) turn() {
	// Completion callbacks have their own snapshot. They must survive
	// queue shutdown and never run inside the request that registered them.
	if len(r.closeWork) > 0 && (r.closing || !r.ordinaryNext || (len(r.notifications) == 0 && r.queue.Len() == 0)) {
		r.ordinaryNext = true
		r.finishClosures()
		return
	}
	r.ordinaryNext = false
	// Both queues append at the tail. Canceled notifications keep their
	// position until visited, so counts freeze eligibility without copying
	// callbacks or releasing Post capacity before a task actually starts.
	notifications, posts := len(r.notifications), r.queue.Len()
	r.cleanupPending()
	now := r.now
	if now == nil {
		now = time.Now
	}
	deadline := now().Add(turnDuration)
	calls := 0
	for r.running && (notifications > 0 || posts > 0) {
		takePost := posts > 0 && (r.postsNext || notifications == 0)
		// Rotate even when a single slow callback consumes the whole turn.
		r.postsNext = !takePost
		for batch := 0; batch < batchLimit; {
			ran := true
			if takePost {
				if posts == 0 {
					break
				}
				posts--
				fn := r.queue.Pop()
				if fn == nil {
					return
				}
				r.call(fn)
			} else {
				if notifications == 0 {
					break
				}
				r.orderResize(notifications)
				notifications--
				ran = r.popNotification()()
			}
			if !r.running || r.closing {
				return
			}
			r.cleanupPending()
			if ran {
				batch++
				calls++
			}
			if !r.running || r.closing || calls >= turnLimit || !now().Before(deadline) {
				return
			}
		}
	}
}
