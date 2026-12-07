// This example adds behaviour to two forms from the Golphi designer.
package main

import (
	"fmt"
	"os"

	"example.com/golphi/designer-project/internal/forms"
	"github.com/NetMoose/Golphi/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	app := ui.NewApplication()
	mainForm, err := forms.NewMainForm()
	if err != nil {
		return err
	}
	app.SetMainForm(mainForm.Form)

	var settings *forms.SettingsForm
	mainForm.OpenSettings.SetOnClick(func() {
		if settings == nil || settings.Destroyed() {
			secondary, err := forms.NewSettingsForm()
			if err != nil {
				mainForm.Status.SetText(err.Error())
				return
			}
			settings = secondary
			settings.Name.SetOnChange(func() {
				mainForm.Status.SetText(settings.Name.Text())
			})
		}
		if err := app.Show(settings.Form); err != nil {
			mainForm.Status.SetText(err.Error())
		}
	})
	return app.Run()
}
