package main

import (
	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
)

type messageInspector struct {
	choices, body, defaultChoice *ui.Panel
	kind, buttons, defaultButton *ui.ComboBox
	message                      *ui.Memo
}

func (w *window) buildMessageInspector() {
	m := &w.messageInspector
	m.choices = ui.NewPanel(w.form)
	m.choices.SetBounds(126, 100, 614, 36)
	label(m.choices, 0, 4, 44, "Вид")
	m.kind = ui.NewComboBox(m.choices)
	m.kind.SetItems([]string{ui.MessageInfo: "MessageInfo", ui.MessageWarning: "MessageWarning", ui.MessageError: "MessageError", ui.MessageQuestion: "MessageQuestion"})
	place(m.choices, m.kind, 46, 0, 208, 36)
	label(m.choices, 268, 4, 74, "Кнопки")
	m.buttons = ui.NewComboBox(m.choices)
	m.buttons.SetItems([]string{ui.OK: "OK", ui.OKCancel: "OKCancel", ui.YesNo: "YesNo", ui.YesNoCancel: "YesNoCancel", ui.SaveDiscardCancel: "SaveDiscardCancel"})
	place(m.choices, m.buttons, 346, 0, 266, 36)

	m.body = ui.NewPanel(w.form)
	m.body.SetBounds(754, 220, 244, 66)
	label(m.body, 0, 0, 244, "Сообщение")
	m.message = ui.NewMemo(m.body)
	place(m.body, m.message, 0, 26, 244, 40)

	m.defaultChoice = ui.NewPanel(w.form)
	m.defaultChoice.SetBounds(754, 355, 244, 68)
	label(m.defaultChoice, 0, 0, 244, "Кнопка по умолчанию")
	m.defaultButton = ui.NewComboBox(m.defaultChoice)
	m.defaultButton.SetItems([]string{0: "Первая в наборе", ui.DialogOK: "DialogOK", ui.DialogCancel: "DialogCancel", ui.DialogYes: "DialogYes", ui.DialogNo: "DialogNo", ui.DialogSave: "DialogSave", ui.DialogDiscard: "DialogDiscard"})
	place(m.defaultChoice, m.defaultButton, 0, 26, 244, 36)
}

func (w *window) refreshMessage(c forms.Control) error {
	m := &w.messageInspector
	// Prepare combo boxes while their panels are detached.
	for _, p := range []*ui.Panel{m.choices, m.body, m.defaultChoice} {
		if err := p.SetParent(nil); err != nil {
			return err
		}
	}
	if c.Kind != "MessageDialog" {
		return nil
	}
	m.message.SetText(c.Message)
	if err := m.kind.SetSelectedIndex(int(c.MessageKind)); err != nil {
		return err
	}
	if err := m.buttons.SetSelectedIndex(int(c.Buttons)); err != nil {
		return err
	}
	if err := m.defaultButton.SetSelectedIndex(int(c.DefaultButton)); err != nil {
		return err
	}
	for _, p := range []*ui.Panel{m.choices, m.body, m.defaultChoice} {
		if err := p.SetParent(w.form); err != nil {
			return err
		}
	}
	return nil
}

func (m *messageInspector) readMessage(c *forms.Control) {
	c.Message = m.message.Text()
	c.MessageKind = ui.MessageKind(m.kind.SelectedIndex())
	c.Buttons = ui.MessageButtons(m.buttons.SelectedIndex())
	c.DefaultButton = ui.DialogResult(m.defaultButton.SelectedIndex())
}
