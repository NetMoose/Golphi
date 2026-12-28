package main

import (
	"example.com/notes/internal/collection"
	"github.com/NetMoose/Golphi/ui"
)

func (e *editor) close(q *ui.CloseRequest) {
	if e.busy {
		q.Cancel()
		return
	}
	e.syncFields()
	if !e.dirty {
		q.Accept()
		return
	}
	q.Defer()
	e.busy = true
	e.confirmChanges(func(ok bool) {
		e.busy = false
		if ok {
			q.Accept()
		} else {
			q.Cancel()
		}
	})
}

func (e *editor) save() {
	if e.busy {
		return
	}
	e.busy = true
	e.saveFile(func(bool) { e.busy = false })
}

func (e *editor) open() {
	if e.busy {
		return
	}
	e.busy = true
	e.confirmChanges(func(ok bool) {
		if !ok {
			e.busy = false
			return
		}
		approved := e.revision
		err := e.chooseOpen(func(path string, err error) {
			if err != nil || path == "" {
				e.busy = false
				if err != nil {
					e.report(err)
				}
				return
			}
			// A previous discard only applies to the revision the user saw.
			e.syncFields()
			load := func(ok bool) {
				e.busy = false
				if !ok {
					return
				}
				notes, err := collection.Load(path)
				if err == nil {
					err = e.replace(notes, path)
				}
				if err != nil {
					e.report(err)
				}
			}
			if e.revision != approved {
				e.confirmChanges(load)
			} else {
				load(true)
			}
		})
		if err != nil {
			e.busy = false
			e.report(err)
		}
	})
}

// The dialog contract delivers either an immediate launch error or one
// later result. A cancelled operation must also release a deferred Close.
func (e *editor) confirmChanges(done func(bool)) {
	e.syncFields()
	if !e.dirty {
		done(true)
		return
	}
	revision := e.revision
	err := e.confirm(func(answer ui.DialogResult, err error) {
		if err != nil {
			e.report(err)
			done(false)
			return
		}
		switch answer {
		case ui.DialogSave:
			e.saveFile(done)
		case ui.DialogDiscard:
			e.syncFields()
			if revision != e.revision {
				e.confirmChanges(done)
				return
			}
			done(true)
		default:
			done(false)
		}
	})
	if err != nil {
		e.report(err)
		done(false)
	}
}

func (e *editor) saveFile(done func(bool)) {
	write := func(path string, err error) {
		e.syncFields()
		if err == nil && path != "" {
			err = e.notes.Save(path)
			if err == nil {
				e.path, e.dirty = path, false
				e.status()
				done(true)
				return
			}
		}
		if err != nil {
			e.report(err)
		}
		done(false)
	}
	if e.path != "" {
		write(e.path, nil)
		return
	}
	if err := e.chooseSave(write); err != nil {
		write("", err)
	}
}
