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
	if len(os.Args) > 2 {
		return fmt.Errorf("usage: notes [collection.json]")
	}
	var path string
	if len(os.Args) == 2 {
		path = os.Args[1]
	}
	if _, err := newEditor(f, path); err != nil {
		return err
	}
	return app.Run()
}
