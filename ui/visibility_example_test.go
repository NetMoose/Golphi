package ui_test

import (
	"fmt"

	"github.com/NetMoose/Golphi/ui"
)

func ExampleControl_SetVisible() {
	form := ui.NewForm()
	defer form.Destroy()
	panel := ui.NewPanel(form)
	field := ui.NewEdit(form)
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	must(panel.SetVisible(false))
	must(panel.SetParent(form))
	must(field.SetParent(panel))
	fmt.Println(panel.Visible(), field.Visible(), field.ZIndex())

	showPanel := func() error {
		if err := field.SetVisible(false); err != nil {
			return err
		}
		return panel.SetVisible(true)
	}
	must(showPanel())
	fmt.Println(panel.Visible(), field.Visible(), field.ZIndex())
	// Output:
	// false true 0
	// true false 0
}
