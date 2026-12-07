package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/ui"
)

func TestProjectEditorSwitchesDraftsAndPreservesOpenState(t *testing.T) {
	e, root := newTestProject(t)
	e.doc.Title = "Main draft"
	if err := e.createProjectForm("settings", "SettingsForm"); err != nil {
		t.Fatal(err)
	}
	e.doc.Title = "Settings draft"
	e.selectProjectForm(0)
	if got := e.doc.Title; got != "Main draft" {
		t.Fatalf("main form title = %q", got)
	}
	if err := e.renameProjectForm("HomeForm"); err != nil {
		t.Fatal(err)
	}
	if err := e.load(filepath.Join(root, "other", "app.golphi.json")); err == nil {
		t.Fatal("opened missing project")
	}
	if e.doc.Title != "Main draft" || e.project.manifest.MainForm != "HomeForm" {
		t.Fatal("failed Open or rename lost the active draft")
	}
	if err := e.saveProject(); err != nil {
		t.Fatal(err)
	}
	if err := e.load(filepath.Join(root, "app.golphi.json")); err != nil {
		t.Fatal(err)
	}
	e.selectProjectForm(1)
	if e.doc.Title != "Settings draft" || e.project.manifest.Forms[0].GoName != "HomeForm" {
		t.Fatal("save lost the inactive draft or the renamed main form")
	}
}

func TestProjectEditorImportCollisionAndExclusion(t *testing.T) {
	e, root := newTestProject(t)
	external := filepath.Join(t.TempDir(), "main.json")
	if err := writeForm(external, newDocument()); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(external)
	if err != nil {
		t.Fatal(err)
	}
	inPlace := filepath.Join(root, "internal", "src_forms", "existing.form.json")
	if err := writeForm(inPlace, newDocument()); err != nil {
		t.Fatal(err)
	}
	if err := e.importProjectForm(inPlace, ""); err != nil {
		t.Fatal(err)
	}
	if e.savedPath != inPlace {
		t.Fatalf("in-place import selected %q", e.savedPath)
	}
	if err := e.importProjectForm(external, ""); err == nil {
		t.Fatal("import overwrote main.form.json")
	} else {
		var conflict *importConflict
		if !errors.As(err, &conflict) {
			t.Fatalf("expected a filename collision, got %v", err)
		}
	}
	if err := e.importProjectForm(external, "settings"); err != nil {
		t.Fatal(err)
	}
	copied := e.savedPath
	if filepath.Base(copied) != "settings.form.json" {
		t.Fatalf("copied form file = %q", copied)
	}
	for _, path := range []string{external, copied} {
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
			t.Fatalf("form %q differs from original: %s (%v)", path, got, err)
		}
	}
	e.selectProjectForm(0)
	if err := e.excludeProjectForm(discardEdits); err == nil {
		t.Fatal("excluded the designated main form")
	}
	e.selectProjectForm(2)
	e.doc.Title = "Settings draft"
	if err := e.excludeProjectForm(cancelEdits); err != nil || len(e.project.manifest.Forms) != 3 || e.doc.Title != "Settings draft" {
		t.Fatalf("cancel changed membership or draft: %v", err)
	}
	if err := os.Remove(copied); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(copied, 0755); err != nil {
		t.Fatal(err)
	}
	if err := e.excludeProjectForm(saveEdits); err == nil || len(e.project.manifest.Forms) != 3 || e.doc.Title != "Settings draft" {
		t.Fatalf("failed save changed membership or draft: %v", err)
	}
	if err := os.Remove(copied); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.excludeProjectForm(discardEdits); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(copied); err != nil || !bytes.Equal(got, original) || len(e.project.manifest.Forms) != 2 {
		t.Fatalf("discard did not retain the old JSON: %q, %v", got, err)
	}
	e.selectProjectForm(1)
	e.doc.Title = "Persist upon exclusion"
	if err := e.excludeProjectForm(saveEdits); err != nil {
		t.Fatal(err)
	}
	if got, err := readForm(inPlace); err != nil || got.Title != "Persist upon exclusion" || len(e.project.manifest.Forms) != 1 {
		t.Fatalf("save did not persist the excluded draft: %+v, %v", got, err)
	}
}

func TestProjectEditorImportDetectsUnlistedCaseFoldedFilename(t *testing.T) {
	e, root := newTestProject(t)
	existing := filepath.Join(root, "internal", "src_forms", "Settings.form.json")
	existingDoc := newDocument()
	existingDoc.Title = "Existing source"
	if err := writeForm(existing, existingDoc); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "settings.json")
	if err := writeForm(external, newDocument()); err != nil {
		t.Fatal(err)
	}
	var conflict *importConflict
	if err := e.importProjectForm(external, ""); !errors.As(err, &conflict) {
		t.Fatalf("expected a filename collision with the unlisted source, got %v", err)
	}
	if len(e.project.manifest.Forms) != 1 {
		t.Fatal("the conflicting copy changed the project manifest")
	}
	if err := e.importProjectForm(external, "preferences"); err != nil {
		t.Fatal(err)
	}
	if got, err := readForm(existing); err != nil || got.Title != "Existing source" {
		t.Fatalf("the existing source was modified: %+v, %v", got, err)
	}
}

func TestStandaloneProjectSourceRedirectsBeforeGeneration(t *testing.T) {
	e, root := newTestProject(t)
	source := e.savedPath
	if err := e.load(source); err != nil {
		t.Fatal(err)
	}
	e.doc.Title = "Still editable"
	if _, err := e.scaffoldPath(source); err == nil || !strings.Contains(err.Error(), "app.golphi.json") {
		t.Fatalf("expected project redirect before save check, got %v", err)
	}
	if err := e.save(source); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "internal", "src_forms", "main.go")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("standalone generation wrote a Go file: %v", err)
	}
}

