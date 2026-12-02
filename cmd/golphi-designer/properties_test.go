package main

import (
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/forms"
)

func TestItemLinesRoundTrip(t *testing.T) {
	items := []string{"обычный пункт", "пункт снова", "пункт снова", "", "две\nстроки", "\"начало", " пробелы ", "CR\rLF\n"}
	lines := formatItemLines(items)
	if got, err := parseItemLines(lines); err != nil || !slices.Equal(got, items) {
		t.Fatalf("parseItemLines(%q) = %q, %v; want %q", lines, got, err, items)
	}
	if got, err := parseItemLines(""); err != nil || len(got) != 0 {
		t.Fatalf("empty list parsed as %v, %v", got, err)
	}
	if _, err := parseItemLines("нормальный\n\"незакрытый"); err == nil {
		t.Fatal("malformed quoted item was accepted")
	}
}

func TestApplyExtendedProperties(t *testing.T) {
	for _, kind := range []string{"ComboBox", "ListBox"} {
		c := forms.Control{Kind: kind}
		if err := applyControlProperties(&c, "1", "same\nsame\n\"\"", false); err != nil {
			t.Fatal(err)
		}
		if c.SelectedIndex == nil || *c.SelectedIndex != 1 || !slices.Equal(c.Items, []string{"same", "same", ""}) {
			t.Fatalf("%s properties: %+v", kind, c)
		}
		if err := applyControlProperties(&c, "", "", false); err != nil || c.SelectedIndex != nil || len(c.Items) != 0 {
			t.Fatalf("%s clearing: %+v, %v", kind, c, err)
		}
	}
	memo := forms.Control{Kind: "Memo"}
	if err := applyControlProperties(&memo, "", "абв\nгде\n", false); err != nil || memo.Text != "абв\nгде\n" {
		t.Fatalf("Memo: %+v, %v", memo, err)
	}
	check := forms.Control{Kind: "CheckBox"}
	if err := applyControlProperties(&check, "Флажок", "", false); err != nil || check.Checked != nil || check.Text != "Флажок" {
		t.Fatalf("default CheckBox: %+v, %v", check, err)
	}
	if err := applyControlProperties(&check, "Флажок", "", true); err != nil || check.Checked == nil || !*check.Checked {
		t.Fatalf("checked CheckBox: %+v, %v", check, err)
	}
	if err := applyControlProperties(&check, "Флажок", "", false); err != nil || check.Checked == nil || *check.Checked {
		t.Fatalf("unchecked CheckBox: %+v, %v", check, err)
	}
}
