package forms_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/forms"
)

func TestAssignGoNamesPreservesLegacyForm(t *testing.T) {
	doc, err := forms.Read(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.ValidateGoNames(); err == nil || !strings.Contains(err.Error(), `"edit"`) {
		t.Fatalf("ValidateGoNames without names = %v", err)
	}
	doc.Controls[3].GoName = "Edit1"
	if !doc.AssignGoNames() || doc.AssignGoNames() {
		t.Fatal("assigning names should change the document once")
	}
	if err := doc.ValidateGoNames(); err != nil {
		t.Fatal(err)
	}
	want := []string{"Edit2", "Panel1", "Button1", "Edit1"}
	old, err := forms.Read(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range doc.Controls {
		if c.GoName != want[i] {
			t.Fatalf("component %q: name %q, want %q", c.ID, c.GoName, want[i])
		}
		c.GoName = ""
		if !reflect.DeepEqual(c, old.Controls[i]) {
			t.Fatalf("assigning names changed component %q beyond its Go name", c.ID)
		}
	}

	var data bytes.Buffer
	if err := doc.Write(&data); err != nil {
		t.Fatal(err)
	}
	reopened, err := forms.Read(&data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reopened, doc) {
		t.Fatalf("reopened named form differs: %#v", reopened)
	}
}

func TestValidateGoNamesReportsConflicts(t *testing.T) {
	for _, name := range []string{"lowercase", "A_B C", "9Edit", "func", "Form", "Run", "Parent", "Destroy", "Edit1"} {
		t.Run(name, func(t *testing.T) {
			doc, err := forms.Read(strings.NewReader(sample))
			if err != nil {
				t.Fatal(err)
			}
			doc.AssignGoNames()
			doc.Controls[2].GoName = name
			for _, check := range []func() error{doc.ValidateGoNames, doc.Validate} {
				err := check()
				if err == nil || !strings.Contains(err.Error(), `"send"`) || !strings.Contains(err.Error(), name) {
					t.Fatalf("name check error = %v for name %q and ID send", err, name)
				}
			}
		})
	}
	doc, err := forms.Read(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	doc.AssignGoNames()
	doc.Controls[3].GoName = "Метка"
	if err := doc.ValidateGoNames(); err != nil {
		t.Fatalf("exported Unicode identifier rejected: %v", err)
	}
}

func TestLegacyControlFieldNames(t *testing.T) {
	for _, name := range []string{"Control", "Controls", "ControlCount"} {
		t.Run(name, func(t *testing.T) {
			raw := strings.Replace(sample, `"id":"edit"`, `"id":"edit","goName":"`+name+`"`, 1)
			doc, err := forms.Read(strings.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			f, _, err := doc.Build()
			if err != nil {
				t.Fatal(err)
			}
			defer f.Destroy()
			doc.AssignGoNames()
			if err := doc.ValidateGoNames(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("expected generation conflict for %s, got %v", name, err)
			}
		})
	}
}
