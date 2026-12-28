package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/designerproject"
	"github.com/NetMoose/Golphi/internal/layout"
)

const (
	canvasPadding = 12
	handleSize    = 10
)

type editor struct {
	minimum   bool
	doc       *forms.Document
	selected  string
	view      viewport
	drag      dragOperation
	savedPath string
	savedForm []byte
	project   *projectSession
}

type viewport struct {
	scale float64
	page  image.Rectangle
}

type dragOperation struct {
	start  image.Point
	bounds image.Rectangle
	resize bool
	active bool
	scale  float64
}

type shape struct {
	id, label    string
	bounds, clip image.Rectangle
}

func newDocument() *forms.Document {
	return &forms.Document{Version: 1, Title: "Новая форма", Width: 480, Height: 320}
}

func (e *editor) setDocument(doc *forms.Document) {
	e.minimum = false
	e.doc = doc
	e.selected = ""
	e.view = viewport{}
	e.drag = dragOperation{}
	e.savedPath = ""
	e.savedForm = nil
}

func absoluteFormPath(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("не удалось найти домашний каталог: %w", err)
		}
		path = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(path, "~"), "/"))
	}
	return filepath.Abs(path)
}

func (e *editor) load(path string) error {
	path, err := absoluteFormPath(path)
	if err != nil {
		return err
	}
	if filepath.Base(path) == designerproject.Filename {
		return e.openProject(path)
	}
	doc, err := readForm(path)
	if err != nil {
		return err
	}
	draft, err := openedDraft(doc)
	if err != nil {
		return err
	}
	e.project = nil
	e.setDocument(draft.doc)
	e.savedPath, e.savedForm = path, draft.saved
	return nil
}

func readForm(path string) (*forms.Document, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return forms.Read(file)
}

func (e *editor) save(path string) error {
	if path == "" {
		return errors.New("укажите путь к файлу формы")
	}
	path, err := absoluteFormPath(path)
	if err != nil {
		return err
	}
	if filepath.Base(path) == designerproject.Filename {
		return fmt.Errorf("%s предназначен для файла проекта", designerproject.Filename)
	}
	snapshot, err := json.Marshal(e.doc)
	if err != nil {
		return err
	}
	if err := writeForm(path, e.doc); err != nil {
		return err
	}
	e.savedPath, e.savedForm = path, snapshot
	return nil
}

func (e *editor) scaffoldPath(path string) (string, error) {
	if e.savedPath == "" {
		return "", errors.New("сначала сохраните форму")
	}
	path, err := absoluteFormPath(path)
	if err != nil {
		return "", err
	}
	if project := standaloneProject(path); project != "" {
		return "", fmt.Errorf("для генерации откройте проект %s", project)
	}
	current, err := json.Marshal(e.doc)
	if err != nil {
		return "", err
	}
	if path != e.savedPath || !bytes.Equal(current, e.savedForm) {
		return "", errors.New("сначала сохраните форму")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("откройте или сохраните форму заново: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("для генерации нужен обычный файл формы")
	}
	saved, err := readForm(path)
	if err != nil {
		return "", fmt.Errorf("откройте или сохраните форму заново: %w", err)
	}
	snapshot, err := json.Marshal(saved)
	if err != nil {
		return "", err
	}
	if !bytes.Equal(snapshot, e.savedForm) {
		return "", errors.New("файл формы изменился: откройте или сохраните его заново")
	}
	return path, nil
}

func standaloneProject(path string) string {
	dir := filepath.Dir(path)
	if project := projectForSourceDir(dir); project != "" {
		return project
	}
	// A symlinked path can also name a source in a project.
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return projectForSourceDir(filepath.Dir(real))
	}
	return ""
}

func projectForSourceDir(sourceDir string) string {
	root := filepath.Dir(filepath.Dir(sourceDir))
	if filepath.Join(root, filepath.FromSlash(designerproject.SourceDir)) != sourceDir {
		return ""
	}
	manifest := filepath.Join(root, designerproject.Filename)
	if _, err := os.Lstat(manifest); err == nil {
		return manifest
	}
	return ""
}

