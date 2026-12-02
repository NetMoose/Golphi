// Designer Notes demonstrates four additional GTK4 form controls.
package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

//go:embed notes.form.json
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
	data := defaultForm
	if path != "" {
		var err error
		data, err = os.ReadFile(path)
		if err != nil {
			return err
		}
	}
	doc, err := forms.Read(bytes.NewReader(data))
	if err != nil {
		return err
	}
	form, controls, err := doc.Build()
	if err != nil {
		return err
	}
	includeText, a := controls["includeText"].(*ui.CheckBox)
	category, b := controls["category"].(*ui.ComboBox)
	priority, c := controls["priority"].(*ui.ListBox)
	body, d := controls["body"].(*ui.Memo)
	summary, e := controls["summary"].(*ui.Label)
	if !(a && b && c && d && e) {
		return fmt.Errorf("форма должна содержать контролы includeText, category, priority, body и summary соответствующих типов")
	}
	update := func() {
		text := fmt.Sprintf("Категория: %s. Приоритет: %s.",
			choice(category.Items(), category.SelectedIndex()), choice(priority.Items(), priority.SelectedIndex()))
		if includeText.Checked() {
			text += fmt.Sprintf(" Строк: %d.", strings.Count(body.Text(), "\n")+1)
		}
		summary.SetText(text)
	}

	includeText.SetOnChange(update)
	category.SetOnChange(update)
	priority.SetOnChange(update)
	body.SetOnChange(update)
	update()
	return form.Run()
}

func choice(items []string, index int) string {
	if index < 0 || index >= len(items) {
		return "не выбран"
	}
	return items[index]
}
