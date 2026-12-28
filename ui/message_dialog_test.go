package ui

import (
	"errors"
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

func TestMessageDialogChoices(t *testing.T) {
	for buttons, choices := range map[MessageButtons][]DialogResult{
		OK: {DialogOK}, OKCancel: {DialogOK, DialogCancel}, YesNo: {DialogYes, DialogNo},
		YesNoCancel: {DialogYes, DialogNo, DialogCancel}, SaveDiscardCancel: {DialogSave, DialogDiscard, DialogCancel},
	} {
		if !slices.Equal(messageChoices[buttons], choices) {
			t.Fatalf("incorrect choices for %d", buttons)
		}
		for result := DialogResult(0); result <= DialogDiscard+1; result++ {
			o := MessageDialogOptions{Buttons: buttons, DefaultButton: result}
			if (o.Validate() == nil) != (result == 0 || slices.Contains(choices, result)) {
				t.Fatalf("unexpected validation for %+v", o)
			}
		}
	}
	for _, o := range []MessageDialogOptions{{Buttons: 255}, {Kind: 255}, {Title: "\x00"}, {Message: "\xff"}, {Detail: "\x00"}} {
		if o.Validate() == nil {
			t.Fatalf("accepted invalid options %+v", o)
		}
	}
}

type messageDriver struct {
	runFake
	launchErr error
	done      func(DialogResult, error)
}

func (d *messageDriver) ShowMessage(peer backend.Peer, o backend.MessageOptions, done func(DialogResult, error)) error {
	require(peer == 1 && o.DefaultButton == DialogYes && o.Kind == MessageWarning && o.Message == "Continue?")
	d.done = done
	return d.launchErr
}

func init()                                  { extraScenarios["message-dialog"] = messageDialogScenario }
func TestMessageDialogDelivery(t *testing.T) { runGraphScenario(t, "message-dialog") }

func messageDialogScenario() {
	d := new(messageDriver)
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	dialog := NewMessageDialog(f)
	o := MessageDialogOptions{Message: "Continue?", Kind: MessageWarning, Buttons: YesNo}
	dialog.SetOptions(o)
	require(dialog.Owner() == f && dialog.Parent() == nil && dialog.Options() == o)
	d.loop = func() {
		r := f.runtime.(*application)
		require(len(d.configs) == 1 && dialog.Show(nil) != nil)
		unexpected := func(DialogResult, error) { panic("unexpected completion") }
		d.launchErr = errors.New("cannot start")
		require(dialog.Show(unexpected) == d.launchErr)
		d.done(DialogYes, nil)
		d.launchErr = nil
		completed := 0
		failure := errors.New("completion failed")
		r.call(func() {
			require(dialog.Show(func(result DialogResult, err error) {
				require(result == 0 && err == failure)
				completed++
			}) == nil)
			d.done(0, failure)
			d.done(DialogYes, nil)
			require(completed == 0)
		})
		require(r.dispatch() == nil && completed == 1)
		require(dialog.Show(unexpected) == nil)
		d.done(DialogNo, nil)
		dialog.Destroy()
		require(r.dispatch() == nil)
		expectPanic(func() { dialog.Options() })
	}
	require(f.Run() == nil)
}
