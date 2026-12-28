package ui

import (
	"errors"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/uithread"
)

// CloseResult describes a decision, not the result of native cleanup.
type CloseResult uint8

const (
	CloseCancelled CloseResult = iota
	CloseAccepted
	ClosePending
)

// CloseReason distinguishes an independent request from application exit.
type CloseReason uint8

const (
	CloseReasonForm CloseReason = iota
	CloseReasonApplication
)

var errClosing = errors.New("ui: form is closing")

type formClose struct {
	approved      bool
	onClose       func(*CloseRequest)
	request       *CloseRequest
	queryingClose bool
	closing       bool
	completions   int
}

type closeCoordinator struct {
	exit         *exitRequest
	closing      bool
	closeWork    []func()
	ordinaryNext bool
}

// CloseRequest is valid for one query. Make decisions on the UI thread.
// A decision made after destruction or an earlier final decision is ignored.
type CloseRequest struct {
	form     *Form
	reason   CloseReason
	result   CloseResult
	deferred bool
	done     []func(CloseResult, error)
}

func (q *CloseRequest) Reason() CloseReason { return q.reason }

// Defer keeps the request open after the query handler returns.
func (q *CloseRequest) Defer() {
	guardPreparationThread()
	if q.result == ClosePending {
		q.deferred = true
	}
}

// Accept approves closing. Other windows can still veto an application exit.
func (q *CloseRequest) Accept() { q.resolve(CloseAccepted) }

// Cancel rejects the pending request.
func (q *CloseRequest) Cancel() { q.resolve(CloseCancelled) }

func (q *CloseRequest) resolve(result CloseResult) {
	guardPreparationThread()
	f := q.form
	if q.result != ClosePending || f.Destroyed() || f.request != q {
		return
	}
	q.result = result
	if !f.queryingClose {
		if r, ok := f.runtime.(*application); ok && r.running {
			r.resolveClose(q)
		}
	}
}

// SetOnCloseRequest replaces the single close handler. Without an explicit
// decision or Defer the request is cancelled. nil allows closing.
func (f *Form) SetOnCloseRequest(fn func(*CloseRequest)) {
	f.guardAlive()
	guardPreparationThread()
	f.onClose = fn
}

// SetOnCloseQuery uses the same slot as SetOnCloseRequest.
func (f *Form) SetOnCloseQuery(fn func() bool) {
	if fn == nil {
		f.SetOnCloseRequest(nil)
		return
	}
	f.SetOnCloseRequest(func(q *CloseRequest) {
		if fn() {
			q.Accept()
		} else {
			q.Cancel()
		}
	})
}

// Close starts or joins a request. Run reports cleanup errors separately.
func (f *Form) Close() (CloseResult, error) { return f.close(nil) }

// CloseAsync reports the final decision after the current callback returns.
// Explicit destruction suppresses callbacks that have not started.
func (f *Form) CloseAsync(done func(CloseResult, error)) error {
	f.guardAlive()
	if done == nil {
		return errors.New("ui: CloseAsync requires a callback")
	}
	_, err := f.close(done)
	return err
}

func (f *Form) close(done func(CloseResult, error)) (CloseResult, error) {
	f.guardAlive()
	if !uithread.IsUI() {
		return CloseCancelled, errors.New("ui: Close requires the UI thread")
	}
	if f.queryingClose {
		return CloseCancelled, errors.New("ui: close query already running")
	}
	if f.closing {
		if done != nil {
			return CloseCancelled, errClosing
		}
		return CloseAccepted, nil
	}
	r, _, err := f.runningForm("Close")
	if err != nil {
		return CloseCancelled, err
	}
	q := f.request
	if f == r.form || (r.exit != nil && (q == nil || q.reason == CloseReasonApplication)) {
		return r.requestExit(f, done)
	}
	if q != nil {
		if done != nil {
			q.done = append(q.done, done)
		}
		return ClosePending, nil
	}
	q = &CloseRequest{form: f, reason: CloseReasonForm, result: ClosePending}
	if done != nil {
		q.done = append(q.done, done)
	}
	if err := r.query(q); err != nil {
		return CloseCancelled, err
	}
	return q.result, nil
}

func (r *application) query(q *CloseRequest) error {
	f := q.form
	f.request = q
	if fn := f.onClose; fn != nil {
		f.queryingClose = true
		p := backend.Capture(func() { r.call(func() { fn(q) }) })
		f.queryingClose = false
		if p != nil {
			r.failure(p)
			r.driver.Quit()
			return &panicDiagnostic{phase: "callback", panic: p}
		}
		if q.result == ClosePending && !q.deferred {
			q.result = CloseCancelled
		}
	} else {
		q.result = CloseAccepted
	}
	if f.Destroyed() || !r.running {
		return nil
	}
	if q.result != ClosePending {
		r.resolveClose(q)
	}
	return nil
}

func (r *application) resolveClose(q *CloseRequest) {
	f := q.form
	f.request = nil
	if q.reason == CloseReasonApplication {
		r.exit.waiting = nil
		if q.result == CloseCancelled {
			r.finishExit(CloseCancelled)
			return
		}
		r.setApproval(f, true)
		r.advanceExit()
		return
	}
	r.queueResults(f, q.result, q.done)
	if q.result == CloseCancelled && r.exit != nil {
		r.finishExit(CloseCancelled)
	}
	if q.result == CloseAccepted {
		f.closing = true
		for _, c := range formParticipants(f) {
			c.cancelTextNotification()
			r.cancelResize(c)
		}
		if f.completions == 0 {
			f.Destroy()
		}
	}
}

func (r *application) queueResults(f *Form, result CloseResult, callbacks []func(CloseResult, error)) {
	for _, done := range callbacks {
		f.completions++
		r.closeWork = append(r.closeWork, func() {
			if !f.Destroyed() {
				r.call(func() { done(result, nil) })
			}
			f.completions--
			if f.closing && !r.closing && f.completions == 0 && !f.Destroyed() {
				f.Destroy()
			}
		})
	}
}

func (r *application) beginClosing() {
	r.closing = true
	r.queue.Stop()
	postQueue.CompareAndSwap(r.queue, nil)
	r.notifications = nil
	for _, c := range r.participants {
		if c.form != nil {
			c.form.closing = true
		}
		c.cancelTextNotification()
		r.cancelResize(c)
	}
	if len(r.closeWork) == 0 {
		r.stop()
		r.driver.Quit()
	}
}

func (r *application) finishClosures() {
	r.cleanupPending()
	deadline := time.Now().Add(turnDuration)
	for range min(len(r.closeWork), turnLimit) {
		fn := r.closeWork[0]
		r.closeWork[0] = nil
		r.closeWork = r.closeWork[1:]
		fn()
		if !r.running {
			return
		}
		r.cleanupPending()
		if !r.running || time.Now().After(deadline) {
			break
		}
	}
	if r.closing && len(r.closeWork) == 0 {
		r.stop()
		r.driver.Quit()
	}
}
