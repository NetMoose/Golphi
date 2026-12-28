// Listbox-filter keeps the active record by ID when visible indices change.
package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"log"
	"strings"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

//go:embed filter.form.json
var layout []byte

type record struct {
	id    int
	title string
}

var catalog = []record{
	{12, "Atlas"}, {23, "Orion"}, {34, "Luna"}, {45, "Orion"}, {56, "Nova"},
}

// The application owns the mapping from visible indices to stable IDs.
func filter(list *ui.ListBox, query string, activeID int) ([]int, error) {
	query = strings.ToLower(query)
	var titles []string
	var ids []int
	selected := -1
	for _, item := range catalog {
		if !strings.Contains(strings.ToLower(item.title), query) {
			continue
		}
		if item.id == activeID {
			selected = len(ids)
		}
		titles = append(titles, item.title)
		ids = append(ids, item.id)
	}
	if err := list.SetItemsAndSelection(titles, selected); err != nil {
		return nil, err
	}
	return ids, nil
}

func run() error {
	doc, err := forms.Read(bytes.NewReader(layout))
	if err != nil {
		return err
	}
	form, controls, err := doc.Build()
	if err != nil {
		return err
	}
	search := controls["search"].(*ui.Edit)
	list := controls["results"].(*ui.ListBox)
	status := controls["status"].(*ui.Label)
	activeID := 45
	var visible []int

	showStatus := func() {
		if activeID == 0 {
			status.SetText(fmt.Sprintf("Найдено %d · выбор снят", len(visible)))
			return
		}
		state := "выбран"
		if list.SelectedIndex() < 0 {
			state = "скрыт фильтром"
		}
		status.SetText(fmt.Sprintf("Найдено %d · ID %d %s", len(visible), activeID, state))
	}
	refresh := func() {
		ids, err := filter(list, search.Text(), activeID)
		if err != nil {
			status.SetText(err.Error())
			return
		}
		visible = ids
		showStatus()
	}
	search.SetOnChange(refresh)
	list.SetOnChange(func() {
		if i := list.SelectedIndex(); i >= 0 {
			activeID = visible[i]
		} else {
			activeID = 0
		}
		showStatus()
	})
	refresh()
	return form.Run()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
