package ui_test

import (
	"github.com/NetMoose/Golphi/ui"
	"testing"
)

func TestPublicRoles(t *testing.T) {
	f := ui.NewForm()
	for _, tc := range []struct {
		item               ui.Component
		control, container bool
	}{
		{f, false, true}, {ui.NewPanel(f), true, true},
		{ui.NewLabel(f), true, false}, {ui.NewEdit(f), true, false}, {ui.NewButton(f), true, false},
		{ui.NewCheckBox(f), true, false}, {ui.NewComboBox(f), true, false}, {ui.NewListBox(f), true, false}, {ui.NewMemo(f), true, false},
		{ui.NewOpenDialog(f), false, false}, {ui.NewSaveDialog(f), false, false}, {ui.NewMessageDialog(f), false, false},
	} {
		_, control := tc.item.(ui.Control)
		_, container := tc.item.(ui.Container)
		_, parent := tc.item.(interface{ Parent() ui.Container })
		if control != tc.control || container != tc.container || parent != control {
			t.Errorf("%T control=%v container=%v Parent=%v", tc.item, control, container, parent)
		}
	}
}

func TestDetachedControl(t *testing.T) {
	f := ui.NewForm()
	var item ui.Component = ui.NewEdit(f)
	c := item.(ui.Control)
	const anchors = ui.AnchorRight | ui.AnchorBottom
	if c.Parent() != nil || c.SetBounds(1, 2, 30, 40) != nil || c.SetAnchors(anchors) != nil || c.SetParent(f) != nil {
		t.Fatal("preparing detached edit")
	}
	if x, y, w, h := c.Bounds(); x != 1 || y != 2 || w != 30 || h != 40 || c.Parent() != f || c.Anchors() != anchors {
		t.Fatal("lost geometry or parent")
	}
}
