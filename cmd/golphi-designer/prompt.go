package main

import (
	"bytes"
	"encoding/json"

	"github.com/NetMoose/Golphi/ui"
)

func (w *window) action(do func()) func() {
	return func() {
		if w.prompt == nil {
			do()
		}
	}
}

func (w *window) showPrompt(prompt *ui.Form) {
	prompt.SetOnCloseQuery(func() bool {
		w.prompt = nil
		return true
	})
	w.prompt = prompt
	if err := w.app.Show(prompt); err != nil {
		w.closePrompt(prompt)
		w.report(err, "")
	}
}

func (w *window) closePrompt(prompt *ui.Form) {
	w.prompt = nil
	prompt.Destroy()
}

func (w *window) askText(title, message, value, accept string, completed func(string)) {
	prompt := ui.NewForm()
	prompt.SetTitle(title)
	prompt.SetClientSize(540, 144)
	label(prompt, 12, 12, 516, message)
	input := edit(prompt, 12, 46, 516)
	input.SetText(value)
	button(prompt, 204, 96, 156, accept, func() {
		value := input.Text()
		w.closePrompt(prompt)
		completed(value)
	})
	button(prompt, 372, 96, 156, "Отмена", func() { w.closePrompt(prompt) })
	w.showPrompt(prompt)
}

func (w *window) askDecision(title, message string, discard bool, completed func(editDecision)) {
	prompt := ui.NewForm()
	prompt.SetTitle(title)
	prompt.SetClientSize(540, 102)
	label(prompt, 12, 12, 516, message)
	finish := func(decision editDecision) func() {
		return func() {
			w.closePrompt(prompt)
			completed(decision)
		}
	}
	button(prompt, 12, 52, 164, "Сохранить", finish(saveEdits))
	if discard {
		button(prompt, 188, 52, 164, "Отбросить правки", finish(discardEdits))
	}
	button(prompt, 364, 52, 164, "Отмена", finish(cancelEdits))
	w.showPrompt(prompt)
}

func (w *window) showErrorDetails() {
	prompt := ui.NewForm()
	prompt.SetTitle("Подробности ошибки")
	prompt.SetClientSize(660, 268)
	details := ui.NewMemo(prompt)
	details.SetText(w.fullError)
	place(prompt, details, 12, 12, 636, 198)
	button(prompt, 492, 222, 156, "Закрыть", func() { w.closePrompt(prompt) })
	w.showPrompt(prompt)
}

func (w *window) hasInspectorEdits() bool {
	next, err := w.editedDocument()
	if err != nil {
		return true
	}
	draft, err := json.Marshal(next)
	if err != nil {
		return true
	}
	current, err := json.Marshal(w.doc)
	return err != nil || !bytes.Equal(current, draft)
}

func (w *window) applyPendingInspector() error {
	if !w.hasInspectorEdits() {
		return nil
	}
	return w.applyInspector()
}

func (w *window) beforeLeaving(continueAction func()) {
	if !w.dirty() && !w.hasInspectorEdits() {
		continueAction()
		return
	}
	w.askDecision("Несохранённые изменения", "Сохранить изменения перед выходом из документа?", true, func(decision editDecision) {
		switch decision {
		case saveEdits:
			w.saveCurrent(continueAction)
		case discardEdits:
			continueAction()
		}
	})
}

func (w *window) queryClose() bool {
	if w.closing {
		return true
	}
	if w.prompt != nil || w.closePromptPending {
		return false
	}
	if !w.dirty() && !w.hasInspectorEdits() {
		return true
	}
	// Showing another form must wait until the exit query has been vetoed.
	w.closePromptPending = true
	if err := ui.Post(func() {
		w.closePromptPending = false
		if w.prompt != nil || w.form.Destroyed() {
			return
		}
		w.beforeLeaving(func() {
			w.closing = true
			_, err := w.form.Close()
			w.closing = false
			if err != nil {
				w.report(err, "")
			}
		})
	}); err != nil {
		w.closePromptPending = false
		w.report(err, "")
	}
	return false
}
