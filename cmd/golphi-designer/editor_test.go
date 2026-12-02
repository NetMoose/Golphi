package main

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/forms"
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
