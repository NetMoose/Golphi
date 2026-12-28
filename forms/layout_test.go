package forms_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

func TestLayoutVersions(t *testing.T) {
	for _, input := range []string{sample, `{"version":2,"width":900,"height":600,"resizable":true,"minClientSize":{"width":640,"height":420},"controls":[
 {"kind":"Edit","id":"edit","width":120,"height":24},
 {"kind":"Panel","id":"group","width":240,"height":60,"anchors":[]},
 {"kind":"Button","id":"send","width":80,"height":35,"anchors":["bottom","right"]}
 ]}`} {
		doc, err := forms.Read(strings.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		var saved bytes.Buffer
		if err := doc.Write(&saved); err != nil {
			t.Fatal(err)
		}
		next, err := forms.Read(&saved)
		if err != nil || !reflect.DeepEqual(next, doc) {
			t.Fatalf("round trip: %+v, %v", next, err)
		}
		form, controls, err := next.Build()
		if err != nil {
			t.Fatal(err)
		}
		defer form.Destroy()
		if controls["edit"].(*ui.Edit).Anchors() != ui.AnchorLeft|ui.AnchorTop {
			t.Fatal("missing defaults")
		}
		if doc.Version == 2 {
			if !next.Resizable || *next.MinClientSize != (forms.ClientSize{Width: 640, Height: 420}) || controls["group"].(*ui.Panel).Anchors() != 0 || controls["send"].(*ui.Button).Anchors() != ui.AnchorBottom|ui.AnchorRight {
				t.Fatal("v2 settings lost")
			}
		}
	}
}

func TestInvalidLayout(t *testing.T) {
	for _, tt := range []struct{ fields, issue string }{
		{`"version":1,"resizable":false`, "resizable"},
		{`"version":2,"minClientSize":{"width":10}`, "minClientSize"},
		{`"version":2,"minClientSize":{"width":101,"height":20}`, "minClientSize"},
		{`"version":2,"minClientSize":{"width":10,"height":0}`, "minClientSize"},
		{`"version":2,"minClientSize":null`, "minClientSize"},
		{`"version":2,"controls":[{"id":"a","kind":"OpenDialog","anchors":[]}]`, "anchors"},
		{`"version":1,"controls":[{"id":"a","kind":"Edit","anchors":[]}]`, "anchors"},
		{`"version":2,"controls":[{"id":"a","kind":"Edit","anchors":null}]`, "anchors"},
		{`"version":2,"controls":[{"id":"a","kind":"Edit","anchors":["x"]}]`, "anchors"},
		{`"version":2,"controls":[{"id":"a","kind":"Edit","anchors":["left","left"]}]`, "anchors"},
	} {
		_, err := forms.Read(strings.NewReader(`{"width":100,"height":100,` + tt.fields + `}`))
		if err == nil || !strings.Contains(err.Error(), tt.issue) {
			t.Errorf("%s: %v", tt.fields, err)
		}
	}
}
