package ui

import (
	"errors"
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func TestListBoxPreparation(t *testing.T) {
	f := NewForm()
	list := NewListBox(f)
	require(list.SetParent(f) == nil)
	list.SetItems([]string{"old"})
	items := []string{"a", "b", "b"}
	require(list.SetItemsAndSelection(items, 2) == nil)
	items[2] = "modified"
	list.Items()[1] = "changed"
	for _, index := range []int{-2, 1} {
		require(list.SetItemsAndSelection([]string{"invalid"}, index) != nil)
		require(list.SelectedIndex() == 2 && slices.Equal(list.Items(), []string{"a", "b", "b"}))
	}
	require(list.SetSelectedIndex(3) != nil && list.SelectedIndex() == 2)
	require(list.SetSelectedIndex(-1) == nil && list.SelectedIndex() == -1)
	require(list.SetItemsAndSelection(nil, 0) != nil)
	require(list.SetItemsAndSelection(nil, -1) == nil && len(list.Items()) == 0)
	combo := NewComboBox(f)
	combo.SetItems([]string{"one"})
	require(combo.SetSelectedIndex(0) == nil && combo.SetSelectedIndex(1) != nil && combo.SelectedIndex() == 0)
}

type listFake struct {
	treeFake
	updates       int
	reject        error
	updateProbe   func()
	attachedState backend.ControlState
}

func (d *listFake) PrepareTree(change backend.TreeChange) (backend.TreeTransaction, error) {
	if change.ToAttached {
		d.attachedState = change.Nodes[0].Control
	}
	return d.treeFake.PrepareTree(change)
}

func (d *listFake) UpdateListBox(p backend.Peer, state backend.ControlState) error {
	d.check()
	d.updates++
	cfg := &d.configs[p-1]
	require(cfg.Kind == backend.ListBox)
	d.cb.Event(backend.Event{Peer: p, Kind: backend.SelectionChange, SelectedIndex: -1})
	if d.updateProbe != nil {
		d.updateProbe()
	}
	if d.reject != nil {
		return d.reject
	}
	state.Items = slices.Clone(state.Items)
	cfg.Control = state
	return nil
}

func TestListBoxLive(t *testing.T) { runGraphScenario(t, "listbox-live") }

func init() { extraScenarios["listbox-live"] = listBoxLive }

func listBoxLive() {
	d := &listFake{}
	d.live = make(map[backend.Peer]bool)
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	list, combo := NewListBox(f), NewComboBox(f)
	require(list.SetParent(f) == nil && combo.SetParent(f) == nil)
	require(list.SetItemsAndSelection([]string{"old"}, 0) == nil)
	combo.SetItems([]string{"other"})
	var selections []int
	list.SetOnChange(func() { selections = append(selections, list.SelectedIndex()) })
	otherChanges := 0
	combo.SetOnChange(func() { otherChanges++ })
	d.loop = func() {
		r := f.runtime.(*application)
		p := r.peers[&list.component]
		expectPanic(func() { combo.SetItems(nil) })
		expectPanic(func() { _ = combo.SetSelectedIndex(0) })
		done := make(chan struct{})
		go func() {
			defer close(done)
			expectPanic(func() { list.SetItems(nil) })
			expectPanic(func() { _ = list.SetSelectedIndex(-1) })
			expectPanic(func() { _ = list.SetItemsAndSelection(nil, -1) })
		}()
		<-done
		d.updateProbe = func() {
			d.cb.Event(backend.Event{Peer: r.peers[&combo.component], Kind: backend.SelectionChange, SelectedIndex: 0})
			require(otherChanges == 1 && list.SelectedIndex() == 0 && slices.Equal(list.Items(), []string{"old"}))
		}
		require(Post(func() {
			items := []string{"a", "b", "b"}
			require(list.SetItemsAndSelection(items, 2) == nil)
			d.updateProbe = nil
			items[2] = "mutated"
			require(list.SetItemsAndSelection(items[:1], 1) != nil && list.SetSelectedIndex(-2) != nil && d.updates == 1)
			d.reject = errors.New("update rejected")
			require(errors.Is(list.SetItemsAndSelection(nil, -1), d.reject))
			require(errors.Is(list.SetSelectedIndex(1), d.reject))
			expectPanic(func() { list.SetItems(nil) })
			d.reject = nil
			state := d.configs[p-1].Control
			require(list.SelectedIndex() == 2 && state.SelectedIndex == 2 && slices.Equal(state.Items, list.Items()) && list.Items()[2] == "b")
			list.SetItems([]string{"a", "b"})
			require(list.SelectedIndex() == -1 && d.configs[p-1].Control.SelectedIndex == -1)
			require(list.SetSelectedIndex(1) == nil && d.configs[p-1].Control.SelectedIndex == 1)
		}) == nil)
		require(d.dispatch() == nil && d.dispatch() == nil && len(selections) == 0 && d.updates == 6)
		d.cb.Event(backend.Event{Peer: p, Kind: backend.SelectionChange, SelectedIndex: 0})
		require(slices.Equal(selections, []int{0}))
		require(list.SetParent(nil) == nil && list.SetParent(f) == nil)
		require(d.attachedState.SelectedIndex == 0 && slices.Equal(d.attachedState.Items, []string{"a", "b"}))
		require(list.SetParent(nil) == nil)
		list.SetItems(nil)
		require(list.SetItemsAndSelection([]string{"x", "y"}, 0) == nil && list.SetSelectedIndex(1) == nil)
		require(list.SetParent(f) == nil && d.updates == 6)
		require(d.attachedState.SelectedIndex == 1 && slices.Equal(d.attachedState.Items, []string{"x", "y"}))
	}
	require(f.Run() == nil && slices.Equal(selections, []int{0}))
}
