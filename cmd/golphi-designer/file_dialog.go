package main

import (
	"path/filepath"

	"github.com/NetMoose/Golphi/ui"
)

func (w *window) refreshFileName() {
	if w.savedPath == "" {
		w.fileName.SetText("Форма ещё не сохранена")
		return
	}
	w.fileName.SetText(filepath.Base(w.savedPath))
}

func (w *window) saveForm(path string) {
	err := w.save(path)
	if err == nil {
		w.refreshFileName()
	}
	w.report(err, "Форма сохранена.")
}

func (w *window) chooseFormFile(save bool) {
	initial := w.savedPath
	if initial == "" {
		var err error
		initial, err = absoluteFormPath(defaultPath)
		if err != nil {
			w.report(err, "")
			return
		}
	}
	options := ui.FileDialogOptions{
		InitialPath: initial,
		FilterName:  "Формы Golphi (*.json)",
		Patterns:    []string{"*.json", "*.JSON"},
	}
	choose := w.form.OpenFileDialog
	options.Title = "Открыть форму"
	if save {
		choose = w.form.SaveFileDialog
		options.Title = "Сохранить форму"
	}
	err := choose(options, func(path string, err error) {
		if err != nil {
			w.report(err, "")
			return
		}
		if path == "" {
			return
		}
		if save {
			w.saveForm(path)
			return
		}
		err = w.load(path)
		if err == nil {
			w.refreshFileName()
		}
		w.update(err, "Форма открыта.")
	})
	if err != nil {
		w.report(err, "")
	}
}
