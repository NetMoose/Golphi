//go:build linux && amd64

package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func init() { extraScenarios["dynamic-listbox"] = dynamicListBoxScenario }

func TestNativeDynamicListBox(t *testing.T) {
	runExtendedControlsScenario(t, "dynamic-listbox")
}

func dynamicListBoxScenario() {
	form := NewForm()
	form.SetClientSize(400, 300)
	edit, list, panel := NewEdit(form), NewListBox(form), NewPanel(form)
	require(edit.SetBounds(20, 20, 250, 40) == nil && edit.SetParent(form) == nil)
	require(panel.SetBounds(20, 80, 320, 200) == nil && panel.SetParent(form) == nil)
	require(list.SetBounds(10, 10, 250, 150) == nil && list.SetParent(panel) == nil)

	items := []string{"abc", "ace", "add", "bee"}
	list.SetItems(items)
	var queries []string
	var events []int
	list.SetOnChange(func() { events = append(events, list.SelectedIndex()) })
	edit.SetOnChange(func() {
		query := edit.Text()
		queries = append(queries, query)
		var matches []string
		for _, item := range items {
			if strings.HasPrefix(item, query) {
				matches = append(matches, item)
			}
		}
		list.SetItems(matches)
		require(slices.Equal(list.Items(), matches) && list.SelectedIndex() == -1)
	})
	checkEvents := func(want ...int) {
		if !slices.Equal(events, want) {
			panic(fmt.Sprintf("ListBox OnChange = %v, want %v", events, want))
		}
	}

	form.SetOnResize(func() {
		form.SetOnResize(nil)
		go func() {
			x := openExtendedControlInput()
			defer x.close()
			call := func(fn func()) {
				done := make(chan struct{})
				require(Post(func() { fn(); close(done) }) == nil)
				<-done
			}
			time.Sleep(100 * time.Millisecond)
			x.click(60, 40)
			for _, key := range []string{"a", "b", "z", "BackSpace", "BackSpace"} {
				x.key(key)
			}
			rows := []string{"one", "same", "same"}
			call(func() {
				if !slices.Equal(queries, []string{"a", "ab", "abz", "ab", "a"}) {
					panic(fmt.Sprintf("Edit queries = %q", queries))
				}
				require(slices.Equal(list.Items(), items[:3]))
				list.SetItems(nil)
				list.SetItems(rows[:1])
				require(list.SetSelectedIndex(0) == nil)
				require(list.SetItemsAndSelection(rows, 2) == nil)
				require(list.SetItemsAndSelection(rows[:1], 1) != nil)
				checkEvents()
			})
			// Move to another live parent, away from the Edit. The third
			// row must still be selected and a click on row two must notify.
			call(func() {
				require(list.SetBounds(30, 90, 250, 150) == nil)
				require(list.SetParent(form) == nil)
				require(slices.Equal(list.Items(), rows) && list.SelectedIndex() == 2)
				checkEvents()
			})
			time.Sleep(100 * time.Millisecond)
			x.click(60, 122)
			call(func() {
				checkEvents(1)
				require(list.SetSelectedIndex(0) == nil)
			})
			x.key("Down")
			call(func() {
				checkEvents(1, 1)
				list.SetItems(items)
			})
			x.key("End")
			call(func() {
				checkEvents(1, 1, 3)
				require(list.SetItemsAndSelection(rows, 1) == nil)
			})
			x.key("Down")
			call(func() {
				checkEvents(1, 1, 3, 2)
				list.SetItems(nil)
			})
			call(func() {
				require(list.SelectedIndex() == -1 && len(list.Items()) == 0)
				require(list.SetItemsAndSelection(items, -1) == nil)
			})
			x.key("End")
			call(func() {
				checkEvents(1, 1, 3, 2, 3)
				require(list.SetSelectedIndex(-1) == nil)
			})
			x.key("Down")
			call(func() {
				checkEvents(1, 1, 3, 2, 3, 1)
				require(list.SelectedIndex() == 1 && edit.Text() == "a")
				form.Destroy()
			})
		}()
	})
	if err := form.Run(); err != nil {
		panic(err)
	}
	fmt.Printf("native ListBox PASS: Edit=%q OnChange=%v\n", queries, events)
}
