package ui

import "github.com/NetMoose/Golphi/internal/backend"

type exitSubscription struct {
	form *Form
	done func(CloseResult, error)
}

type exitRequest struct {
	result      CloseResult
	subscribers []exitSubscription
	waiting     *CloseRequest
	advancing   bool
	resuming    bool
	err         error
}

func (r *application) requestExit(f *Form, done func(CloseResult, error)) (CloseResult, error) {
	x := r.exit
	start := x == nil
	if start {
		x = &exitRequest{result: ClosePending}
		r.exit = x
	}
	if done != nil {
		x.subscribers = append(x.subscribers, exitSubscription{f, done})
	}
	if start {
		r.advanceExit()
	}
	return x.result, x.err
}

// participants is in publication order. A first Show is forbidden during
// approval. Rescan after each query because user code can destroy any window.
func (r *application) advanceExit() {
	x := r.exit
	if x == nil || x.advancing {
		return
	}
	x.advancing = true
	defer func() { x.advancing = false }()
	for r.running && r.exit == x && x.waiting == nil && !x.resuming {
		var next *Form
		for _, c := range r.participants {
			f := c.form
			if f == nil || f.Destroyed() {
				continue
			}
			// Earlier independent requests keep their own decision and callbacks.
			if f.closing || f.request != nil {
				return
			}
			if !f.approved && next == nil {
				next = f
			}
		}
		if next == nil {
			r.finishExit(CloseAccepted)
			return
		}
		x.waiting = &CloseRequest{form: next, reason: CloseReasonApplication, result: ClosePending}
		if err := r.query(x.waiting); err != nil {
			x.result, x.err = CloseCancelled, err
			return
		}
	}
}

func (r *application) setApproval(f *Form, approved bool) {
	f.approved = approved
	if d, ok := r.driver.(backend.WindowInput); ok {
		if err := d.SetInputEnabled(r.formPeer(f), !approved); err != nil {
			r.exit.result, r.exit.err = CloseCancelled, err
			r.failures = append(r.failures, err)
			r.failure(nil)
			r.driver.Quit()
		}
	}
}

func (r *application) finishExit(result CloseResult) {
	x := r.exit
	if result == CloseCancelled {
		for _, c := range r.participants {
			if f := c.form; f != nil && !f.Destroyed() && f.approved {
				r.setApproval(f, false)
				if !r.running {
					return
				}
			}
		}
	}
	r.exit = nil
	x.result = result
	for _, s := range x.subscribers {
		if !s.form.Destroyed() {
			r.queueResults(s.form, result, []func(CloseResult, error){s.done})
		}
	}
	if result == CloseAccepted {
		r.beginClosing()
	}
}

// Never enter the next query from inside Destroy or depend on a cancelled
// completion to make progress. A stale continuation cannot advance a new exit.
func (r *application) forgetForm(f *Form) {
	q := f.request
	f.request = nil
	x := r.exit
	if x == nil {
		return
	}
	if q != nil && q.result == CloseCancelled {
		r.finishExit(CloseCancelled)
		return
	}
	if x.waiting != nil && x.waiting.form == f {
		x.waiting = nil
	}
	if !x.resuming {
		x.resuming = true
		r.closeWork = append(r.closeWork, func() {
			if r.exit == x {
				x.resuming = false
				r.advanceExit()
			}
		})
	}
}
