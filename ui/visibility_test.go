package ui_test

import (
	"testing"

	"github.com/NetMoose/Golphi/ui"
)

func TestLocalVisibility(t *testing.T) {
	f := ui.NewForm()
	p := ui.NewPanel(f)
	var a, b ui.Control = ui.NewEdit(f), ui.NewButton(f)
	if !p.Visible() || !a.Visible() || !b.Visible() {
		t.Fatal("controls must start visible")
	}
	if b.SetVisible(false) != nil || p.SetVisible(false) != nil || a.SetParent(p) != nil || b.SetParent(p) != nil || p.SetParent(f) != nil {
		t.Fatal("initial setup")
	}
	if p.Visible() || !a.Visible() || b.Visible() {
		t.Fatal("ancestor changed local flag")
	}
	checkStack(t, p, a, b)
	if a.SetVisible(false) != nil || b.SetVisible(true) != nil || p.SetVisible(true) != nil || p.SetVisible(true) != nil {
		t.Fatal("changing local flags")
	}
	if !p.Visible() || a.Visible() || !b.Visible() {
		t.Fatal("lost child flags")
	}
	checkStack(t, p, a, b)
	checkStack(t, f, p)
	f.Destroy()
	for _, fn := range []func(){func() { a.Visible() }, func() { a.SetVisible(false) }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("destroyed receiver accepted")
				}
			}()
			fn()
		}()
	}
}
