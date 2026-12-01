package main

import (
	"fmt"
	"image"
	"os"
	"strconv"
	"strings"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/internal/designersurface"
	"github.com/NetMoose/Golphi/ui"
)

const defaultPath = "main.form.json"

type window struct {
	editor
	path, id, parent, caption, geometry            *ui.Edit
	selection, captionLabel, geometryLabel, status *ui.Label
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
	path := defaultPath
	switch len(args) {
	case 0:
	case 1:
		path = args[0]
		if err := w.load(path); err != nil {
			return fmt.Errorf("открыть %q: %w", path, err)
		}
	default:
		return fmt.Errorf("использование: golphi-designer [файл.form.json]")
	}

	form := ui.NewForm()
	form.SetTitle("Golphi — редактор формы")
	form.SetClientSize(1008, 644)
	w.build(form)
	w.path.SetText(path)
	w.refreshInspector()
	w.report(nil, "Выберите контрол на палитре или откройте файл формы.")

	canvas := ui.NewPanel(form)
	canvas.SetBounds(126, 62, 614, 524)
	if err := canvas.SetParent(form); err != nil {
		return err
	}
	w.surface.Scene = w.layout
	w.surface.DragStart = func(x, y int) {
		w.startDrag(image.Pt(x, y))
		w.refreshInspector()
	}
	w.surface.DragMove = func(x, y int) { w.moveDrag(image.Pt(x, y)) }
	w.surface.DragEnd = func(x, y int) {
		w.endDrag(image.Pt(x, y))
		w.refreshInspector()
	}
	if err := designersurface.Attach(canvas, &w.surface); err != nil {
		return err
	}
	return form.Run()
}

func (w *window) build(form *ui.Form) {
	button(form, 10, 10, 100, "Новая", func() {
		w.setDocument(newDocument())
		w.path.SetText(defaultPath)
		w.update(nil, "Создана пустая форма.")
	})
	button(form, 118, 10, 106, "Открыть", func() {
		err := w.load(w.path.Text())
		w.update(err, "Форма открыта.")
	})
	button(form, 232, 10, 130, "Сохранить", func() {
		err := writeForm(w.path.Text(), w.doc)
		w.report(err, "Форма сохранена.")
	})
	w.path = edit(form, 370, 10, 628)

	label(form, 10, 63, 106, "Палитра")
	for i, kind := range forms.Kinds() {
		button(form, 10, 96+i*41, 106, kind, func() {
			w.add(kind)
			w.update(nil, "Контрол добавлен.")
		})
	}
	w.status = label(form, 10, 603, 988, "")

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
	label(form, x, 101, width, "ID (для Go)")
	w.id = edit(form, x, 126, width)
	w.id.SetOnChange(func() { w.id.SetText(w.selected) })
	label(form, x, 171, width, "ID родителя (пусто — форма)")
	w.parent = edit(form, x, 196, width)
	w.captionLabel = label(form, x, 241, width, "")
	w.caption = edit(form, x, 266, width)
	w.geometryLabel = label(form, x, 311, width, "")
	w.geometry = edit(form, x, 336, width)
	button(form, x, 386, width, "Применить свойства", func() {
		err := w.applyInspector()
		if err != nil {
			w.report(err, "")
			return
		}
		w.update(nil, "Свойства применены.")
	})
	button(form, x, 431, width, "Удалить выбранный", func() {
		if w.selected == "" {
			w.report(nil, "Выберите контрол для удаления.")
			return
		}
		w.removeSelected()
		w.update(nil, "Контрол удалён.")
	})
	label(form, x, 480, width, "Угол рамки меняет размер.")
	label(form, x, 510, width, "Щелчок по фону выбирает форму.")
	label(form, x, 540, width, "‹ / › выбирают любой контрол.")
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

func (w *window) refreshInspector() {
	if i := w.controlIndex(w.selected); i >= 0 {
		c := w.doc.Controls[i]
		w.selection.SetText(c.Kind)
		w.id.SetText(c.ID)
		w.parent.SetText(c.Parent)
		w.captionLabel.SetText("Текст")
		w.caption.SetText(c.Text)
		w.geometryLabel.SetText("X   Y   Ширина   Высота")
		w.geometry.SetText(fmt.Sprintf("%d %d %d %d", c.X, c.Y, c.Width, c.Height))
		return
	}
	w.selection.SetText("Форма")
	w.id.SetText("")
	w.parent.SetText("")
	w.captionLabel.SetText("Заголовок формы")
	w.caption.SetText(w.doc.Title)
	w.geometryLabel.SetText("Ширина   Высота")
	w.geometry.SetText(fmt.Sprintf("%d %d", w.doc.Width, w.doc.Height))
}

func (w *window) applyInspector() error {
	next := *w.doc
	i := w.controlIndex(w.selected)
	count := 2
	if i >= 0 {
		count = 4
	}
	value, err := parseGeometry(w.geometry.Text(), count)
	if err != nil {
		return err
	}
	if i < 0 {
		next.Title = w.caption.Text()
		next.Width, next.Height = value[0], value[1]
	} else {
		next.Controls = append([]forms.Control(nil), next.Controls...)
		c := &next.Controls[i]
		c.Parent = w.parent.Text()
		c.Text = w.caption.Text()
		c.X, c.Y, c.Width, c.Height = value[0], value[1], value[2], value[3]
	}
	if err := next.Validate(); err != nil {
		return err
	}
	w.doc = &next
	w.drag.active = false
	return nil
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
		w.refreshInspector()
		w.surface.Redraw()
	}
	w.report(err, status)
}

func (w *window) report(err error, status string) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		runes := []rune(strings.ReplaceAll(err.Error(), "\n", " "))
		if len(runes) > 102 {
			runes = append(runes[:101], '…')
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
