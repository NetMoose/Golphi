package forms_test

import (
	"bytes"
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

const sample = `{
  "version": 1,
  "title": "Sample",
  "width": 420,
  "height": 240,
  "controls": [
    {"id":"edit","kind":"Edit","parent":"group","text":"Тест","x":10,"y":12,"width":120,"height":24},
    {"id":"group","kind":"Panel","x":6,"y":6,"width":250,"height":100},
    {"id":"send","kind":"Button","parent":"group","text":"OK","x":70,"y":42,"width":90,"height":25},
    {"id":"result","kind":"Label","x":6,"y":130,"width":250,"height":16}
  ]
}`

func TestDocumentRoundTripAndBuild(t *testing.T) {
	doc, err := forms.Read(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	var saved bytes.Buffer
	if err := doc.Write(&saved); err != nil {
		t.Fatal(err)
	}
	reopened, err := forms.Read(&saved)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc, reopened) {
		t.Fatalf("reopened form differs: %#v", reopened)
	}

	form, controls, err := reopened.Build()
	if err != nil {
		t.Fatal(err)
	}
	defer form.Destroy()
	edit, editOK := controls["edit"].(*ui.Edit)
	panel, panelOK := controls["group"].(*ui.Panel)
	button, buttonOK := controls["send"].(*ui.Button)
	label, labelOK := controls["result"].(*ui.Label)
	if !editOK || !panelOK || !buttonOK || !labelOK {
		t.Fatalf("unexpected component types: %#v", controls)
	}
	if edit.Parent() != panel || button.Parent() != panel || panel.Parent() != form || label.Parent() != form {
		t.Fatal("loaded visual tree does not match the document")
	}
	if edit.Owner() != form || label.Owner() != form {
		t.Fatal("loaded components should be owned by the root form")
	}
	if edit.Text() != "Тест" || button.Text() != "OK" || form.Title() != "Sample" {
		t.Fatal("loaded text does not match the document")
	}
	if _, ok := controls["missing"]; ok {
		t.Fatal("unknown ID unexpectedly resolved")
	}
	if _, ok := controls["result"].(*ui.Button); ok {
		t.Fatal("Label unexpectedly resolved as Button")
	}
}

func TestInvalidDocuments(t *testing.T) {
	cases := []struct {
		name, before, after, issue string
	}{
		{"version", `"version": 1`, `"version": 3`, "version"},
		{"type", `"kind":"Button"`, `"kind":"Slider"`, "controls[2].kind"},
		{"duplicate ID", `"id":"send"`, `"id":"edit"`, "controls[2].id"},
		{"missing parent", `"parent":"group"`, `"parent":"missing"`, "controls[0].parent"},
		{"non-container parent", `"parent":"group"`, `"parent":"result"`, "controls[0].parent"},
		{"self parent", `"id":"group","kind":"Panel"`, `"id":"group","kind":"Panel","parent":"group"`, "controls[1].parent"},
		{"panel text", `"id":"group","kind":"Panel"`, `"id":"group","kind":"Panel","text":"caption"`, "controls[1].text"},
		{"negative coordinate", `"x":10`, `"x":-1`, "controls[0].x"},
		{"zero width", `"width":120`, `"width":0`, "controls[0].width"},
		{"unrepresentable width", `"width":120`, `"width":2147483648`, "width"},
		{"invalid title", `"title": "Sample"`, `"title": "A\u0000B"`, "title"},
		{"unsupported property", `"text":"OK"`, `"text":"OK","code":"bad"`, "code"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := forms.Read(strings.NewReader(strings.Replace(sample, tc.before, tc.after, 1)))
			if err == nil || !strings.Contains(err.Error(), tc.issue) {
				t.Fatalf("Read error = %v, want mention of %s", err, tc.issue)
			}
		})
	}
	if _, err := forms.Read(strings.NewReader(sample + " {}")); err == nil {
		t.Fatal("accepted a second JSON value")
	}
}

