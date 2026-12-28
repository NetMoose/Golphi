package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

var errPreview = errors.New("для изменения состава формы вернитесь к исходному размеру")

var edges = [...]struct {
	name, title string
	flag        ui.Anchors
}{
	{"left", "Слева", ui.AnchorLeft},
	{"top", "Сверху", ui.AnchorTop},
	{"right", "Справа", ui.AnchorRight},
	{"bottom", "Снизу", ui.AnchorBottom},
}

type layoutInspector struct {
	toggle                    *ui.Button
	dimensions                *ui.Label
	formLayout, controlLayout *ui.Panel
	resizable                 *ui.CheckBox
	minWidth, minHeight       *ui.Edit
	anchors                   [len(edges)]*ui.CheckBox
}

func (w *window) buildLayoutInspector() {
	w.toggle = button(w.form, 126, 60, 220, "Минимальный размер", w.action(func() {
		if w.hasInspectorEdits() {
			w.report(errors.New("сначала примените свойства"), "")
			return
		}
		w.minimum = !w.minimum
		w.drag.active = false
		w.update(nil, "")
	}))
	w.dimensions = label(w.form, 356, 64, 384, "")
	w.formLayout = ui.NewPanel(w.form)
	w.formLayout.SetBounds(126, 100, 614, 36)
	w.resizable = ui.NewCheckBox(w.formLayout)
	w.resizable.SetText("Изменять размер")
	place(w.formLayout, w.resizable, 0, 0, 180, 34)
	label(w.formLayout, 188, 4, 230, "Мин. ширина и высота")
	w.minWidth = edit(w.formLayout, 420, 0, 90)
	w.minHeight = edit(w.formLayout, 520, 0, 90)
	w.controlLayout = ui.NewPanel(w.form)
	w.controlLayout.SetBounds(126, 100, 614, 36)
	label(w.controlLayout, 0, 4, 106, "Привязки")
	for i, edge := range edges {
		check := ui.NewCheckBox(w.controlLayout)
		check.SetText(edge.title)
		place(w.controlLayout, check, 108+i*126, 0, 122, 34)
		w.anchors[i] = check
	}
}

// SetChecked is preparation-only. Detach the group before synchronizing
// checkboxes, and never attach both groups to the same strip at once.
func (w *window) refreshLayout(index int, dialog bool) error {
	var parent ui.Container
	if w.doc.MinClientSize != nil {
		parent = w.form
	}
	if err := w.toggle.SetParent(parent); err != nil {
		return err
	}
	size := w.client()
	mode := "Исходный размер"
	target := "Минимальный размер"
	if w.minimum {
		mode, target = target, mode
	}
	w.toggle.SetText(target)
	summary := fmt.Sprintf("%s • %d × %d", mode, size.X, size.Y)
	if n := w.walkLayout(nil); n > 0 {
		summary += fmt.Sprintf(" • Обрезано: %d", n)
	}
	w.dimensions.SetText(summary)
	if err := w.formLayout.SetParent(nil); err != nil {
		return err
	}
	if err := w.controlLayout.SetParent(nil); err != nil {
		return err
	}
	if w.minimum || dialog {
		return nil
	}
	if index < 0 {
		w.resizable.SetChecked(w.doc.Resizable)
		width, height := "", ""
		if m := w.doc.MinClientSize; m != nil {
			width, height = strconv.Itoa(m.Width), strconv.Itoa(m.Height)
		}
		w.minWidth.SetText(width)
		w.minHeight.SetText(height)
		return w.formLayout.SetParent(w.form)
	}
	flags, err := w.doc.Controls[index].AnchorFlags()
	if err != nil {
		return err
	}
	for i, edge := range edges {
		w.anchors[i].SetChecked(flags&edge.flag != 0)
	}
	return w.controlLayout.SetParent(w.form)
}

func (w *window) readFormLayout(doc *forms.Document) error {
	doc.Resizable = w.resizable.Checked()
	doc.MinClientSize = nil
	width, height := strings.TrimSpace(w.minWidth.Text()), strings.TrimSpace(w.minHeight.Text())
	if width != "" || height != "" {
		x, errX := strconv.Atoi(width)
		y, errY := strconv.Atoi(height)
		if errX != nil || errY != nil || x <= 0 || y <= 0 || x > doc.Width || y > doc.Height {
			return errors.New("укажите обе положительные величины минимума в пределах размера формы")
		}
		doc.MinClientSize = &forms.ClientSize{Width: x, Height: y}
	}
	if doc.Resizable || doc.MinClientSize != nil {
		doc.Version = forms.CurrentVersion
	}
	return nil
}

// Preserve omitted fields and the original order when nothing changed.
func (w *window) readEdges(c *forms.Control) bool {
	old, _ := c.AnchorFlags()
	var flags ui.Anchors
	names := make([]string, 0, len(edges))
	for i, edge := range edges {
		if w.anchors[i].Checked() {
			flags |= edge.flag
			names = append(names, edge.name)
		}
	}
	if flags == old {
		return false
	}
	c.Anchors = names
	return true
}
