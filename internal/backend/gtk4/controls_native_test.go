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
	d.api.checkSet(check.handle, 0)
	d.api.dropDownSet(combo.handle, 0)
	d.api.listSelect(list.content, d.api.listRow(list.content, 0))
	d.api.bufferSetText(memo.buffer, "Промежуточный текст", -1)
	d.api.bufferSetText(memo.buffer, "Изменено\nДа", -1)
	if len(events) != 3 {
		t.Fatal("Memo callback ran before the native action completed", events)
	}
	d.deliverMemoChanges()
	if len(events) != 4 ||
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
	if len(events) != 0 {
		t.Fatal("direct moves delivered notifications", events)
	}
}
