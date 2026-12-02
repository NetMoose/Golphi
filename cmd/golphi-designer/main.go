package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/internal/designersurface"
	"github.com/NetMoose/Golphi/internal/formscaffold"
	"github.com/NetMoose/Golphi/ui"
)

const defaultPath = "main.form.json"

type window struct {
	editor
	form                                           *ui.Form
	id, goName, parent, caption, geometry          *ui.Edit
	fileName                                       *ui.Label
	selection, captionLabel, geometryLabel, status *ui.Label
	parentLabel, resizeHint                        *ui.Label
	extendedLabel                                  *ui.Label
	multiline                                      *ui.Memo
	checked                                        *ui.CheckBox
	dialogs                                        *ui.ListBox
	dialogIDs                                      []string
	surface                                        designersurface.Surface
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	w := window{editor: editor{doc: newDocument()}}
	switch len(args) {
	case 0:
	case 1:
		if err := w.load(args[0]); err != nil {
			return fmt.Errorf("открыть %q: %w", args[0], err)
		}
	default:
		return fmt.Errorf("использование: golphi-designer [файл.form.json]")
	}

	form := ui.NewForm()
	w.form = form
	form.SetTitle("Golphi — редактор формы")
	form.SetClientSize(1008, 690)
	w.build(form)
	w.refreshFileName()
	if err := w.refreshInspector(); err != nil {
		return err
	}
	w.report(nil, "Выберите контрол на палитре или откройте файл формы.")

	canvas := ui.NewPanel(form)
	canvas.SetBounds(126, 62, 614, 524)
	if err := canvas.SetParent(form); err != nil {
		return err
	}
	w.surface.Scene = w.layout
	w.surface.DragStart = func(x, y int) {
		w.startDrag(image.Pt(x, y))
		if err := w.refreshInspector(); err != nil {
			w.report(err, "")
		}
	}
	w.surface.DragMove = func(x, y int) { w.moveDrag(image.Pt(x, y)) }
	w.surface.DragEnd = func(x, y int) {
		w.endDrag(image.Pt(x, y))
		if err := w.refreshInspector(); err != nil {
			w.report(err, "")
		}
	}
	if err := designersurface.Attach(canvas, &w.surface); err != nil {
		return err
	}
	return form.Run()
}

func (w *window) build(form *ui.Form) {
	button(form, 10, 10, 100, "Новая", func() {
		w.setDocument(newDocument())
		w.refreshFileName()
		w.update(nil, "Создана пустая форма.")
	})
	button(form, 118, 10, 106, "Открыть", func() {
		w.chooseFormFile(false)
	})
	button(form, 232, 10, 130, "Сохранить", func() {
		if w.savedPath == "" {
			w.chooseFormFile(true)
			return
		}
		w.saveForm(w.savedPath)
	})
	button(form, 370, 10, 158, "Сохранить как…", func() {
		w.chooseFormFile(true)
	})
	w.fileName = label(form, 536, 14, 462, "")

	label(form, 10, 63, 106, "Палитра")
	for i, kind := range forms.Kinds() {
		button(form, 10, 96+i*41, 106, kind, func() {
			w.add(kind)
			w.update(nil, "Контрол добавлен.")
		})
	}
	label(form, 540, 586, 200, "Файловые диалоги")
	w.dialogs = ui.NewListBox(form)
	w.dialogs.SetBounds(540, 612, 200, 52)
	w.dialogs.SetOnChange(func() {
		w.selected = ""
		if i := w.dialogs.SelectedIndex(); i >= 0 && i < len(w.dialogIDs) {
			w.selected = w.dialogIDs[i]
		}
		w.drag.active = false
		w.update(nil, "")
	})
	button(form, 126, 603, 188, "Создать Go-каркас", func() {
		w.generateScaffold(true)
	})
	button(form, 326, 603, 206, "Обновить привязки", func() {
		w.generateScaffold(false)
	})
	w.status = label(form, 10, 664, 728, "")

	const x, width = 754, 244
	button(form, x, 63, 54, "‹", func() {
		w.selectRelative(-1)
		w.update(nil, "")
	})
	w.selection = label(form, x+58, 68, 128, "")
	button(form, x+190, 63, 54, "›", func() {
		w.selectRelative(1)
		w.update(nil, "")
	})
	label(form, x, 101, width, "ID компонента")
	w.id = edit(form, x, 126, width)
	w.id.SetOnChange(func() { w.id.SetText(w.selected) })
	label(form, x, 160, width, "Имя в Go")
	w.goName = edit(form, x, 186, width)
	w.parentLabel = label(form, x, 221, width, "ID родителя (пусто — форма)")
	w.parent = edit(form, x, 247, width)
	w.captionLabel = label(form, x, 286, width, "")
	w.caption = edit(form, x, 311, width)
	w.geometryLabel = label(form, x, 356, width, "")
	w.geometry = edit(form, x, 381, width)
	button(form, x, 431, width, "Применить свойства", func() {
		err := w.applyInspector()
		if err != nil {
			w.report(err, "")
			return
		}
		w.update(nil, "Свойства применены.")
	})
	button(form, x, 476, width, "Удалить выбранный", func() {
		if w.selected == "" {
			w.report(nil, "Выберите контрол для удаления.")
			return
		}
		w.removeSelected()
		w.update(nil, "Контрол удалён.")
	})
	w.extendedLabel = label(form, x, 517, width, "")
	w.multiline = ui.NewMemo(form)
	w.multiline.SetBounds(x, 545, width, 91)
	w.checked = ui.NewCheckBox(form)
	w.checked.SetText("Отмечено при запуске")
	w.checked.SetBounds(x, 515, width, 34)
	w.resizeHint = label(form, x, 648, width, "Угол рамки меняет размер.")
}

