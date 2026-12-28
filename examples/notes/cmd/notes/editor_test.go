package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/notes/internal/collection"
	"example.com/notes/internal/forms"
	"github.com/NetMoose/Golphi/ui"
)

func sampleEditor(t *testing.T) *editor {
	t.Helper()
	n, err := collection.Load("../../sample.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "copy.json")
	if err = n.Save(path); err != nil {
		t.Fatal(err)
	}
	f, err := forms.NewMainForm()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Destroy)
	e, err := newEditor(f, path)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Before Run we can drive the same handlers without a display.
func TestHiddenEditsAndSwitch(t *testing.T) {
	e := sampleEditor(t)
	f := e.form
	pick := func(i int) {
		t.Helper()
		if err := f.List.SetSelectedIndex(i); err != nil {
			t.Fatal(err)
		}
		e.selectNote()
	}
	pick(3)
	e.syncFields()
	if e.dirty || e.activeID != "west" {
		t.Fatal("selection changed the document")
	}
	for _, tc := range []struct {
		query        string
		index, count int
	}{
		{"МАЯК", 1, 2}, {"sunset", 0, 1}, {"coffee", -1, 1}, {"none!", -1, 0},
	} {
		f.Search.SetText(tc.query)
		e.refresh()
		if f.List.SelectedIndex() != tc.index || len(f.List.Items()) != tc.count || e.activeID != "west" || !strings.Contains(f.Body.Text(), "sunset") {
			t.Fatal(tc)
		}
	}
	f.Body.SetText("Море")
	e.syncFields()
	if !e.dirty || !strings.Contains(f.Status.Text(), "Скрыта") {
		t.Fatal(f.Status.Text())
	}
	f.Search.SetText("")
	e.refresh()
	if f.List.SelectedIndex() != 3 {
		t.Fatal("selection lost")
	}
	f.TitleEdit.SetText("Новый заголовок")
	pick(1)
	if e.activeID != "east" || !strings.Contains(f.Body.Text(), "sunrise") {
		t.Fatal("loaded wrong duplicate")
	}
	pick(3)
	if f.TitleEdit.Text() != "Новый заголовок" || f.Body.Text() != "Море" {
		t.Fatal("edits lost")
	}
}

func TestOpenProtectsChanges(t *testing.T) {
	e := sampleEditor(t)
	original := e.path
	other := filepath.Join(t.TempDir(), "other.json")
	if err := os.WriteFile(other, []byte("["), 0600); err != nil {
		t.Fatal(err)
	}
	var dialog func(ui.DialogResult, error)
	var chooser func(string, error)
	e.confirm = func(done func(ui.DialogResult, error)) error {
		if dialog != nil {
			t.Fatal("duplicate prompt")
		}
		dialog = done
		return nil
	}
	e.chooseOpen = func(done func(string, error)) error { chooser = done; return nil }
	answer := func(r ui.DialogResult) {
		t.Helper()
		if dialog == nil {
			t.Fatal("missing confirmation")
		}
		done := dialog
		dialog = nil
		done(r, nil)
	}
	e.form.Body.SetText("draft")
	e.open()
	e.open()
	answer(ui.DialogDiscard)
	chooser(other, nil)
	if e.busy || !e.dirty || e.path != original || !strings.Contains(e.form.Status.Text(), "Ошибка") {
		t.Fatal("bad file replaced document")
	}
	if err := (collection.Notes{{ID: "other", Title: "Next"}}).Save(other); err != nil {
		t.Fatal(err)
	}
	e.open()
	answer(ui.DialogDiscard)
	e.form.Body.SetText("newer")
	chooser(other, nil)
	answer(ui.DialogCancel)
	if e.busy || e.notes[0].Text != "newer" || !e.dirty {
		t.Fatal("lost late edit")
	}
	e.open()
	answer(ui.DialogDiscard)
	chooser(other, nil)
	n, err := collection.Load(original)
	if err != nil || n[0].Text == "newer" || n[0].Text == "draft" || e.activeID != "other" || e.dirty || e.busy {
		t.Fatal("discard wrote the old file or failed to load the next one")
	}
	e.syncFields()
	if e.dirty {
		t.Fatal("late notification marked loaded data dirty")
	}
}
