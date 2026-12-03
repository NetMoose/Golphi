// Designer Hello demonstrates connecting ordinary Go handlers to an editable form.
package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

//go:embed hello.form.json
var defaultForm []byte

func main() {
	path := flag.String("form", "", "load this form instead of the bundled example")
	flag.Parse()
	if err := run(*path); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(path string) error {
	var input io.Reader = bytes.NewReader(defaultForm)
	if path != "" {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		input = file
	}
	doc, err := forms.Read(input)
	if err != nil {
		return err
	}
	form, controls, err := doc.Build()
	if err != nil {
		return err
	}

	// Copy the component IDs from the designer's inspector.
	name, ok := controls["name"].(*ui.Edit)
	if !ok {
		return fmt.Errorf("форма должна содержать Edit с ID %q", "name")
	}
	greet, ok := controls["greet"].(*ui.Button)
	if !ok {
		return fmt.Errorf("форма должна содержать Button с ID %q", "greet")
	}
	result, ok := controls["result"].(*ui.Label)
	if !ok {
		return fmt.Errorf("форма должна содержать Label с ID %q", "result")
	}

	greet.SetOnClick(func() {
		text := strings.TrimSpace(name.Text())
		if text == "" {
			text = "мир"
		}
		result.SetText("Привет, " + text + "!")
	})
	return form.Run()
}