func (w *window) layout(width, height int) []designersurface.Box {
	shapes := w.scene(width, height)
	boxes := make([]designersurface.Box, 0, len(shapes))
	for _, s := range shapes {
		clip := surfaceRect(s.clip)
		boxes = append(boxes, designersurface.Box{
			Rect: surfaceRect(s.bounds), Clip: &clip,
			Label: s.label, Selected: s.id != "" && s.id == w.selected,
		})
	}
	return boxes
}

func surfaceRect(r image.Rectangle) designersurface.Rect {
	return designersurface.Rect{X: r.Min.X, Y: r.Min.Y, Width: r.Dx(), Height: r.Dy()}
}

func (w *window) refreshInspector() error {
	if err := w.refreshDialogs(); err != nil {
		return err
	}
	i := w.controlIndex(w.selected)
	fileDialog := i >= 0 && forms.IsFileDialog(w.doc.Controls[i].Kind)
	if err := w.attachGeometryEditors(!fileDialog); err != nil {
		return err
	}
	if i >= 0 {
		c := w.doc.Controls[i]
		w.selection.SetText(c.Kind)
		w.id.SetText(c.ID)
		w.goName.SetText(c.GoName)
		if fileDialog {
			w.captionLabel.SetText("Заголовок диалога")
			w.caption.SetText(c.Text)
			return w.refreshExtended(c)
		}
		w.parent.SetText(c.Parent)
		w.captionLabel.SetText("Текст")
		if c.Kind != "Memo" {
			w.caption.SetText(c.Text)
		}
		w.geometryLabel.SetText("X   Y   Ширина   Высота")
		w.geometry.SetText(fmt.Sprintf("%d %d %d %d", c.X, c.Y, c.Width, c.Height))
		return w.refreshExtended(c)
	}
	w.selection.SetText("Форма")
	w.id.SetText("")
	w.goName.SetText("")
	w.parent.SetText("")
	w.captionLabel.SetText("Заголовок формы")
	w.caption.SetText(w.doc.Title)
	w.geometryLabel.SetText("Ширина   Высота")
	w.geometry.SetText(fmt.Sprintf("%d %d", w.doc.Width, w.doc.Height))
	return w.refreshExtended(forms.Control{})
}

func (w *window) refreshDialogs() error {
	var ids, labels []string
	selected := -1
	for _, c := range w.doc.Controls {
		if forms.IsFileDialog(c.Kind) {
			if c.ID == w.selected {
				selected = len(ids)
			}
			ids = append(ids, c.ID)
			labels = append(labels, fmt.Sprintf("%s (%s)", c.GoName, c.Kind))
		}
	}
	if w.dialogs.SelectedIndex() != selected || !slices.Equal(w.dialogs.Items(), labels) {
		if err := w.dialogs.SetParent(nil); err != nil {
			return err
		}
		w.dialogs.SetItems(labels)
		if err := w.dialogs.SetSelectedIndex(selected); err != nil {
			return err
		}
	}
	if err := w.dialogs.SetParent(w.form); err != nil {
		return err
	}
	w.dialogIDs = ids
	return nil
}

func (w *window) attachGeometryEditors(show bool) error {
	var parent ui.Container
	if show {
		parent = w.form
	}
	for _, c := range []interface{ SetParent(ui.Container) error }{
		w.parentLabel, w.parent, w.geometryLabel, w.geometry, w.resizeHint,
	} {
		if err := c.SetParent(parent); err != nil {
			return err
		}
	}
	return nil
}

func (w *window) refreshExtended(c forms.Control) error {
	var memoParent, checkParent ui.Container
	var multiline, label string
	switch c.Kind {
	case "CheckBox":
		checkParent = w.form
		want := c.Checked != nil && *c.Checked
		if w.checked.Checked() != want {
			// A CheckBox can prepare its value before Run or while detached.
			if err := w.checked.SetParent(nil); err != nil {
				return err
			}
			w.checked.SetChecked(want)
		}
	case "Memo":
		memoParent = w.form
		multiline = c.Text
		label = "Начальный текст"
		w.captionLabel.SetText("Текст — в поле ниже")
		w.caption.SetText("")
	case "OpenDialog", "SaveDialog":
		memoParent = w.form
		multiline = formatItemLines(c.Patterns)
		label = "Шаблоны (по одному в строке)"
	case "ComboBox", "ListBox":
		memoParent = w.form
		multiline = formatItemLines(c.Items)
		label = "Пункты (по одному в строке)"
		w.captionLabel.SetText("Индекс с нуля (пусто — без выбора)")
		value := ""
		if c.SelectedIndex != nil {
			value = strconv.Itoa(*c.SelectedIndex)
		}
		w.caption.SetText(value)
	default:
		label = "‹ / › выбирают любой контрол."
	}
	w.extendedLabel.SetText(label)
	// Hide the outgoing editor before showing its replacement in the same area.
	if checkParent == nil {
		if err := w.checked.SetParent(nil); err != nil {
			return err
		}
	}
	if memoParent != nil {
		w.multiline.SetText(multiline)
	}
	if err := w.multiline.SetParent(memoParent); err != nil {
		return err
	}
	if checkParent != nil {
		return w.checked.SetParent(checkParent)
	}
	return nil
}

