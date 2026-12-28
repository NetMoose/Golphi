//go:build linux && amd64

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/notes/internal/collection"
	"example.com/notes/internal/forms"
	"github.com/NetMoose/Golphi/ui"
)

func TestNativeEditor(t *testing.T) {
	if os.Getenv("GOLPHI_NATIVE_NOTES") != "1" {
		t.Skip("set GOLPHI_NATIVE_NOTES=1 with GTK4 and xvfb-run installed")
	}
	for _, scenario := range []string{
		"save", "open-cancel", "open-edit-during-chooser",
		"confirm-launch", "confirm-result", "confirm-cancel",
		"path-launch", "path-result", "path-cancel", "write-error",
	} {
		t.Run(scenario, func(t *testing.T) {
			cmd := exec.Command("xvfb-run", "-a", os.Args[0])
			cmd.Env = append(os.Environ(), "GDK_BACKEND=x11", "G_DEBUG=fatal-criticals",
				"GOLPHI_NOTES_TEST_CASE="+scenario, "GOLPHI_NOTES_TEST_DIR="+t.TempDir())
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}

// Run the form on the child's initial thread. A stuck deferred close must
// terminate the child so xvfb-run can clean up its display.
func TestMain(m *testing.M) {
	scenario := os.Getenv("GOLPHI_NOTES_TEST_CASE")
	if scenario == "" {
		os.Exit(m.Run())
	}
	time.AfterFunc(15*time.Second, func() { panic("timeout: " + scenario) })
	f, err := forms.NewMainForm()
	must(err)
	e, err := newEditor(f, "")
	must(err)
	path := filepath.Join(os.Getenv("GOLPHI_NOTES_TEST_DIR"), "notes.json")
	finished := false
	go func() {
		start := func() {
			switch scenario {
			case "save":
				checkImmediateSave(e, path, &finished)
			case "open-cancel", "open-edit-during-chooser":
				checkImmediateOpen(e, path, scenario, &finished)
			default:
				checkCloseRetry(e, path, scenario, &finished)
			}
		}
		for {
			err := ui.Post(start)
			if err != ui.ErrNotRunning {
				must(err)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	must(f.Run())
	check(finished, "form closed before final checks")
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func check(ok bool, message string) {
	if !ok {
		panic(message)
	}
}

func checkImmediateSave(e *editor, path string, finished *bool) {
	e.path = path
	e.form.Body.SetOnChange(func() {
		e.syncFields()
		check(!e.dirty && !e.busy, "late change marked saved file dirty")
		check(e.form.List.Items()[0] == "new title", "stale list after save")
		*finished = true
		_, err := e.form.Close()
		must(err)
	})
	e.form.TitleEdit.SetText("new title")
	e.form.Body.SetText("new text")
	check(!e.dirty, "OnChange ran inline")
	e.save()
	notes, err := collection.Load(path)
	must(err)
	check(notes[0].Text == "new text" && notes[0].Title == "new title", "saved stale fields")
	check(e.form.List.Items()[0] == "new title", "save left stale list")
}

func checkImmediateOpen(e *editor, path, scenario string, finished *bool) {
	must(collection.Notes{{ID: "other", Title: "Other"}}.Save(path))
	editDuringChooser := scenario == "open-edit-during-chooser"
	want := "edited"
	prompts := 0
	e.chooseOpen = func(done func(string, error)) error {
		check(editDuringChooser && prompts == 1, "unexpected file chooser")
		return ui.Post(func() {
			want = "edited again"
			e.form.TitleEdit.SetText(want)
			done(path, nil)
		})
	}
	e.confirm = func(done func(ui.DialogResult, error)) error {
		prompts++
		check(e.notes[0].Title == want && e.dirty, "confirmation saw stale title")
		return ui.Post(func() {
			if editDuringChooser && prompts == 1 {
				done(ui.DialogDiscard, nil)
				return
			}
			done(ui.DialogCancel, nil)
			check(!e.busy && e.dirty && e.path == "" && e.activeID == "1" &&
				e.form.TitleEdit.Text() == want && e.notes[0].Title == want, "open lost edits")
			*finished = true
			e.form.SetOnCloseRequest(nil)
			_, err := e.form.Close()
			must(err)
		})
	}
	e.form.TitleEdit.SetText(want)
	check(!e.dirty, "OnChange ran inline")
	e.open()
	check(prompts == 1, "open skipped confirmation")
}

func checkCloseRetry(e *editor, path, scenario string, finished *bool) {
	failure := errors.New("dialog failed")
	prompts, completions := 0, 0
	e.confirm = func(done func(ui.DialogResult, error)) error {
		prompts++
		check(e.dirty && e.notes[0].Text == "pending", "confirmation missed edit")
		switch scenario {
		case "confirm-launch":
			return failure
		case "confirm-result":
			return ui.Post(func() { done(ui.DialogDiscard, failure) })
		case "confirm-cancel":
			return ui.Post(func() { done(ui.DialogCancel, nil) })
		default:
			return ui.Post(func() { done(ui.DialogSave, nil) })
		}
	}
	e.chooseSave = func(done func(string, error)) error {
		switch scenario {
		case "path-launch":
			return failure
		case "path-result":
			return ui.Post(func() { done(path, failure) })
		case "path-cancel":
			return ui.Post(func() { done("", nil) })
		case "write-error":
			return ui.Post(func() { done(filepath.Join(path, "missing.json"), nil) })
		default:
			panic("unexpected save chooser")
		}
	}
	e.form.Body.SetText("pending")
	check(!e.dirty, "OnChange ran inline")
	must(e.form.CloseAsync(func(result ui.CloseResult, err error) {
		must(err)
		completions++
		check(completions == 1 && prompts == 1 && result == ui.CloseCancelled, "expected one cancellation")
		check(!e.busy && e.path == "" && e.dirty && e.notes[0].Text == "pending" &&
			e.form.Body.Text() == "pending", "failed close lost edits or stayed busy")
		if !strings.HasSuffix(scenario, "-cancel") {
			check(strings.Contains(e.form.Status.Text(), "Ошибка"), "missing error status")
		}
		e.confirm = func(done func(ui.DialogResult, error)) error {
			prompts++
			return ui.Post(func() { done(ui.DialogDiscard, nil) })
		}
		must(e.form.CloseAsync(func(result ui.CloseResult, err error) {
			must(err)
			check(!*finished && prompts == 2 && result == ui.CloseAccepted, "retry failed")
			*finished = true
		}))
	}))
	check(prompts == 1, "close skipped confirmation")
}
