package forms_test

import (
	"bytes"
	"errors"
	"reflect"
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
		{"version", `"version": 1`, `"version": 2`, "version"},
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

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }
