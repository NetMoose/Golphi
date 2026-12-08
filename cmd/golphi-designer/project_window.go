package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/NetMoose/Golphi/internal/designerproject"
	"github.com/NetMoose/Golphi/ui"
)

func (w *window) buildProjectPanel() {
	const x, width = 1016, 248

	button(w.form, x, 10, width, "Новый проект…", w.action(w.chooseModule))
	w.projectPanel = ui.NewPanel(w.form)
	w.projectPanel.SetBounds(x, 58, width, 594)
	label(w.projectPanel, 0, 0, width, "Формы проекта")
	w.projectList = ui.NewListBox(w.projectPanel)
	place(w.projectPanel, w.projectList, 0, 28, width, 300)
	w.projectList.SetOnChange(func() {
		i := w.projectList.SelectedIndex()
		if w.prompt != nil || i < 0 {
			w.report(w.refreshProjectList(), "")
			return
		}
		if err := w.applyPendingInspector(); err != nil {
			w.report(errors.Join(err, w.refreshProjectList()), "")
			return
		}
		w.selectProjectForm(i)
		w.projectChanged(nil, "")
	})
	button(w.projectPanel, 0, 338, width, "Добавить форму…", w.action(w.askNewProjectForm))
	button(w.projectPanel, 0, 380, width, "Импортировать JSON…", w.action(w.chooseImport))
	button(w.projectPanel, 0, 422, width, "Переименовать в Go…", w.action(w.askRenameProjectForm))
	button(w.projectPanel, 0, 464, width, "Назначить главной", w.action(func() {
		w.makeProjectFormMain()
		w.report(w.refreshProjectList(), "Главная форма назначена.")
	}))
	button(w.projectPanel, 0, 506, width, "Исключить из проекта", w.action(w.askExcludeProjectForm))
}

func (w *window) refreshProjectList() error {
	p := w.project
	if p == nil {
		return errors.Join(w.projectPanel.SetParent(nil), w.saveAs.SetParent(w.form))
	}
	if err := w.saveAs.SetParent(nil); err != nil {
		return err
	}
	names := make([]string, len(p.manifest.Forms))
	for i, entry := range p.manifest.Forms {
		names[i] = entry.GoName
		if entry.GoName == p.manifest.MainForm {
			names[i] += " (главная)"
		}
	}
	if w.projectList.SelectedIndex() != p.active || !slices.Equal(names, w.projectList.Items()) {
		if err := w.projectList.SetParent(nil); err != nil {
			return err
		}
		w.projectList.SetItems(names)
		if err := w.projectList.SetSelectedIndex(p.active); err != nil {
			return err
		}
	}
	if err := w.projectList.SetParent(w.projectPanel); err != nil {
		return err
	}
	return w.projectPanel.SetParent(w.form)
}

func (w *window) projectChanged(err error, status string) {
	if err == nil {
		err = w.refreshProjectList()
		w.refreshFileName()
	}
	w.update(err, status)
}

func (w *window) chooseModule() {
	initial, err := absoluteFormPath("go.mod")
	if err != nil {
		w.report(err, "")
		return
	}
	options := ui.FileDialogOptions{
		Title: "Выберите go.mod для проекта", InitialPath: initial,
		FilterName: "Файл модуля Go", Patterns: []string{"go.mod"},
	}
	w.chooseFile(false, options, func(path string) {
		root := filepath.Dir(path)
		if filepath.Base(path) != "go.mod" {
			w.report(errors.New("выберите файл go.mod"), "")
			return
		}
		w.askText("Новый проект", "Имя команды в каталоге cmd", suggestCommand(root), "Создать", func(command string) {
			w.beforeLeaving(func() {
				w.projectChanged(w.createProject(root, command), "Создан проект с главной формой.")
			})
		})
	})
}

func suggestCommand(root string) string {
	name := filepath.Base(root)
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, name)
}

func (w *window) askNewProjectForm() {
	initial := w.project.availableGoName("NewForm")
	w.askText("Новая форма проекта", "Экспортируемое имя типа Go", initial, "Добавить", func(name string) {
		if err := w.applyPendingInspector(); err != nil {
			w.report(err, "")
			return
		}
		stem := strings.TrimSuffix(name, "Form")
		if stem == "" {
			stem = name
		}
		w.projectChanged(w.createProjectForm(strings.ToLower(stem), name), "Форма добавлена в проект.")
	})
}

