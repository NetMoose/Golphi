package main

import (
	"fmt"
	"os"

	"example.com/notes/internal/forms"
	"github.com/NetMoose/Golphi/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	f, err := forms.NewMainForm()
	if err != nil {
		return err
	}

	app := ui.NewApplication()
	app.SetMainForm(f.Form)
	// Connect your event handlers here. Use app.Show to open modeless forms.
	return app.Run()
}
