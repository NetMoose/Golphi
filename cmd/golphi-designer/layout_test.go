package main

import (
	"image"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

func TestLayoutInspector(t *testing.T) {
	w := window{editor: editor{doc: newDocument()}, form: ui.NewForm()}
	defer w.form.Destroy()
	w.build(w.form)
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	if w.toggle.Parent() != nil || w.hasInspectorEdits() {
		t.Fatal("preview enabled without an explicit minimum or unexpected change")
	}
	w.minWidth.SetText("220")
	if err := w.applyInspector(); err == nil {
		t.Fatal("partial minimum accepted")
	}
	w.minHeight.SetText("400")
	if err := w.applyInspector(); err == nil {
		t.Fatal("excessive minimum accepted")
	}
	w.minHeight.SetText("160")
	w.resizable.SetChecked(true)
	if err := w.applyInspector(); err != nil {
		t.Fatal(err)
	}
	w.add("Button")
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	if w.toggle.Parent() != w.form || !w.anchors[0].Checked() || !w.anchors[1].Checked() {
		t.Fatal("missing toggle or defaults")
	}
	for _, check := range w.anchors {
		check.SetChecked(false)
	}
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
	if w.doc.Version != 2 || !w.doc.Resizable || w.doc.Controls[0].Anchors == nil || len(w.doc.Controls[0].Anchors) != 0 {
		t.Fatalf("upgrade lost fields: %+v", w.doc)
	}
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	w.resizable.SetChecked(false)
	w.minWidth.SetText("")
	w.minHeight.SetText("")
	if err := w.applyInspector(); err != nil {
		t.Fatal(err)
	}
	w.doc.Controls = nil
	if err := w.save(path); err != nil {
		t.Fatal(err)
	}
	if err := w.load(path); err != nil || w.doc.Version != 2 {
		t.Fatalf("downgrade: %+v %v", w.doc, err)
	}
}

func TestMinimumPreview(t *testing.T) {
	w := window{editor: editor{doc: &forms.Document{Version: 2, Width: 900, Height: 600, Resizable: true, MinClientSize: &forms.ClientSize{Width: 640, Height: 420}, Controls: []forms.Control{
		{ID: "panel", Kind: "Panel", X: 250, Y: 80, Width: 630, Height: 470, Anchors: []string{"bottom", "left", "top", "right"}},
		{ID: "edit", Kind: "Edit", Parent: "panel", X: 600, Y: 10, Width: 50, Height: 30, Anchors: []string{"right"}},
		{ID: "outside", Kind: "Label", X: 750, Y: 10, Width: 50, Height: 30},
	}}}, form: ui.NewForm()}
	defer w.form.Destroy()
	w.doc.AssignGoNames()
	w.build(w.form)
	if err := w.save(filepath.Join(t.TempDir(), "main.form.json")); err != nil {
		t.Fatal(err)
	}
	for _, dirty := range []bool{false, true} {
		if dirty {
			w.doc.Title = "changed"
		}
		w.selected = "edit"
		original := w.scene(474, 324)
		w.minimum = true
		if err := w.refreshInspector(); err != nil {
			t.Fatal(err)
		}
		got := w.scene(474, 324)
		if w.view.scale != 0.5 || len(got) != 3 || !strings.Contains(w.dimensions.Text(), "Обрезано: 2") || got[1].bounds.Size() != image.Pt(185, 145) || got[2].bounds.Min != w.view.toScreen(image.Pt(590, 90)) || got[2].clip != got[1].bounds {
			t.Fatalf("preview %+v", got)
		}
		if w.geometry.Parent() != nil || w.parent.Parent() != nil || w.controlLayout.Parent() != nil || !strings.Contains(w.dimensions.Text(), "640 × 420") {
			t.Fatal("geometry not locked or dimensions missing")
		}
		w.startDrag(got[2].bounds.Min)
		w.endDrag(image.Pt(20, 10))
		w.minimum = false
		if err := w.refreshInspector(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(original, w.scene(474, 324)) || w.hasInspectorEdits() || w.dirty() != dirty {
			t.Fatal("preview modified document or inspector")
		}
	}
}

func TestProjectLayout(t *testing.T) {
	e, root := newTestProject(t)
	e.doc.Version = 2
	e.doc.Resizable = true
	e.doc.MinClientSize = &forms.ClientSize{Width: 200, Height: 100}
	e.add("Edit")
	e.doc.Controls[0].Anchors = []string{"right"}
	if _, err := e.generateProject(true, saveEdits); err != nil {
		t.Fatal(err)
	}
	var next editor
	if err := next.load(filepath.Join(root, "app.golphi.json")); err != nil {
		t.Fatal(err)
	}
	if next.project.manifest.Version != 1 || next.dirty() || !reflect.DeepEqual(e.doc, next.doc) {
		t.Fatalf("project mismatch: %+v", next.doc)
	}
}

func TestFullPanelClippingReportedOutsideCanvas(t *testing.T) {
	w := window{editor: editor{doc: &forms.Document{Version: 2, Width: 500, Height: 300, MinClientSize: &forms.ClientSize{Width: 300, Height: 200}, Controls: []forms.Control{
		{ID: "panel", Kind: "Panel", Width: 500, Height: 300, Anchors: []string{"left", "top", "right", "bottom"}},
		{ID: "hidden", Kind: "Label", Parent: "panel", X: 400, Y: 100, Width: 80, Height: 20},
	}}}, form: ui.NewForm()}
	defer w.form.Destroy()
	w.build(w.form)
	w.minimum = true
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	shapes := w.scene(600, 400)
	if len(shapes) != 2 || shapes[0].bounds != shapes[1].bounds || !strings.Contains(w.dimensions.Text(), "Обрезано: 1") {
		t.Fatalf("covered canvas, indicator %q, shapes %+v", w.dimensions.Text(), shapes)
	}
	w.minimum = false
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(w.dimensions.Text(), "Обрезано") {
		t.Fatal("clipping indication not cleared")
	}
}

func TestSaveCurrentUpdatesProjectPreview(t *testing.T) {
	e, root := newTestProject(t)
	w := window{editor: *e, form: ui.NewForm()}
	defer w.form.Destroy()
	w.build(w.form)
	if err := w.refreshInspector(); err != nil {
		t.Fatal(err)
	}
	for _, set := range []bool{true, false} {
		width, height := "", ""
		if set {
			width, height = "200", "150"
		}
		w.minWidth.SetText(width)
		w.minHeight.SetText(height)
		w.saveCurrent(nil)
		var reopened editor
		if err := reopened.load(filepath.Join(root, "app.golphi.json")); err != nil {
			t.Fatal(err)
		}
		if (reopened.doc.MinClientSize != nil) != set || (w.toggle.Parent() == w.form) != set || w.hasInspectorEdits() || w.dirty() {
			t.Fatalf("minimum set=%v, stale state after save: %s", set, w.status.Text())
		}
	}
}
