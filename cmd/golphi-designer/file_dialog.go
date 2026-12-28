package main

import (
	"fmt"
	"path/filepath"

	"github.com/NetMoose/Golphi/ui"
)

func (w *window) refreshFileName() {
	switch {
	case w.project != nil:
		w.fileName.SetText(w.currentProjectName())
	case w.savedPath == "":
		w.fileName.SetText("Форма ещё не сохранена")
	default:
		w.fileName.SetText(filepath.Base(w.savedPath))
	}
}

func (w *window) saveCurrent(afterSave func()) {
	if w.project != nil || afterSave != nil {
		if err := w.applyPendingInspector(); err != nil {
			w.report(err, "")
			return
		}
	}
	if w.project != nil {
		if err := w.refreshInspector(); err != nil {
			w.report(err, "")
			return
		}
		if w.surface.Scene != nil {
			w.surface.Redraw()
		}
		err := w.saveProject()
		w.report(err, "Проект и формы сохранены.")
		if err == nil && afterSave != nil {
			afterSave()
		}
		return
	}
	if w.savedPath == "" {
		w.chooseFormFile(true, afterSave)
		return
	}
	w.saveForm(w.savedPath, afterSave)
}

func (w *window) saveForm(path string, afterSave func()) {
	err := w.save(path)
	if err == nil {
		w.refreshFileName()
	}
	w.report(err, "Форма сохранена.")
	if err == nil && afterSave != nil {
		afterSave()
	}
}

func (w *window) chooseFormFile(save bool, afterSave func()) {
	initial := w.savedPath
	if initial == "" {
		var err error
		initial, err = absoluteFormPath(defaultPath)
		if err != nil {
			w.report(err, "")
			return
		}
	}
	if !save && w.project != nil {
		initial = w.project.path
	}
	options := ui.FileDialogOptions{
		Title: "Открыть форму или проект", InitialPath: initial,
		FilterName: "Формы и проекты Golphi (*.json)",
		Patterns:   []string{"*.json", "*.JSON"},
	}
	if save {
		options.Title = "Сохранить форму"
	}
	w.chooseFile(save, options, func(path string) {
		if save {
			w.saveForm(path, afterSave)
			return
		}
		// Check the target before asking about changes to the current document.
		var candidate editor
		if err := candidate.load(path); err != nil {
			w.report(err, "")
			return
		}
		w.beforeLeaving(func() {
			w.projectChanged(w.load(path), fmt.Sprintf("Открыт %s.", filepath.Base(path)))
		})
	})
}

func (w *window) chooseFile(save bool, options ui.FileDialogOptions, selected func(string)) {
	choose := w.form.OpenFileDialog
	if save {
		choose = w.form.SaveFileDialog
	}
	err := choose(options, func(path string, err error) {
		if err != nil {
			w.report(err, "")
		} else if path != "" {
			selected(path)
		}
	})
	if err != nil {
		w.report(err, "")
	}
}
