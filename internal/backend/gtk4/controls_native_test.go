//go:build linux && amd64

package gtk4

import (
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/NetMoose/Golphi/internal/backend"
)

func TestNativeExtendedControls(t *testing.T) {
	if os.Getenv("GOLPHI_GTK_NATIVE") != "1" {
		t.Skip("set GOLPHI_GTK_NATIVE=1")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var events []backend.Event
	d := New().(*driver)
	if err := d.Init(backend.Callbacks{Event: func(e backend.Event) { events = append(events, e) }}); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	create := func(c backend.Config) backend.Peer {
		t.Helper()
		id, err := d.Create(c)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	form := create(backend.Config{Kind: backend.Form, Bounds: backend.Bounds{Width: 860, Height: 340}})
	right := create(backend.Config{
		Kind: backend.Panel, Parent: form, Bounds: backend.Bounds{X: 420, Width: 410, Height: 320},
	})
	for _, kind := range []backend.Kind{backend.ComboBox, backend.ListBox} {
		for _, items := range [][]string{nil, {"same", "same", "Последний"}} {
			peer := create(backend.Config{
				Kind: kind, Parent: form, Bounds: backend.Bounds{Width: 150, Height: 30},
				Control: backend.ControlState{Items: items, SelectedIndex: -1},
			})
			if got := d.readSelection(d.peers[peer]); got != -1 {
				t.Fatalf("kind %v items %v: initial selection = %d, want -1", kind, items, got)
			}
			if err := d.Destroy(peer); err != nil {
				t.Fatal(err)
			}
		}

		before := len(d.peers)
		_, err := d.Create(backend.Config{
			Kind: kind, Parent: form, Bounds: backend.Bounds{Width: 150, Height: 30},
			Control: backend.ControlState{Items: []string{"only"}, SelectedIndex: 1},
		})
		if err == nil || len(d.peers) != before {
			t.Fatalf("kind %v: invalid index allocated a peer", kind)
		}
	}
	if err := d.Show(form); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(2 * time.Second)
	for d.api.width(d.peers[form].fixed) == 0 && time.Now().Before(until) {
		d.api.iteration(d.context, 0)
		time.Sleep(time.Millisecond)
	}
	if d.api.width(d.peers[form].fixed) == 0 {
		t.Fatal("form was not allocated")
	}

	nodes := []backend.TreeNode{
		{ID: 1, Kind: backend.Panel, Bounds: backend.Bounds{X: 10, Y: 10, Width: 380, Height: 300}},
		{ID: 2, Parent: 1, Kind: backend.CheckBox, Text: "Проверка", Bounds: backend.Bounds{X: 10, Y: 10, Width: 160, Height: 32}, Control: backend.ControlState{Checked: true}},
		{ID: 3, Parent: 1, Kind: backend.ComboBox, Bounds: backend.Bounds{X: 10, Y: 48, Width: 160, Height: 32}, Control: backend.ControlState{Items: []string{"same", "same"}, SelectedIndex: 1}},
		{ID: 4, Parent: 1, Kind: backend.ListBox, Bounds: backend.Bounds{X: 10, Y: 86, Width: 160, Height: 90}, Control: backend.ControlState{Items: []string{"same", "same"}, SelectedIndex: 1}},
		{ID: 5, Parent: 1, Kind: backend.Memo, Bounds: backend.Bounds{X: 180, Y: 10, Width: 180, Height: 160}, Text: "Первая\nВторая 😀"},
		{ID: 6, Parent: 1, Kind: backend.Edit, Bounds: backend.Bounds{X: 10, Y: 182, Width: 160, Height: 30}},
	}
	apply := func(from, to bool, target backend.Peer) {
		t.Helper()
		var result backend.TreeResult
		err := backend.ApplyTree(d, backend.TreeChange{FromAttached: from, ToAttached: to, Target: target, Nodes: nodes}, func(r backend.TreeResult) {
			result = r
		}, func(f *backend.TreeFailure) { t.Error(f) })
		if err != nil {
			t.Fatal(err)
		}
		for i, b := range result.Bindings {
			nodes[i].Peer = b.Peer
		}
	}
	assertState := func() {
		t.Helper()
		check, combo, list := d.peers[nodes[1].Peer], d.peers[nodes[2].Peer], d.peers[nodes[3].Peer]
		if got := d.api.checkGet(check.handle) != 0; got != nodes[1].Control.Checked {
			t.Fatalf("checked = %v, want %v", got, nodes[1].Control.Checked)
		}
		if got := d.readSelection(combo); got != nodes[2].Control.SelectedIndex {
			t.Fatalf("ComboBox selected = %d, want %d", got, nodes[2].Control.SelectedIndex)
		}
		if got := d.readSelection(list); got != nodes[3].Control.SelectedIndex {
			t.Fatalf("ListBox selected = %d, want %d", got, nodes[3].Control.SelectedIndex)
		}
		for i, want := range nodes[3].Control.Items {
			row := d.api.listRow(list.content, int32(i))
			if row == 0 || d.api.getLabel(d.api.listRowChild(row)) != want {
				t.Fatalf("ListBox missing or incorrect row %d, want %q", i, want)
			}
		}
		if d.api.listRow(list.content, int32(len(nodes[3].Control.Items))) != 0 {
			t.Fatal("extra ListBox rows")
		}
		if got, err := d.Text(nodes[4].Peer); err != nil || got != nodes[4].Text {
			t.Fatalf("Memo text = %q, err = %v, want %q", got, err, nodes[4].Text)
		}
	}
	apply(false, true, form)
	assertState()
	if len(events) != 0 {
		t.Fatal("initial values delivered notifications", events)
	}
	check, combo, list, memo := d.peers[nodes[1].Peer], d.peers[nodes[2].Peer], d.peers[nodes[3].Peer], d.peers[nodes[4].Peer]
	for _, focus := range []*peer{d.peers[nodes[5].Peer], list} {
		target := focus.handle
		if focus == list {
			target = d.api.listSelected(list.content)
		}
		if d.api.grabFocus(target) == 0 {
			t.Fatal("focus fixture failed")
		}
		for _, state := range []backend.ControlState{
			{Items: []string{"один"}, SelectedIndex: -1},
			{SelectedIndex: -1},
			{Items: []string{"a", "b", "b"}, SelectedIndex: 2},
			{Items: []string{"a", "b", "b"}, SelectedIndex: 1},
		} {
			if err := d.UpdateListBox(nodes[3].Peer, state); err != nil {
				t.Fatal(err)
			}
			nodes[3].Control = state
			d.api.iteration(d.context, 0)
			assertState()
			if !d.descendant(d.api.windowFocus(d.peers[form].handle), focus.handle) {
				t.Fatalf("lost %v focus after %+v", focus.kind, state)
			}
		}
	}
	for _, invalid := range []backend.ControlState{
		{Items: []string{"only"}, SelectedIndex: 1},
		{Items: []string{"bad\x00"}, SelectedIndex: 0},
	} {
		if d.UpdateListBox(nodes[3].Peer, invalid) == nil {
			t.Fatal("invalid update succeeded")
		}
		assertState()
	}
	newLabel := d.api.labelNew
	d.api.labelNew = func(text string) uintptr {
		if text == "fail" {
			return 0
		}
		return newLabel(text)
	}
	err := d.UpdateListBox(nodes[3].Peer, backend.ControlState{Items: []string{"x", "y", "z", "extra", "fail"}, SelectedIndex: 4})
	d.api.labelNew = newLabel
	if err == nil {
		t.Fatal("failed label allocation accepted")
	}
	assertState()
	if len(events) != 0 {
		t.Fatal("programmatic update delivered notifications", events)
	}
	d.api.checkSet(check.handle, 0)
	d.api.dropDownSet(combo.handle, 0)
	d.api.listSelect(list.content, d.api.listRow(list.content, 0))
	d.api.bufferSetText(memo.buffer, "Промежуточный текст", -1)
	d.api.bufferSetText(memo.buffer, "Изменено\nДа", -1)
	if len(events) != 3 {
		t.Fatal("Memo callback ran before the native action completed", events)
	}
	// The edit was already accepted. Hiding before delivery must not lose it.
	if _, err := d.SetControlVisible(nodes[4].Peer, false); err != nil {
		t.Fatal(err)
	}
	d.deliverMemoChanges()
	if _, err := d.SetControlVisible(nodes[4].Peer, true); err != nil {
		t.Fatal(err)
	}
	if len(events) != 4 || !events[3].DeferredChange ||
		events[0].Kind != backend.CheckedChange || events[0].Checked ||
		events[1].Kind != backend.SelectionChange || events[1].SelectedIndex != 0 ||
		events[2].Kind != backend.SelectionChange || events[2].SelectedIndex != 0 ||
		events[len(events)-1].Kind != backend.Change || events[len(events)-1].Text != "Изменено\nДа" {
		t.Fatalf("unexpected native events: %+v", events)
	}

	// Supply the current logical values as the core does before recreating peers.
	nodes[1].Control.Checked = false
	nodes[2].Control.SelectedIndex = 0
	nodes[3].Control.SelectedIndex = 0
	nodes[4].Text = "Изменено\nДа"
	oldToken := memo.token
	events = nil
	d.api.bufferSetText(memo.buffer, "Устаревший текст", -1)
	if err := d.SetText(nodes[4].Peer, nodes[4].Text); err != nil {
		t.Fatal(err)
	}
	d.deliverMemoChanges()
	if len(events) != 0 {
		t.Fatal("a programmatic write emitted or replayed a Memo notification", events)
	}
	changed(0, oldToken)
	apply(true, false, 0)
	apply(false, true, form)
	assertState()
	changed(0, oldToken)
	d.deliverMemoChanges()
	if len(events) != 0 {
		t.Fatal("reattachment or retired peer delivered notifications", events)
	}

	memo = d.peers[nodes[4].Peer]
	d.api.bufferSetText(memo.buffer, "Ещё раз", -1)
	d.deliverMemoChanges()
	if len(events) == 0 || events[len(events)-1].Text != "Ещё раз" {
		t.Fatal("reattached memo did not deliver a live native event")
	}

	// The Edit forces GTK to recreate the whole subtree on direct moves.
	// Focus on another component must end up inside its replacement.
	nodes[4].Text = "Ещё раз"
	destination := right
	events = nil
	for _, index := range []int{1, 2, 3, 4} {
		id := nodes[index].Peer
		p := d.peers[id]
		target := p.handle
		if p.kind == backend.Memo {
			target = p.content
		} else if p.kind == backend.ListBox {
			target = d.api.listRow(p.content, 0)
		}
		if d.api.grabFocus(target) == 0 || !d.descendant(d.api.windowFocus(d.peers[form].handle), p.handle) {
			t.Fatalf("kind %v: could not establish focus fixture", p.kind)
		}
		apply(true, true, destination)
		if nodes[index].Peer == id || !d.descendant(d.api.windowFocus(d.peers[form].handle), d.peers[nodes[index].Peer].handle) {
			t.Fatalf("kind %v: focus was not restored to the replacement", p.kind)
		}
		assertState()
		if destination == right {
			destination = form
		} else {
			destination = right
		}
	}
	list = d.peers[nodes[3].Peer]
	if d.api.grabFocus(d.api.listSelected(list.content)) == 0 {
		t.Fatal("cannot focus list")
	}
	// Focus must not implicitly select row zero when a peer is recreated.
	for _, items := range [][]string{nodes[3].Control.Items, nil} {
		nodes[3].Control = backend.ControlState{Items: items, SelectedIndex: -1}
		if err := d.UpdateListBox(nodes[3].Peer, nodes[3].Control); err != nil {
			t.Fatal(err)
		}
		apply(true, true, destination)
		assertState()
		if !d.descendant(d.api.windowFocus(d.peers[form].handle), d.peers[nodes[3].Peer].handle) {
			t.Fatalf("list lost focus during move with %d items", len(items))
		}
		destination = form
	}
	if len(events) != 0 {
		t.Fatal("direct moves delivered notifications", events)
	}
}