func newTestProject(t *testing.T) (*editor, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/demo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	e := &editor{doc: newDocument()}
	if err := e.createProject(root, "demo"); err != nil {
		t.Fatal(err)
	}
	return e, root
}

func TestProjectEditorGenerationSavesAllDraftsAndStopsOnCancelOrError(t *testing.T) {
	e, root := newTestProject(t)
	if _, err := e.generateProject(true, saveEdits); err != nil {
		t.Fatal(err)
	}
	mainBinding := filepath.Join(root, "internal", "forms", "main_form_gen.go")
	initial, err := os.ReadFile(mainBinding)
	if err != nil {
		t.Fatal(err)
	}
	e.doc.Title = "Main draft"
	if err := e.createProjectForm("settings", "SettingsForm"); err != nil {
		t.Fatal(err)
	}
	e.doc.Title = "Settings draft"
	e.makeProjectFormMain()
	path := e.savedPath
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	settingsBinding := filepath.Join(root, "internal", "forms", "settings_form_gen.go")
	for _, createMain := range []bool{false, true} {
		if _, err := e.generateProject(createMain, cancelEdits); err != nil {
			t.Fatal(err)
		}
		if _, err := e.generateProject(createMain, saveEdits); err == nil {
			t.Fatal("generation continued after a form save failed")
		}
		if got, err := os.ReadFile(mainBinding); err != nil || !bytes.Equal(got, initial) {
			t.Fatalf("generation changed existing binding: %v", err)
		}
		if _, err := os.Stat(settingsBinding); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("generation wrote additional binding: %v", err)
		}
	}
	if err := writeForm(path, newDocument()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.generateProject(false, saveEdits); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(settingsBinding); err != nil {
		t.Fatal(err)
	}
	if err := e.load(filepath.Join(root, "app.golphi.json")); err != nil {
		t.Fatal(err)
	}
	if e.doc.Title != "Settings draft" || e.project.manifest.MainForm != "SettingsForm" {
		t.Fatal("generation did not save the manifest and active draft")
	}
	e.selectProjectForm(0)
	if e.doc.Title != "Main draft" {
		t.Fatal("generation did not save the inactive draft")
	}
}

func TestLongProjectErrorLeavesFullDetailsAccessible(t *testing.T) {
	w := window{editor: editor{doc: newDocument()}, form: ui.NewForm()}
	defer w.form.Destroy()
	w.build(w.form)
	message := "read project " + strings.Repeat("/long-project-root", 10) + "/app.golphi.json: forms[1].path: no such file"
	w.report(errors.New(message), "")
	if w.fullError != message || w.errorDetails.Parent() != w.form {
		t.Fatal("the complete diagnostic is not available from the editor")
	}
	w.report(nil, "Проект открыт.")
	if w.fullError != "" || w.errorDetails.Parent() != nil {
		t.Fatal("a successful action retained the preceding error")
	}
}

func TestProjectEditorRefusesToOverwriteAnotherSession(t *testing.T) {
	t.Run("manifest and bindings", func(t *testing.T) {
		stale, root := newTestProject(t)
		manifestPath := filepath.Join(root, "app.golphi.json")
		if _, err := stale.generateProject(true, saveEdits); err != nil {
			t.Fatal(err)
		}
		var current editor
		if err := current.load(manifestPath); err != nil {
			t.Fatal(err)
		}
		if err := current.renameProjectForm("SavedForm"); err != nil {
			t.Fatal(err)
		}
		if _, err := current.generateProject(false, saveEdits); err != nil {
			t.Fatal(err)
		}
		if _, err := stale.generateProject(false, saveEdits); err == nil {
			t.Fatal("stale generation ran against a changed manifest")
		}
		if err := stale.renameProjectForm("StaleForm"); err != nil {
			t.Fatal(err)
		}
		if err := stale.saveProject(); err == nil {
			t.Fatal("stale manifest overwrote a newer revision")
		}
		if err := current.load(manifestPath); err != nil || current.project.manifest.MainForm != "SavedForm" {
			t.Fatalf("newer manifest was not retained: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, "internal", "forms", "saved_form_gen.go")); err != nil {
			t.Fatal("stale editor removed newer bindings:", err)
		}
	})

	t.Run("source and exclusion", func(t *testing.T) {
		stale, root := newTestProject(t)
		if err := stale.createProjectForm("settings", "SettingsForm"); err != nil {
			t.Fatal(err)
		}
		if err := stale.saveProject(); err != nil {
			t.Fatal(err)
		}
		var current editor
		if err := current.load(filepath.Join(root, "app.golphi.json")); err != nil {
			t.Fatal(err)
		}
		current.selectProjectForm(1)
		current.doc.Title = "Saved by the other editor"
		if err := current.saveProject(); err != nil {
			t.Fatal(err)
		}
		stale.doc.Title = "Stale draft"
		if err := stale.saveProject(); err == nil {
			t.Fatal("the stale draft overwrote the current source")
		}
		if err := stale.excludeProjectForm(saveEdits); err == nil {
			t.Fatal("exclusion overwrote the current source")
		}
		if stale.doc.Title != "Stale draft" || len(stale.project.manifest.Forms) != 2 {
			t.Fatal("failure lost the draft or its membership")
		}
		if got, err := readForm(stale.savedPath); err != nil || got.Title != "Saved by the other editor" {
			t.Fatalf("newer source was not retained: %+v, %v", got, err)
		}
	})
}
