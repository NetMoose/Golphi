package ui

import (
	"errors"
	"path/filepath"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/uithread"
)

// ErrFileDialogUnsupported is returned when the active backend has no file chooser.
var ErrFileDialogUnsupported = errors.New("ui: native file dialogs are not supported by this backend")

// FileDialogOptions configures a native dialog. An optional absolute
// InitialPath identifies a file and directory. Patterns are optional
// filename patterns, such as "*.json", grouped under FilterName.
type FileDialogOptions struct {
	Title, InitialPath, FilterName string
	Patterns                       []string
}

// OpenFileDialog shows a modal chooser for one existing local file.
// Call on the UI thread while the form is running. done is called later on
// the UI thread with the selected path, an error, or ("", nil) on cancel.
// If the dialog fails to start or the application stops, done is not called.
func (f *Form) OpenFileDialog(options FileDialogOptions, done func(path string, err error)) error {
	return f.chooseFile(false, options, done)
}

// SaveFileDialog chooses a destination, with native overwrite confirmation.
// It only returns a path; the caller writes the file. The callback follows
// OpenFileDialog's rules.
func (f *Form) SaveFileDialog(options FileDialogOptions, done func(path string, err error)) error {
	return f.chooseFile(true, options, done)
}

func (f *Form) chooseFile(save bool, options FileDialogOptions, done func(string, error)) error {
	f.guardAlive()
	if !uithread.IsUI() {
		return errors.New("ui: file dialog requires the UI thread")
	}
	r, ok := f.runtime.(*application)
	if !ok || !r.eventsRunning() || r.form != f {
		return errors.New("ui: file dialog requires a running form")
	}
	if done == nil {
		return errors.New("ui: file dialog requires a completion callback")
	}
	if options.InitialPath != "" && !filepath.IsAbs(options.InitialPath) {
		return errors.New("ui: file dialog initial path must be absolute")
	}
	d, ok := r.driver.(backend.FileChooser)
	if !ok {
		return ErrFileDialogUnsupported
	}
	return d.ChooseFile(r.peers[&f.component], save, backend.FileDialogOptions(options), func(path string, err error) {
		if !f.Destroyed() && r.eventsRunning() {
			done(path, err)
		}
	})
}
