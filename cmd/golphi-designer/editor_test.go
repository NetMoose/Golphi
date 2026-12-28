package main

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

func TestCanvasDragUsesParentCoordinatesAndClipping(t *testing.T) {
	e := editor{doc: newDocument()}
	e.doc.Controls = []forms.Control{
		{ID: "panel1", Kind: "Panel", X: 20, Y: 40, Width: 140, Height: 120},
		{ID: "edit1", Kind: "Edit", Parent: "panel1", X: 10, Y: 15, Width: 90, Height: 32},
		{ID: "label1", Kind: "Label", Parent: "panel1", X: 130, Y: 100, Width: 80, Height: 30},
	}
	e.scene(720, 550)
	p := e.view.toScreen(image.Pt(50, 70))
	e.startDrag(p)
	e.endDrag(p.Add(image.Pt(20, 10)))
	if c := e.doc.Controls[1]; e.selected != c.ID || c.X != 30 || c.Y != 25 || c.Parent != "panel1" {
		t.Fatalf("moved child has %+v, selection %q", c, e.selected)
	}

	e.scene(720, 550)
	corner := e.view.toScreen(image.Pt(20+30+90-4, 40+25+32-4))
	e.startDrag(corner)
	e.endDrag(corner.Add(image.Pt(10, 8)))
	if c := e.doc.Controls[1]; c.Width != 100 || c.Height != 40 || c.X != 30 || c.Y != 25 || c.ID != "edit1" {
		t.Fatalf("resize changed wrong properties: %+v", c)
	}

	e.startDrag(e.view.toScreen(image.Pt(180, 145)))
	if e.selected != "" {
		t.Fatalf("picked the clipped portion of %q", e.selected)
	}
}

func TestDeletePanelRemovesChildren(t *testing.T) {
	e := editor{doc: newDocument(), selected: "panel"}
	e.doc.Controls = []forms.Control{
		{ID: "panel", Kind: "Panel"},
		{ID: "child", Kind: "Panel", Parent: "panel"},
		{ID: "grandchild", Kind: "Edit", Parent: "child"},
		{ID: "sibling", Kind: "Label"},
	}
	e.removeSelected()
	if len(e.doc.Controls) != 1 || e.doc.Controls[0].ID != "sibling" || e.selected != "" {
		t.Fatalf("remaining controls: %+v, selection %q", e.doc.Controls, e.selected)
	}
}

