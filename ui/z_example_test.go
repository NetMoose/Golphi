package ui_test

import (
	"fmt"

	"github.com/NetMoose/Golphi/ui"
)

func ExampleControl_BringToFront() {
	form := ui.NewForm()
	defer form.Destroy()
	editor, preview := ui.NewPanel(form), ui.NewPanel(form)
	field, hint := ui.NewEdit(form), ui.NewLabel(form)
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	must(editor.SetParent(form))
	must(preview.SetParent(form))
	must(field.SetParent(editor))
	must(hint.SetParent(editor))

	raiseEditor := func() error {
		if err := field.BringToFront(); err != nil {
			return err
		}
		return editor.BringToFront()
	}
	must(field.BringToFront())
	fmt.Println(form.Control(1) == preview, editor.Control(1) == field)
	must(field.SendToBack())
	must(raiseEditor())
	fmt.Println(form.Control(1) == editor, editor.Control(1) == field)
	// Output:
	// true true
	// true true
}
