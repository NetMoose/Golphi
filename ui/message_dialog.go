package ui

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/uithread"
)

var ErrMessageDialogUnsupported = errors.New("ui: native message dialogs are not supported by this backend")

type MessageKind = backend.MessageKind

const (
	MessageInfo     = backend.MessageInfo
	MessageWarning  = backend.MessageWarning
	MessageError    = backend.MessageError
	MessageQuestion = backend.MessageQuestion
)

type DialogResult = backend.DialogResult

const (
	DialogOK      = backend.DialogOK
	DialogCancel  = backend.DialogCancel
	DialogYes     = backend.DialogYes
	DialogNo      = backend.DialogNo
	DialogSave    = backend.DialogSave
	DialogDiscard = backend.DialogDiscard
)

type MessageButtons uint8

const (
	OK MessageButtons = iota
	OKCancel
	YesNo
	YesNoCancel
	SaveDiscardCancel
)

var messageChoices = [...][]DialogResult{
	OK:                {DialogOK},
	OKCancel:          {DialogOK, DialogCancel},
	YesNo:             {DialogYes, DialogNo},
	YesNoCancel:       {DialogYes, DialogNo, DialogCancel},
	SaveDiscardCancel: {DialogSave, DialogDiscard, DialogCancel},
}

type MessageDialogOptions struct {
	Title, Message, Detail string
	Kind                   MessageKind
	Buttons                MessageButtons
	DefaultButton          DialogResult // zero selects the first button
}

func (o MessageDialogOptions) Validate() error {
	if o.Kind > MessageQuestion || int(o.Buttons) >= len(messageChoices) {
		return errors.New("ui: invalid message kind or buttons")
	}
	if o.DefaultButton != 0 && !slices.Contains(messageChoices[o.Buttons], o.DefaultButton) {
		return errors.New("ui: default button must belong to the message dialog")
	}
	for _, s := range []string{o.Title, o.Message, o.Detail} {
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return errors.New("ui: invalid message dialog text")
		}
	}
	return nil
}

// MessageDialog stores the options for a form-owned nonvisual component.
type MessageDialog struct {
	component
	options MessageDialogOptions
}

func NewMessageDialog(owner *Form) *MessageDialog {
	d := &MessageDialog{}
	d.init(owner, 0)
	return d
}

func (d *MessageDialog) SetOptions(options MessageDialogOptions) {
	d.guardAlive()
	guardPreparationThread()
	d.options = options
}

func (d *MessageDialog) Options() MessageDialogOptions {
	d.guardAlive()
	guardPreparationThread()
	return d.options
}

// Show uses the current options. Destroying the component suppresses delivery.
func (d *MessageDialog) Show(done func(DialogResult, error)) error {
	d.guardAlive()
	if !uithread.IsUI() {
		return errors.New("ui: message dialog requires the UI thread")
	}
	if done == nil {
		return errors.New("ui: message dialog requires a completion callback")
	}
	return d.owner.(*Form).MessageDialog(d.options, func(result DialogResult, err error) {
		if !d.Destroyed() {
			done(result, err)
		}
	})
}

// MessageDialog starts a modal dialog without blocking the UI thread. On
// success done runs later on that thread unless the owner closes or Run stops.
// Escape and window dismissal return DialogCancel for every button set.
func (f *Form) MessageDialog(o MessageDialogOptions, done func(DialogResult, error)) error {
	f.guardAlive()
	r, peer, err := f.runningForm("message dialog")
	if err != nil {
		return err
	}
	if done == nil {
		return errors.New("ui: message dialog requires a completion callback")
	}
	if err := o.Validate(); err != nil {
		return err
	}
	d, ok := r.driver.(backend.Messenger)
	if !ok {
		return ErrMessageDialogUnsupported
	}
	choices := messageChoices[o.Buttons]
	if o.DefaultButton == 0 {
		o.DefaultButton = choices[0]
	}
	options := backend.MessageOptions{Title: o.Title, Message: o.Message, Detail: o.Detail, Kind: o.Kind, Choices: choices, DefaultButton: o.DefaultButton}
	pending := true
	err = d.ShowMessage(peer, options, func(result DialogResult, err error) {
		if !pending || !r.eventsRunning() {
			return
		}
		pending = false
		r.enqueueEvent(func() bool {
			if done == nil || f.Destroyed() || f.closing || !r.eventsRunning() {
				return false
			}
			r.call(func() { done(result, err) })
			return true
		})
	})
	if err != nil {
		done = nil
		pending = false
	}
	return err
}