func TestLoadFailureKeepsCurrentFormAndSaveKeepsGoSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.form.json")
	e := editor{doc: newDocument(), selected: "keep"}
	e.doc.Controls = []forms.Control{{ID: "keep", Kind: "Button", Text: "Запуск", X: 10, Y: 20, Width: 100, Height: 35}}
	if err := writeForm(path, e.doc); err != nil {
		t.Fatal(err)
	}
	initial, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	invalid := e.doc.Controls[0]
	invalid.Width = 0
	e.doc.Controls[0] = invalid
	if err := writeForm(path, e.doc); err == nil {
		t.Fatal("invalid form overwrote the document")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(initial) {
		t.Fatalf("previous form was lost: %q, %v", got, err)
	}

	source := filepath.Join(dir, "main.go")
	if err := os.WriteFile(source, []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeForm(source, newDocument()); err == nil {
		t.Fatal("Go source was accepted as a form destination")
	}
	if got, err := os.ReadFile(source); string(got) != "package main\n" || err != nil {
		t.Fatalf("Go source was altered: %q, %v", got, err)
	}

	cycle := `{"version":1,"title":"Cycle","width":400,"height":300,"controls":[{"id":"a","kind":"Panel","parent":"b","x":0,"y":0,"width":200,"height":100},{"id":"b","kind":"Panel","parent":"a","x":0,"y":0,"width":100,"height":60}]}`
	bad := filepath.Join(dir, "broken.form.json")
	if err := os.WriteFile(bad, []byte(cycle), 0600); err != nil {
		t.Fatal(err)
	}
	before := e.doc
	if err := e.load(bad); err == nil || !strings.Contains(err.Error(), "parent") {
		t.Fatalf("expected parent error, got %v", err)
	}
	if e.doc != before || e.selected != "keep" {
		t.Fatal("failed Open replaced form or selection")
	}
	if err := e.load(path); err != nil {
		t.Fatal(err)
	}
	if e.doc.Controls[0].Width != 100 || e.doc.Controls[0].Text != "Запуск" || e.selected != "" {
		t.Fatalf("opened form: %+v, selection %q", e.doc.Controls, e.selected)
	}
}

func TestInspectorNavigationReachesClippedControls(t *testing.T) {
	e := editor{doc: newDocument()}
	e.doc.Controls = []forms.Control{
		{ID: "visible", Kind: "Label", Width: 120, Height: 32},
		{ID: "outside", Kind: "Edit", X: e.doc.Width + 10, Width: 120, Height: 32},
	}
	if boxes := e.scene(720, 550); len(boxes) != 2 || boxes[1].id != "visible" {
		t.Fatalf("clipped control unexpectedly visible: %+v", boxes)
	}
	for i, step := range []struct {
		delta int
		want  string
	}{{1, "visible"}, {1, "outside"}, {1, ""}, {-1, "outside"}, {-1, "visible"}, {-1, ""}} {
		e.selectRelative(step.delta)
		if e.selected != step.want {
			t.Fatalf("step %d: selected %q, want %q", i, e.selected, step.want)
		}
	}
}

func TestAddDialogsSelectedFromPanel(t *testing.T) {
	e := editor{doc: newDocument()}
	e.add("Panel")
	panel := e.selected
	for _, kind := range []string{"OpenDialog", "SaveDialog", "MessageDialog"} {
		e.selected = panel
		e.add(kind)
		c := e.doc.Controls[len(e.doc.Controls)-1]
		if c.ID != e.selected || c.Kind != kind || c.GoName == "" {
			t.Fatalf("new dialog: %+v, selected %q", c, e.selected)
		}
		if c.Parent != "" || c.X != 0 || c.Y != 0 || c.Width != 0 || c.Height != 0 {
			t.Fatalf("dialog has visual properties: %+v", c)
		}
	}
	if boxes := e.scene(720, 550); len(boxes) != 2 || boxes[1].id != panel {
		t.Fatalf("dialogs appeared on canvas: %+v", boxes)
	}
}

func TestFileDialogInspectorAndStrip(t *testing.T) {
	w := window{editor: editor{doc: newDocument()}, form: ui.NewForm()}
	defer w.form.Destroy()
	w.build(w.form)
	w.add("Panel")
	w.add("OpenDialog")
	openID := w.selected
	w.add("SaveDialog")
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	if got := w.dialogs.Items(); !slices.Equal(got, []string{"OpenDialog1 (OpenDialog)", "SaveDialog1 (SaveDialog)"}) || w.dialogs.SelectedIndex() != 1 {
		t.Fatalf("strip items %v, selection %d", got, w.dialogs.SelectedIndex())
	}

	w.selectRelative(-1)
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	if w.id.Text() != openID || w.dialogs.SelectedIndex() != 0 || w.parent.Parent() != nil || w.geometry.Parent() != nil {
		t.Fatal("dialog selection did not match the strip and nonvisual properties")
	}
	w.parent.SetText(w.doc.Controls[0].ID)
	w.geometry.SetText("ignored")
	w.goName.SetText("ImportFile")
	w.caption.SetText("Открыть текст")
	w.multiline.SetText("*.txt\n*.md")
	if err := w.applyInspector(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "dialogs.form.json")
	if err := w.save(path); err != nil {
		t.Fatal(err)
	}
	if err := w.load(path); err != nil {
		t.Fatal(err)
	}
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	c := w.doc.Controls[1]
	if c.ID != openID || c.GoName != "ImportFile" || c.Text != "Открыть текст" ||
		!slices.Equal(c.Patterns, []string{"*.txt", "*.md"}) || c.Parent != "" || c.Width != 0 {
		t.Fatalf("reopened dialog: %+v", c)
	}
	if w.dialogs.Items()[0] != "ImportFile (OpenDialog)" || w.dialogs.SelectedIndex() != -1 ||
		w.geometry.Parent() != w.form || w.multiline.Parent() != nil {
		t.Fatal("opening the form did not refresh the strip and form inspector")
	}
}

func TestScaffoldNeedsCurrentSavedDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.form.json")
	e := editor{doc: newDocument()}
	e.add("Edit")
	if c := e.doc.Controls[0]; c.GoName != "Edit1" {
		t.Fatalf("new control has Go name %q", c.GoName)
	}
	if _, err := e.scaffoldPath(path); err == nil {
		t.Fatal("allowed generation before saving")
	}
	if err := e.save(path); err != nil {
		t.Fatal(err)
	}
	alias := dir + "/./hello.form.json"
	if got, err := e.scaffoldPath(alias); err != nil || got != path {
		t.Fatalf("saved path alias = %q, %v", got, err)
	}
	if _, err := e.scaffoldPath(filepath.Join(dir, "other.form.json")); err == nil {
		t.Fatal("allowed generation at a different path")
	}
	e.doc.Controls[0].Y++
	if _, err := e.scaffoldPath(path); err == nil {
		t.Fatal("allowed generation with unsaved geometry")
	}
	e.doc.Controls[0].Y--
	external := *e.doc
	external.Title = "Changed outside the editor"
	if err := writeForm(path, &external); err != nil {
		t.Fatal(err)
	}
	if _, err := e.scaffoldPath(path); err == nil {
		t.Fatal("allowed generation after external modification")
	}
}

