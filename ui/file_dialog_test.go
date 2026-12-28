package ui

import (
	"slices"
	"testing"

	"github.com/NetMoose/Golphi/internal/backend"
)

type dialogDriver struct {
	runFake
	peer backend.Peer
	save bool
	opts backend.FileDialogOptions
	done func(string, error)
}

func (d *dialogDriver) ChooseFile(peer backend.Peer, save bool, opts backend.FileDialogOptions, done func(string, error)) error {
	d.peer, d.save, d.opts, d.done = peer, save, opts, done
	return nil
}

func init() {
	extraScenarios["file-dialog-components"] = fileDialogScenario
	extraScenarios["file-dialog-modeless-owner"] = fileDialogModelessOwnerScenario
}

func TestFileDialogComponents(t *testing.T) {
	runGraphScenario(t, "file-dialog-components")
}

func fileDialogScenario() {
	d := &dialogDriver{}
	newDriver = func() backend.Driver { return d }
	f := NewForm()
	open := NewOpenDialog(f)
	save := NewSaveDialog(f)
	for _, dialog := range []Component{open, save} {
		require(dialog.Owner() == f && dialog.Parent() == nil)
	}
	patterns := []string{"*.txt"}
	open.SetOptions(FileDialogOptions{Title: "Open report", Patterns: patterns})
	patterns[0] = "*.json"
	save.SetOptions(FileDialogOptions{Title: "Save report"})
	d.loop = func() {
		require(len(d.configs) == 1)
		wrongThread := make(chan error)
		go func() { wrongThread <- open.Show(func(string, error) {}) }()
		require(<-wrongThread == errFileDialogThread)
		require(open.Show(nil) != nil)
		require(d.done == nil)
		completed := false
		require(open.Show(func(path string, err error) {
			completed = path == "report.txt" && err == nil
		}) == nil)
		require(d.peer == 1 && !d.save && d.opts.Title == "Open report" && slices.Equal(d.opts.Patterns, []string{"*.txt"}))
		d.done("report.txt", nil)
		require(completed)
		require(save.Show(func(string, error) { panic("callback after dialog destruction") }) == nil)
		require(d.save && d.opts.Title == "Save report")
		save.Destroy()
		d.done("", nil)
		expectPanic(func() { _ = save.Show(nil) })
		expectPanic(func() { save.SetOptions(FileDialogOptions{}) })
	}
	require(f.Run() == nil)
	f.Destroy()
	require(open.Destroyed() && save.Destroyed())
}

func TestModelessFileDialogOwner(t *testing.T) {
	runGraphScenario(t, "file-dialog-modeless-owner")
}

func fileDialogModelessOwnerScenario() {
	d := &dialogDriver{}
	newDriver = func() backend.Driver { return d }
	main := NewForm()
	app := NewApplication()
	app.SetMainForm(main)
	d.loop = func() {
		owner, other := NewForm(), NewForm()
		completions := 0
		done := func(string, error) { completions++ }
		require(owner.OpenFileDialog(FileDialogOptions{}, done) != nil)
		require(app.Show(owner) == nil && app.Show(other) == nil)
		require(owner.OpenFileDialog(FileDialogOptions{}, done) == nil && d.peer == 2)
		closed, err := other.Close()
		require(closed == CloseAccepted && err == nil)
		d.done("retained.txt", nil)
		require(completions == 1)
		require(owner.SaveFileDialog(FileDialogOptions{}, done) == nil && d.peer == 2)
		closed, err = owner.Close()
		require(closed == CloseAccepted && err == nil)
		d.done("stale.txt", nil)
		require(completions == 1)
	}
	require(app.Run() == nil)
}
