// Modeless forms share the same application loop on GTK4 and Win32.
package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/NetMoose/Golphi/ui"
)

func main() {
	app := ui.NewApplication()
	mainForm := ui.NewForm()
	mainForm.SetTitle("Golphi — Main")
	mainForm.SetClientSize(460, 220)
	app.SetMainForm(mainForm)

	status := ui.NewLabel(mainForm)
	status.SetBounds(16, 164, 428, 36)
	status.SetText("Open Settings and try both windows.")
	must(status.SetParent(mainForm))

	var settings *ui.Form
	addButton(mainForm, 16, "Open Settings", func() {
		if settings == nil || settings.Destroyed() {
			settings = newSettings(status)
		}
		if err := app.Show(settings); err != nil {
			status.SetText(err.Error())
		}
	})

	closeAllowed := true
	addButton(mainForm, 62, "Toggle permission to exit", func() {
		closeAllowed = !closeAllowed
		if closeAllowed {
			status.SetText("Main window may close.")
		} else {
			status.SetText("Main window will refuse to close.")
		}
	})
	mainForm.SetOnCloseQuery(func() bool {
		if !closeAllowed {
			status.SetText("Close canceled by the main window.")
		}
		return closeAllowed
	})

	addButton(mainForm, 108, "Hide both windows for 3 seconds", func() {
		if settings != nil && !settings.Destroyed() {
			if err := settings.Hide(); err != nil {
				status.SetText(err.Error())
				return
			}
		}
		if err := mainForm.Hide(); err != nil {
			status.SetText(err.Error())
			return
		}
		time.AfterFunc(3*time.Second, func() {
			// A timer goroutine can request work on the still-active UI loop.
			err := ui.Post(func() {
				if err := app.Show(mainForm); err != nil {
					status.SetText(err.Error())
					return
				}
				status.SetText("Main window restored by Post.")
			})
			if err != nil && !errors.Is(err, ui.ErrNotRunning) {
				fmt.Fprintln(os.Stderr, "Cannot queue window restore:", err)
			}
		})
	})

	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newSettings(status *ui.Label) *ui.Form {
	form := ui.NewForm()
	form.SetTitle("Golphi — Settings")
	form.SetClientSize(460, 220)

	name := ui.NewEdit(form)
	name.SetBounds(16, 16, 428, 32)
	name.SetText("Edit this text and hide the window")
	must(name.SetParent(form))

	addButton(form, 62, "Hide Settings", func() {
		if err := form.Hide(); err != nil {
			status.SetText(err.Error())
		}
	})
	closeAllowed := true
	addButton(form, 108, "Toggle permission to close Settings", func() {
		closeAllowed = !closeAllowed
		if closeAllowed {
			status.SetText("Settings may close.")
		} else {
			status.SetText("Settings will refuse to close.")
		}
	})
	form.SetOnCloseQuery(func() bool {
		if !closeAllowed {
			status.SetText("Close canceled by Settings.")
		} else {
			status.SetText("Settings closed. Open it again for a new form.")
		}
		return closeAllowed
	})
	return form
}

func addButton(form *ui.Form, y int, title string, handler func()) {
	button := ui.NewButton(form)
	button.SetBounds(16, y, 428, 36)
	button.SetText(title)
	button.SetOnClick(handler)
	must(button.SetParent(form))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
