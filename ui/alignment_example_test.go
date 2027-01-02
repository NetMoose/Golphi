package ui_test

import (
	"errors"
	"fmt"

	"github.com/NetMoose/Golphi/ui"
)

func ExampleControl_SetAlign() {
	form := ui.NewForm()
	defer form.Destroy()
	form.SetClientSize(800, 600)
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	must(form.SetPadding(16, 16, 16, 16))

	header, sidebar, body := ui.NewPanel(form), ui.NewPanel(form), ui.NewPanel(form)
	must(header.SetParent(form))
	must(header.SetAlign(ui.AlignTop))
	must(header.SetHeight(48))
	must(sidebar.SetParent(form))
	must(sidebar.SetAlign(ui.AlignLeft))
	must(sidebar.SetWidth(200))
	must(body.SetParent(form))
	must(body.SetAlign(ui.AlignClient))

	fmt.Println(errors.Is(sidebar.SetHeight(100), ui.ErrLayoutManaged))
	fmt.Println(header.Bounds())
	fmt.Println(sidebar.Bounds())
	fmt.Println(body.Bounds())
	// Output:
	// true
	// 16 16 768 48
	// 16 64 200 520
	// 216 64 568 520
}