func TestLegacyNamesNeedSavingBeforeScaffold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.form.json")
	d := newDocument()
	d.Controls = []forms.Control{
		{ID: "panel", Kind: "Panel", Width: 140, Height: 100},
		{ID: "input", Kind: "Edit", Parent: "panel", Width: 80, Height: 32},
	}
	if err := writeForm(path, d); err != nil {
		t.Fatal(err)
	}
	var e editor
	if err := e.load(path); err != nil {
		t.Fatal(err)
	}
	if c := e.doc.Controls[1]; c.GoName != "Edit1" || c.ID != "input" || c.Parent != "panel" {
		t.Fatalf("legacy control: %+v", c)
	}
	if _, err := e.scaffoldPath(path); err == nil {
		t.Fatal("allowed generation before saving the assigned names")
	}
	e.doc.Controls[1].GoName = "Name"
	if err := e.save(path); err != nil {
		t.Fatal(err)
	}
	if err := e.load(path); err != nil {
		t.Fatal(err)
	}
	if c := e.doc.Controls[1]; c.GoName != "Name" || c.ID != "input" || c.Parent != "panel" {
		t.Fatalf("reopened control: %+v", c)
	}
	if _, err := e.scaffoldPath(path); err != nil {
		t.Fatal(err)
	}
}