func TestCycleRejectedByBuildAndWrite(t *testing.T) {
	doc := &forms.Document{
		Version: 1, Width: 100, Height: 100,
		Controls: []forms.Control{
			{ID: "a", Parent: "b", Kind: "Panel", Width: 20, Height: 20},
			{ID: "b", Parent: "a", Kind: "Panel", Width: 20, Height: 20},
		},
	}
	form, controls, err := doc.Build()
	if err == nil || !strings.Contains(err.Error(), ".parent") || form != nil || controls != nil {
		t.Fatalf("Build returned (%v, %v, %v) for two panels in a cycle", form, controls, err)
	}
	var saved bytes.Buffer
	if err := doc.Write(&saved); err == nil || saved.Len() != 0 {
		t.Fatalf("Write error = %v, wrote %d bytes for invalid form", err, saved.Len())
	}
}

func TestWritePropagatesOutputError(t *testing.T) {
	doc, err := forms.Read(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	fail := failingWriter{errors.New("output unavailable")}
	if err := doc.Write(fail); !errors.Is(err, fail.err) {
		t.Fatalf("Write error = %v, want %v", err, fail.err)
	}
}

func TestExtendedFormRoundTripAndBuild(t *testing.T) {
	initial := `{"version":1,"width":500,"height":280,"controls":[
		{"id":"check","kind":"CheckBox","text":"Согласен","checked":true,"x":10,"y":10,"width":100,"height":32},
		{"id":"combo","kind":"ComboBox","items":["","Повтор","Повтор"],"selectedIndex":2,"x":10,"y":50,"width":100,"height":32},
		{"id":"list","kind":"ListBox","items":["Первый","Второй"],"x":10,"y":90,"width":100,"height":80},
		{"id":"memo","kind":"Memo","text":"Первая\nВторая","x":120,"y":10,"width":180,"height":150}]}`
	doc, err := forms.Read(strings.NewReader(initial))
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := doc.Write(&data); err != nil {
		t.Fatal(err)
	}
	reopened, err := forms.Read(&data)
	if err != nil || !reflect.DeepEqual(reopened, doc) {
		t.Fatalf("reopened form differs: %v, %v", reopened, err)
	}
	form, controls, err := reopened.Build()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		if err == nil || !strings.Contains(err.Error(), "CheckBox requires the Linux/amd64 GTK4 backend") || form != nil || controls != nil {
			t.Fatalf("unexpected unsupported-platform result: %v, %v, %v", form, controls, err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer form.Destroy()
	combo := controls["combo"].(*ui.ComboBox)
	if !controls["check"].(*ui.CheckBox).Checked() || combo.SelectedIndex() != 2 ||
		!reflect.DeepEqual(combo.Items(), []string{"", "Повтор", "Повтор"}) ||
		controls["list"].(*ui.ListBox).SelectedIndex() != -1 ||
		controls["memo"].(*ui.Memo).Text() != "Первая\nВторая" {
		t.Fatal("loaded state differs from the form document")
	}
}

func TestRejectInvalidListInitialSelection(t *testing.T) {
	for _, kind := range []string{"ComboBox", "ListBox"} {
		for _, invalid := range []int{-1, 2} {
			doc := forms.Document{Version: 1, Width: 200, Height: 100, Controls: []forms.Control{{
				ID: "list", Kind: kind, Width: 120, Height: 60, Items: []string{"A", "B"}, SelectedIndex: &invalid,
			}}}
			var data bytes.Buffer
			err := doc.Write(&data)
			if err == nil || !strings.Contains(err.Error(), "controls[0].selectedIndex") || data.Len() != 0 {
				t.Fatalf("%s index %d: error=%v, output bytes=%d", kind, invalid, err, data.Len())
			}
		}
	}
}

func TestFileDialogsRoundTripAndBuild(t *testing.T) {
	initial := `{"version":1,"width":200,"height":120,"controls":[
		{"id":"open","kind":"OpenDialog","text":"Открыть файл","patterns":["*.txt","*.md"]},
		{"id":"edit","kind":"Edit","width":120,"height":24},
		{"id":"save","kind":"SaveDialog","text":"Сохранить файл"}]}`
	doc, err := forms.Read(strings.NewReader(initial))
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	if err := doc.Write(&data); err != nil {
		t.Fatal(err)
	}
	reopened, err := forms.Read(&data)
	if err != nil || !reflect.DeepEqual(reopened, doc) {
		t.Fatalf("reopened form differs: %v, %v", reopened, err)
	}
	form, controls, err := reopened.Build()
	if err != nil {
		t.Fatal(err)
	}
	open, openOK := controls["open"].(*ui.OpenDialog)
	save, saveOK := controls["save"].(*ui.SaveDialog)
	if !openOK || !saveOK || open.Owner() != form || save.Owner() != form {
		t.Fatalf("unexpected dialog components: %#v", controls)
	}
	edit, ok := controls["edit"].(ui.Control)
	if !ok || edit.Parent() != form {
		t.Fatalf("unexpected edit component: %v", controls["edit"])
	}
	for _, id := range []string{"open", "save"} {
		if _, ok := controls[id].(ui.Control); ok {
			t.Fatalf("dialog %q implements ui.Control", id)
		}
	}
	form.Destroy()
	if !open.Destroyed() || !save.Destroyed() {
		t.Fatal("form destruction must destroy both dialogs")
	}
}

func TestInvalidFileDialogProperties(t *testing.T) {
	for _, tc := range []struct {
		name    string
		control forms.Control
		issue   string
	}{
		{"parent", forms.Control{ID: "test", Kind: "OpenDialog", Parent: "panel"}, ".parent"},
		{"bounds", forms.Control{ID: "test", Kind: "SaveDialog", Y: 2}, ".y"},
		{"pattern text", forms.Control{ID: "test", Kind: "OpenDialog", Patterns: []string{"\x00"}}, ".patterns"},
		{"visual patterns", forms.Control{ID: "test", Kind: "Button", Width: 40, Height: 20, Patterns: []string{}}, ".patterns"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := forms.Document{Version: 1, Width: 200, Height: 100, Controls: []forms.Control{
				{ID: "panel", Kind: "Panel", Width: 120, Height: 80}, tc.control,
			}}
			if err := doc.Validate(); err == nil || !strings.Contains(err.Error(), "controls[1]"+tc.issue) {
				t.Fatalf("Validate error = %v, want mention of %s", err, tc.issue)
			}
		})
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestMessageDialogDocument(t *testing.T) {
	c := forms.Control{ID: "ask", GoName: "ConfirmSave", Kind: "MessageDialog", Text: "Файл", Message: "Сохранить?", Detail: "A\nB", MessageKind: ui.MessageQuestion, Buttons: ui.SaveDiscardCancel, DefaultButton: ui.DialogCancel}
	d := forms.Document{Version: 2, Width: 400, Height: 200, Controls: []forms.Control{c}}
	var data bytes.Buffer
	if err := d.Write(&data); err != nil {
		t.Fatal(err)
	}
	_, control, _ := strings.Cut(data.String(), `"controls":`)
	for _, key := range []string{"parent", "x", "y", "width", "height", "anchors"} {
		if strings.Contains(control, `"`+key+`":`) {
			t.Fatalf("unexpected %s in %s", key, control)
		}
	}
	doc, err := forms.Read(&data)
	if err != nil || !reflect.DeepEqual(&d, doc) {
		t.Fatalf("round trip: %+v %v", doc, err)
	}
	f, controls, err := doc.Build()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Destroy()
	dialog := controls["ask"].(*ui.MessageDialog)
	want := ui.MessageDialogOptions{Title: c.Text, Message: c.Message, Detail: c.Detail, Kind: c.MessageKind, Buttons: c.Buttons, DefaultButton: c.DefaultButton}
	if _, visual := controls["ask"].(ui.Control); visual || dialog.Owner() != f || dialog.Options() != want {
		t.Fatalf("wrong dialog: %+v", dialog.Options())
	}
	for _, change := range []func(*forms.Control){
		func(c *forms.Control) { c.DefaultButton = ui.DialogNo },
		func(c *forms.Control) { c.Anchors = []string{} },
		func(c *forms.Control) { c.Parent = "panel" },
		func(c *forms.Control) { c.Width = 10 },
		func(c *forms.Control) { c.Patterns = []string{"*.txt"} },
		func(c *forms.Control) { c.Kind = "SaveDialog" },
	} {
		d.Controls[0] = c
		change(&d.Controls[0])
		if form, index, err := d.Build(); err == nil || !strings.Contains(err.Error(), "controls[0]") || form != nil || index != nil {
			t.Fatalf("invalid dialog %+v: %v", d.Controls[0], err)
		}
	}
	d.Controls[0] = c
	d.Version = 1
	if err := d.Validate(); err == nil {
		t.Fatal("v1 accepted MessageDialog")
	}
}