func writeForm(path string, doc *forms.Document) error {
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		return fmt.Errorf("имя файла формы должно заканчиваться на .json")
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".golphi-form-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := doc.Write(file)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

func (e *editor) controlIndex(id string) int {
	for i := range e.doc.Controls {
		if e.doc.Controls[i].ID == id {
			return i
		}
	}
	return -1
}

// Traverse the document so a clipped or obscured control remains editable.
func (e *editor) selectRelative(delta int) {
	total := len(e.doc.Controls) + 1
	next := (e.controlIndex(e.selected) + 1 + delta + total) % total
	e.selected = ""
	if next != 0 {
		e.selected = e.doc.Controls[next-1].ID
	}
	e.drag.active = false
}

func (e *editor) add(kind string) {
	var code [4]byte
	var id string
	for {
		rand.Read(code[:])
		id = fmt.Sprintf("%s_%x", strings.ToLower(kind), code)
		if e.controlIndex(id) < 0 {
			break
		}
	}
	c := forms.Control{ID: id, Kind: kind}
	if !forms.IsDialog(kind) {
		c.X, c.Y, c.Width, c.Height = 16, 16, 120, 32
		if i := e.controlIndex(e.selected); i >= 0 && e.doc.Controls[i].Kind == "Panel" {
			c.Parent = e.selected
		}
	}
	switch kind {
	case "MessageDialog":
		e.doc.Version = forms.CurrentVersion
		c.Message = "Сообщение"
	case "Panel":
		c.Width, c.Height = 200, 125
	case "Button":
		c.Text = "Кнопка"
	case "Label":
		c.Text = "Подпись"
	case "CheckBox":
		c.Text = "Флажок"
	case "ComboBox":
		c.Width, c.Height = 148, 36
	case "ListBox":
		c.Width, c.Height = 148, 96
	case "Memo":
		c.Width, c.Height = 176, 88
	}
	e.doc.Controls = append(e.doc.Controls, c)
	e.doc.AssignGoNames()
	e.selected = id
	e.drag.active = false
}

func (e *editor) removeSelected() {
	if e.selected == "" {
		return
	}
	children := make(map[string][]string)
	for _, c := range e.doc.Controls {
		children[c.Parent] = append(children[c.Parent], c.ID)
	}
	remove := map[string]bool{}
	stack := []string{e.selected}
	for len(stack) > 0 {
		last := len(stack) - 1
		id := stack[last]
		stack = append(stack[:last], children[id]...)
		remove[id] = true
	}

	keep := e.doc.Controls[:0]
	for _, c := range e.doc.Controls {
		if !remove[c.ID] {
			keep = append(keep, c)
		}
	}
	clear(e.doc.Controls[len(keep):])
	e.doc.Controls = keep
	e.selected = ""
	e.drag.active = false
}

func (v viewport) toScreen(p image.Point) image.Point {
	return v.page.Min.Add(image.Pt(int(math.Round(float64(p.X)*v.scale)), int(math.Round(float64(p.Y)*v.scale))))
}

func (v viewport) rect(r image.Rectangle) image.Rectangle {
	return image.Rectangle{Min: v.toScreen(r.Min), Max: v.toScreen(r.Max)}
}

func (e *editor) client() image.Point {
	if m := e.doc.MinClientSize; e.minimum && m != nil {
		return image.Pt(m.Width, m.Height)
	}
	return image.Pt(e.doc.Width, e.doc.Height)
}

func (e *editor) scene(width, height int) []shape {
	pad := image.Pt(canvasPadding, canvasPadding)
	w, h := max(width-2*pad.X, 1), max(height-2*pad.Y, 1)
	scale := min(float64(w)/float64(e.doc.Width), float64(h)/float64(e.doc.Height), 1)
	e.view = viewport{scale: scale, page: image.Rectangle{Min: pad}}
	e.view.page.Max = e.view.toScreen(e.client())
	return e.shapes()
}

func (e *editor) shapes() []shape {
	if e.view.scale == 0 {
		return nil
	}
	byPosition := []shape{{label: e.doc.Title, bounds: e.view.page, clip: e.view.page}}
	e.walkLayout(func(c forms.Control, box, clip image.Rectangle) {
		label := canvasLabel(c)
		if !box.In(clip) {
			label = "⚠ " + label
		}
		byPosition = append(byPosition, shape{id: c.ID, label: label, bounds: e.view.rect(box), clip: e.view.rect(clip)})
	})
	return byPosition
}

// walkLayout counts clipped controls in logical units even before the first
// paint. An optional visitor receives the controls visible on the canvas.
func (e *editor) walkLayout(visit func(forms.Control, image.Rectangle, image.Rectangle)) int {
	children := make(map[string][]forms.Control)
	for _, c := range e.doc.Controls {
		if !forms.IsDialog(c.Kind) {
			children[c.Parent] = append(children[c.Parent], c)
		}
	}
	var walk func(string, image.Point, image.Rectangle, image.Point, image.Point)
	clipped := 0
	walk = func(parent string, origin image.Point, clip image.Rectangle, baseSize, size image.Point) {
		for _, c := range children[parent] {
			flags, _ := c.AnchorFlags() // the model contains only validated controls
			r := layout.Resolve(backend.Bounds{X: c.X, Y: c.Y, Width: c.Width, Height: c.Height}, baseSize.X, baseSize.Y, size.X, size.Y, layout.Anchors(flags))
			pos := origin.Add(image.Pt(r.X, r.Y))
			box := image.Rectangle{Min: pos, Max: pos.Add(image.Pt(r.Width, r.Height))}
			visible := box.Intersect(clip)
			if box != visible {
				clipped++
			}
			if visit != nil && !visible.Empty() {
				visit(c, box, clip)
			}
			walk(c.ID, pos, visible, image.Pt(c.Width, c.Height), box.Size())
		}
	}
	walk("", image.Point{}, image.Rectangle{Max: e.client()}, image.Pt(e.doc.Width, e.doc.Height), e.client())
	return clipped
}

func canvasLabel(c forms.Control) string {
	label := c.Kind
	value := c.Text
	switch c.Kind {
	case "CheckBox":
		if c.Checked != nil && *c.Checked {
			label += " [x]"
		} else {
			label += " [ ]"
		}
	case "ComboBox", "ListBox":
		if c.SelectedIndex == nil {
			return label + " — без выбора"
		}
		index := *c.SelectedIndex
		label += fmt.Sprintf(" [%d]", index)
		if index >= 0 && index < len(c.Items) {
			value = c.Items[index]
		}
	}
	line, _, _ := strings.Cut(value, "\n")
	if line != "" {
		label += ": " + line
	}
	return label
}

func (e *editor) startDrag(p image.Point) {
	e.drag = dragOperation{}
	previous := e.selected
	e.selected = ""
	shapes := e.shapes()
	for i := len(shapes) - 1; i >= 0; i-- {
		box := shapes[i]
		if box.id == "" || !p.In(box.bounds.Intersect(box.clip)) {
			continue
		}
		e.selected = box.id
		if e.minimum {
			return
		}
		c := e.doc.Controls[e.controlIndex(box.id)]
		handle := image.Rectangle{Min: box.bounds.Max.Sub(image.Pt(handleSize, handleSize)), Max: box.bounds.Max}
		e.drag = dragOperation{
			start:  p,
			bounds: image.Rect(c.X, c.Y, c.X+c.Width, c.Y+c.Height),
			active: true,
			resize: box.id == previous && p.In(handle),
			scale:  e.view.scale,
		}
		return
	}
}

func (e *editor) moveDrag(p image.Point) {
	if !e.drag.active {
		return
	}
	start := e.drag.bounds
	delta := p.Sub(e.drag.start)
	x := int(math.Round(float64(delta.X) / e.drag.scale))
	y := int(math.Round(float64(delta.Y) / e.drag.scale))
	c := &e.doc.Controls[e.controlIndex(e.selected)]
	if e.drag.resize {
		c.Width = min(max(1, start.Dx()+x), math.MaxInt32)
		c.Height = min(max(1, start.Dy()+y), math.MaxInt32)
	} else {
		c.X = min(max(0, start.Min.X+x), math.MaxInt32)
		c.Y = min(max(0, start.Min.Y+y), math.MaxInt32)
	}
}

func (e *editor) endDrag(p image.Point) {
	e.moveDrag(p)
	e.drag.active = false
}