func TestScaffoldWaitsForInspectorChangesToBeAppliedAndSaved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.form.json")
	w := window{editor: editor{doc: newDocument()}, form: ui.NewForm()}
	defer w.form.Destroy()
	w.add("Edit")
	w.build(w.form)
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	if err := w.save(path); err != nil {
		t.Fatal(err)
	}

	w.goName.SetText("Customer")
	w.generateScaffold(true)
	if !strings.Contains(w.status.Text(), "примените свойства") {
		t.Fatalf("generation did not report unconfirmed inspector input: %q", w.status.Text())
	}
	for _, file := range []string{"main.go", "main_form_gen.go"} {
		if _, err := os.Stat(filepath.Join(dir, file)); !os.IsNotExist(err) {
			t.Fatalf("%s created before inspector edits were applied: %v", file, err)
		}
	}

	if err := w.applyInspector(); err != nil {
		t.Fatal(err)
	}
	w.generateScaffold(true)
	if !strings.Contains(w.status.Text(), "сначала сохраните форму") {
		t.Fatalf("generation did not report pending form save: %q", w.status.Text())
	}
	if err := w.save(path); err != nil {
		t.Fatal(err)
	}
	w.generateScaffold(true)
	bindings, err := os.ReadFile(filepath.Join(dir, "main_form_gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bindings), "f.Customer") {
		t.Fatalf("generated bindings do not include saved field: %s", bindings)
	}
}

func TestFormPathsExpandHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Run("save and reopen", func(t *testing.T) {
		path := "~/main.form.json"
		absolute := filepath.Join(dir, "main.form.json")
		e := editor{doc: newDocument()}
		e.add("Edit")
		if err := e.save(path); err != nil {
			t.Fatal(err)
		}
		var reopened editor
		if err := reopened.load(path); err != nil {
			t.Fatal(err)
		}
		got, err := reopened.scaffoldPath(path)
		if err != nil || got != absolute {
			t.Fatalf("path = %q, error = %v; want %q", got, err, absolute)
		}
	})
	t.Run("embedded tilde is literal", func(t *testing.T) {
		relative := filepath.Join("forms", "~draft.json")
		want, err := filepath.Abs(relative)
		if err != nil {
			t.Fatal(err)
		}
		got, err := absoluteFormPath(relative)
		if err != nil || got != want {
			t.Fatalf("path = %q, error = %v; want %q", got, err, want)
		}
	})
}

func TestMessageInspector(t *testing.T) {
	w := window{editor: editor{doc: newDocument()}, form: ui.NewForm()}
	defer w.form.Destroy()
	w.build(w.form)
	w.doc.Version = 1
	w.add("Panel")
	w.add("MessageDialog")
	id := w.selected
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	if w.doc.Version != 2 || w.dialogs.SelectedIndex() != 0 || w.parent.Parent() != nil || w.geometry.Parent() != nil || w.controlLayout.Parent() != nil {
		t.Fatal("visual dialog or wrong version")
	}
	w.caption.SetText("Файл")
	w.message.SetText("Сохранить?")
	w.multiline.SetText("Строка 1\nСтрока 2")
	w.goName.SetText("ConfirmSave")
	w.kind.SetSelectedIndex(int(ui.MessageQuestion))
	w.buttons.SetSelectedIndex(int(ui.SaveDiscardCancel))
	w.defaultButton.SetSelectedIndex(int(ui.DialogNo))
	if err := w.applyInspector(); err == nil {
		t.Fatal("invalid default accepted")
	}
	w.defaultButton.SetSelectedIndex(int(ui.DialogCancel))
	if err := w.applyInspector(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "main.form.json")
	if err := w.save(path); err != nil {
		t.Fatal(err)
	}
	if err := w.load(path); err != nil {
		t.Fatal(err)
	}
	w.selected = id
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	if w.id.Text() != id || w.goName.Text() != "ConfirmSave" || w.caption.Text() != "Файл" || w.message.Text() != "Сохранить?" || w.multiline.Text() != "Строка 1\nСтрока 2" || w.kind.SelectedIndex() != int(ui.MessageQuestion) || w.buttons.SelectedIndex() != int(ui.SaveDiscardCancel) || w.defaultButton.SelectedIndex() != int(ui.DialogCancel) {
		t.Fatal("inspector did not restore message")
	}
	w.removeSelected()
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	if len(w.dialogs.Items()) != 0 || w.choices.Parent() != nil || len(w.doc.Controls) != 1 {
		t.Fatal("dialog was not removed")
	}
}
