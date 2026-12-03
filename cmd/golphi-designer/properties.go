package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/NetMoose/Golphi/forms"
)

// The inspector uses one option per line. Quoting unusual labels makes the
// representation reversible without making ordinary labels look like code.
func formatItemLines(items []string) string {
	display := make([]string, len(items))
	for i, item := range items {
		display[i] = item
		if item == "" || strings.HasPrefix(item, "\"") || strings.ContainsAny(item, "\r\n") {
			display[i] = strconv.Quote(item)
		}
	}
	return strings.Join(display, "\n")
}

func parseItemLines(text string) ([]string, error) {
	if text == "" {
		return nil, nil
	}
	items := strings.Split(text, "\n")
	for i, item := range items {
		if strings.HasPrefix(item, "\"") {
			value, err := strconv.Unquote(item)
			if err != nil {
				return nil, fmt.Errorf("пункт %d: некорректная строка в кавычках", i+1)
			}
			items[i] = value
		}
	}
	return items, nil
}

func applyControlProperties(c *forms.Control, value, multiline string, checked bool) error {
	switch c.Kind {
	case "CheckBox":
		c.Text = value
		if c.Checked != nil || checked {
			c.Checked = &checked
		}
	case "Memo":
		c.Text = multiline
	case "OpenDialog", "SaveDialog":
		patterns, err := parseItemLines(multiline)
		if err != nil {
			return err
		}
		c.Text, c.Patterns = value, patterns
	case "ComboBox", "ListBox":
		items, err := parseItemLines(multiline)
		if err != nil {
			return err
		}
		var selection *int
		if index := strings.TrimSpace(value); index != "" {
			n, err := strconv.Atoi(index)
			if err != nil {
				return fmt.Errorf("индекс выбора должен быть целым числом")
			}
			selection = &n
		}
		c.Items, c.SelectedIndex = items, selection
	default:
		c.Text = value
	}
	return nil
}