func (w *window) applyInspector() error {
	next, err := w.inspectedDocument()
	if err != nil {
		return err
	}
	w.doc = next
	w.drag.active = false
	return nil
}

func (w *window) inspectedDocument() (*forms.Document, error) {
	next := *w.doc
	i := w.controlIndex(w.selected)
	if i < 0 {
		value, err := parseGeometry(w.geometry.Text(), 2)
		if err != nil {
			return nil, err
		}
		next.Title = w.caption.Text()
		next.Width, next.Height = value[0], value[1]
	} else {
		next.Controls = append([]forms.Control(nil), next.Controls...)
		c := &next.Controls[i]
		if !forms.IsFileDialog(c.Kind) {
			value, err := parseGeometry(w.geometry.Text(), 4)
			if err != nil {
				return nil, err
			}
			c.Parent = w.parent.Text()
			c.X, c.Y, c.Width, c.Height = value[0], value[1], value[2], value[3]
		}
		c.GoName = w.goName.Text()
		if err := applyControlProperties(c, w.caption.Text(), w.multiline.Text(), w.checked.Checked()); err != nil {
			return nil, err
		}
	}
	if err := next.Validate(); err != nil {
		return nil, err
	}
	if err := next.ValidateGoNames(); err != nil {
		return nil, err
	}
	return &next, nil
}

func (w *window) generateScaffold(createMain bool) {
	path, err := w.scaffoldPath(w.savedPath)
	if err != nil {
		w.report(err, "")
		return
	}
	next, err := w.inspectedDocument()
	if err != nil {
		w.report(fmt.Errorf("сначала примените свойства и сохраните форму: %w", err), "")
		return
	}
	draft, err := json.Marshal(next)
	if err != nil {
		w.report(err, "")
		return
	}
	if !bytes.Equal(draft, w.savedForm) {
		w.report(errors.New("сначала примените свойства и сохраните форму"), "")
		return
	}
	result, err := formscaffold.Generate(path, createMain)
	if err != nil {
		if result.BindingsPath != "" {
			err = fmt.Errorf("привязки %s записаны: %w", filepath.Base(result.BindingsPath), err)
		}
		w.report(err, "")
		return
	}
	switch {
	case result.MainCreated:
		w.report(nil, "Записаны "+filepath.Base(result.BindingsPath)+" и main.go.")
	case createMain:
		w.report(nil, "Привязки записаны. Существующий main.go сохранён.")
	default:
		w.report(nil, "Привязки обновлены: "+filepath.Base(result.BindingsPath))
	}
}

func parseGeometry(text string, count int) ([]int, error) {
	fields := strings.Fields(text)
	if len(fields) != count {
		return nil, fmt.Errorf("укажите %d целых значений через пробел", count)
	}
	values := make([]int, 0, count)
	for _, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil {
			return nil, fmt.Errorf("некорректное число %q", field)
		}
		values = append(values, n)
	}
	return values, nil
}

func (w *window) update(err error, status string) {
	if err == nil {
		err = w.refreshInspector()
		w.surface.Redraw()
	}
	w.report(err, status)
}

func (w *window) report(err error, status string) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		runes := []rune(strings.ReplaceAll(err.Error(), "\n", " "))
		if len(runes) > 78 {
			runes = append(runes[:77], '…')
		}
		status = "Ошибка: " + string(runes)
	}
	w.status.SetText(status)
}

func button(form *ui.Form, x, y, width int, caption string, click func()) {
	c := ui.NewButton(form)
	c.SetText(caption)
	c.SetOnClick(click)
	place(form, c, x, y, width, 34)
}

func label(form *ui.Form, x, y, width int, text string) *ui.Label {
	c := ui.NewLabel(form)
	c.SetText(text)
	place(form, c, x, y, width, 26)
	return c
}

func edit(form *ui.Form, x, y, width int) *ui.Edit {
	c := ui.NewEdit(form)
	place(form, c, x, y, width, 34)
	return c
}

func place(form *ui.Form, c interface {
	SetBounds(x, y, width, height int)
	SetParent(ui.Container) error
}, x, y, width, height int) {
	c.SetBounds(x, y, width, height)
	if err := c.SetParent(form); err != nil {
		panic(err)
	}
}
