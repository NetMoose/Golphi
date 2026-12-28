package main

import (
	"fmt"
	"os"
	"path/filepath"

	"example.com/notes/internal/collection"
	"example.com/notes/internal/forms"
	"github.com/NetMoose/Golphi/ui"
)

type editor struct {
	form           *forms.MainForm
	notes          collection.Notes
	path, activeID string
	visible        []string
	dirty          bool
	revision       uint64
	busy           bool

	// Only dialog launchers are substituted in the failure tests.
	confirm                func(func(ui.DialogResult, error)) error
	chooseOpen, chooseSave func(func(string, error)) error
}

func newEditor(f *forms.MainForm, path string) (*editor, error) {
	e := &editor{form: f, confirm: f.ConfirmSave.Show, chooseOpen: f.OpenFile.Show, chooseSave: f.SaveFile.Show}
	notes := collection.Notes{{ID: "1", Title: "Новая заметка"}}
	if path != "" {
		var err error
		notes, err = collection.Load(path)
		if err != nil {
			return nil, err
		}
	}
	if err := e.replace(notes, path); err != nil {
		return nil, err
	}
	f.Search.SetOnChange(e.refresh)
	f.List.SetOnChange(e.selectNote)
	f.TitleEdit.SetOnChange(e.syncFields)
	f.Body.SetOnChange(e.syncFields)
	f.OpenButton.SetOnClick(e.open)
	f.SaveButton.SetOnClick(e.save)
	f.SetOnCloseRequest(e.close)
	return e, nil
}

func (e *editor) replace(notes collection.Notes, path string) error {
	first := notes[0]
	ids, titles, index := notes.Filter("", first.ID)
	if err := e.form.List.SetItemsAndSelection(titles, index); err != nil {
		return err
	}
	e.notes, e.path, e.visible, e.dirty = notes, path, ids, false
	e.form.Search.SetText("")
	e.display(&e.notes[0])
	return nil
}

func (e *editor) display(n *collection.Note) {
	e.activeID = n.ID
	e.form.TitleEdit.SetText(n.Title)
	e.form.Body.SetText(n.Text)
	e.status()
}

// A programmatic SetText takes effect before its OnChange. Always read
// the fields before switching IDs or making a decision about the file.
func (e *editor) capture() bool {
	n := e.notes.Find(e.activeID)
	title, text := e.form.TitleEdit.Text(), e.form.Body.Text()
	if n.Title == title && n.Text == text {
		return false
	}
	n.Title, n.Text = title, text
	e.revision++
	e.dirty = true
	return true
}

func (e *editor) syncFields() {
	updateRows := e.form.TitleEdit.Text() != e.notes.Find(e.activeID).Title || e.form.Search.Text() != ""
	if !e.capture() {
		return
	}
	if updateRows {
		e.updateList()
	} else {
		e.status()
	}
}

func (e *editor) selectNote() {
	i := e.form.List.SelectedIndex()
	if i < 0 || i >= len(e.visible) {
		return
	}
	id := e.visible[i]
	changed := e.capture()
	e.display(e.notes.Find(id))
	if changed {
		e.updateList()
	}
}

func (e *editor) refresh() {
	e.capture()
	e.updateList()
}

func (e *editor) updateList() {
	ids, titles, index := e.notes.Filter(e.form.Search.Text(), e.activeID)
	if err := e.form.List.SetItemsAndSelection(titles, index); err != nil {
		e.report(err)
		return
	}
	e.visible = ids
	e.status()
}

func (e *editor) status() {
	title := "Заметки"
	if e.path != "" {
		title = filepath.Base(e.path) + " — " + title
	}
	if e.dirty {
		title = "* " + title
	}
	if e.form.Title() != title {
		e.form.SetTitle(title)
	}
	state := fmt.Sprintf("%d из %d", len(e.visible), len(e.notes))
	if e.form.List.SelectedIndex() < 0 {
		state += "   ·   Скрыта фильтром"
	}
	if e.dirty {
		state += "   ·   Изменено"
	}
	e.form.Status.SetText(state)
}

func (e *editor) report(err error) {
	fmt.Fprintln(os.Stderr, err)
	// A full filesystem path may not fit beside the buttons at minimum size.
	msg := []rune(err.Error())
	if len(msg) > 32 {
		msg = append([]rune("…"), msg[len(msg)-31:]...)
	}
	e.form.Status.SetText("Ошибка: " + string(msg))
}
