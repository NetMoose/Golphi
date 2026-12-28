package collection

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSample(t *testing.T) {
	notes, err := Load("../../sample.json")
	if err != nil {
		t.Fatal(err)
	}
	ids, titles, index := notes.Filter("МАяК", "west")
	if !slices.Equal(ids, []string{"east", "west"}) || !slices.Equal(titles, []string{"Маяк", "Маяк"}) || index != 1 {
		t.Fatalf("duplicates: %v %v %d", ids, titles, index)
	}
	for _, test := range []struct {
		query string
		ids   []string
		index int
	}{
		{"SET", []string{"west"}, 0},
		{"COFFEE", []string{"cafe"}, -1},
		{"no matches", nil, -1},
		{"", []string{"pier", "east", "cafe", "west", "train"}, 3},
	} {
		ids, titles, index := notes.Filter(test.query, "west")
		if !slices.Equal(ids, test.ids) || len(titles) != len(ids) || index != test.index {
			t.Errorf("%q: %v %v %d", test.query, ids, titles, index)
		}
	}
}

func TestSaveAll(t *testing.T) {
	path := filepath.Join(t.TempDir(), "copy.json")
	notes := Notes{{"a", "Берег", "1"}, {"b", "Берег", "2"}, {"c", "", ""}}
	if err := notes.Save(path); err != nil {
		t.Fatal(err)
	}
	notes.Find("b").Title = "Мост"
	notes.Find("a").Text = "Два\nабзаца"
	ids, _, index := notes.Filter("мост", "a")
	if len(ids) != 1 || index != -1 {
		t.Fatal(ids, index)
	}
	if err := notes.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Notes{{"a", "Берег", "Два\nабзаца"}, {"b", "Мост", "2"}, {"c", "", ""}}
	if !slices.Equal(got, want) || got.Find("missing") != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestRejectInvalidDocument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	const valid = `{"id":"a","title":"","text":""}`
	for _, data := range []string{
		"", "null", "[]", "[null]", "[" + valid + ",", "[" + valid + "] []", "[" + valid + "," + valid + "]",
		`[{"id":" ","title":"","text":""}]`,
		`[{"id":"a","title":""}]`,
		`[{"id":"a","title":null,"text":""}]`,
		`[{"id":"a","title":"","text":"","extra":true}]`,
		`[{"id":"a","title":"line\nbreak","text":""}]`,
		`[{"id":"a","title":"","text":"\u0000"}]`,
		`[{"id":"a","title":"","text":"` + "\xff" + `"}]`,
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if notes, err := Load(path); err == nil || notes != nil {
			t.Errorf("accepted %q: %v", data, notes)
		}
	}
}

func TestFailedSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "original.json")
	original := Notes{{"a", "", ""}}
	if err := original.Save(path); err != nil {
		t.Fatal(err)
	}
	invalid := Notes{{"a", "", "\xff"}}
	if err := invalid.Save(path); err == nil {
		t.Fatal("saved invalid UTF-8")
	}
	target := filepath.Join(dir, "subdirectory")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := original.Save(target); err == nil {
		t.Fatal("replaced directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("left temporary file: %v %v", entries, err)
	}
	got, err := Load(path)
	if err != nil || !slices.Equal(got, original) {
		t.Fatalf("original lost: %v %v", got, err)
	}
}
