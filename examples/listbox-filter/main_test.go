//go:build linux && amd64

package main

import (
	"bytes"
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

func TestFilterPreservesDuplicateByID(t *testing.T) {
	doc, err := forms.Read(bytes.NewReader(layout))
	if err != nil {
		t.Fatal(err)
	}
	form, controls, err := doc.Build()
	if err != nil {
		t.Fatal(err)
	}
	defer form.Destroy()
	list := controls["results"].(*ui.ListBox)
	for _, step := range []struct {
		query string
		ids   []int
		index int
	}{
		{"", []int{12, 23, 34, 45, 56}, 3},
		{"ori", []int{23, 45}, 1},
		{"Nova", []int{56}, -1},
		{"xyz", nil, -1},
		{"ORION", []int{23, 45}, 1},
		{"", []int{12, 23, 34, 45, 56}, 3},
	} {
		ids, err := filter(list, step.query, 45)
		if err != nil || !slices.Equal(ids, step.ids) || list.SelectedIndex() != step.index {
			t.Fatalf("query %q: ids %v, index %d, error %v", step.query, ids, list.SelectedIndex(), err)
		}
	}
}