func (w *window) askRenameProjectForm() {
	p := w.project
	w.askText("Имя формы в Go", "Экспортируемое имя типа Go", p.manifest.Forms[p.active].GoName, "Переименовать", func(name string) {
		w.report(errors.Join(w.renameProjectForm(name), w.refreshProjectList()), "Имя типа изменено.")
	})
}

func (w *window) chooseImport() {
	options := ui.FileDialogOptions{
		Title: "Импортировать форму", InitialPath: w.savedPath,
		FilterName: "Формы Golphi (*.json)", Patterns: []string{"*.json", "*.JSON"},
	}
	w.chooseFile(false, options, func(path string) { w.importProjectFile(path, "") })
}

func (w *window) importProjectFile(path, stem string) {
	if err := w.applyPendingInspector(); err != nil {
		w.report(err, "")
		return
	}
	err := w.importProjectForm(path, stem)
	var conflict *importConflict
	if errors.As(err, &conflict) {
		w.askText("Имя копии формы", conflict.Error(), conflict.stem+"-2", "Импортировать", func(name string) {
			if name == "" {
				w.report(errors.New("укажите новое имя файла"), "")
				return
			}
			w.importProjectFile(path, strings.TrimSuffix(name, ".form.json"))
		})
		return
	}
	w.projectChanged(err, "Форма импортирована.")
}

func (w *window) askExcludeProjectForm() {
	if err := w.canExcludeProjectForm(); err != nil {
		w.report(err, "")
		return
	}
	if w.hasInspectorEdits() || w.activeDraft().dirty() {
		w.askDecision("Исключение формы", "Сохранить изменения формы перед исключением?", true, w.finishExclusion)
		return
	}
	w.finishExclusion(discardEdits)
}

func (w *window) finishExclusion(decision editDecision) {
	if decision == cancelEdits {
		return
	}
	if decision == saveEdits {
		if err := w.applyPendingInspector(); err != nil {
			w.report(err, "")
			return
		}
	}
	w.projectChanged(w.excludeProjectForm(decision), "Форма исключена. Файл JSON сохранён.")
}

func (w *window) requestProjectGeneration(createMain bool) {
	if w.dirty() || w.hasInspectorEdits() {
		w.askDecision("Генерация проекта", "Сохранить правки проекта и форм перед генерацией?", false, func(decision editDecision) {
			if decision == saveEdits {
				w.generateSavedProject(createMain)
			}
		})
		return
	}
	w.generateSavedProject(createMain)
}

func (w *window) generateSavedProject(createMain bool) {
	if err := w.applyPendingInspector(); err != nil {
		w.report(err, "")
		return
	}
	result, err := w.generateProject(createMain, saveEdits)
	if err != nil && len(result.BindingsPaths) > 0 {
		err = fmt.Errorf("записаны привязки %s: %w", baseNames(result.BindingsPaths), err)
	}
	status := fmt.Sprintf("Файлов привязок записано: %d.", len(result.BindingsPaths))
	if result.MainCreated {
		status += " Создан main.go."
	} else if createMain {
		status += " Существующая точка входа сохранена."
	}
	if result.EmbedCreated {
		status += " Создан embed.go."
	}
	w.report(err, status)
	if len(result.RemovedPaths) > 0 {
		w.showRemovedBindings(result.RemovedPaths)
	}
}

func baseNames(paths []string) string {
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = filepath.Base(path)
	}
	return strings.Join(names, ", ")
}

func (w *window) showRemovedBindings(paths []string) {
	prompt := ui.NewForm()
	prompt.SetTitle("Удалённые привязки")
	prompt.SetClientSize(540, 270)
	label(prompt, 12, 12, 516, "Проверьте вызовы удалённых конструкторов в Go-коде.")
	list := ui.NewListBox(prompt)
	items := make([]string, len(paths))
	for i, path := range paths {
		items[i] = filepath.Base(path)
	}
	list.SetItems(items)
	place(prompt, list, 12, 42, 516, 168)
	button(prompt, 380, 222, 148, "Закрыть", func() { w.closePrompt(prompt) })
	w.showPrompt(prompt)
}

func (w *window) currentProjectName() string {
	if w.project == nil {
		return ""
	}
	return designerproject.Filename + " · " + w.project.manifest.Command + " · " + filepath.Base(w.savedPath)
}
