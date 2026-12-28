package ui

import (
	"errors"
	"path/filepath"
	"slices"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/uithread"
)

// ErrFileDialogUnsupported is returned when the active backend has no file chooser.
var ErrFileDialogUnsupported = errors.New("ui: native file dialogs are not supported by this backend")

var errFileDialogThread = errors.New("ui: file dialog requires the UI thread")

// FileDialogOptions configures a native dialog. An optional absolute
// InitialPath identifies a file and directory. Patterns are optional
// filename patterns, such as "*.json", grouped under FilterName.
type FileDialogOptions struct {
	Title, InitialPath, FilterName string
	Patterns                       []string
}

// OpenDialog is a nonvisual component for choosing an existing local file.
type OpenDialog struct{ fileDialog }

// SaveDialog is a nonvisual component for choosing a destination file.
type SaveDialog struct{ fileDialog }

type fileDialog struct {
	component
	options FileDialogOptions
}

// NewOpenDialog creates a logical dialog owned by the form.
func NewOpenDialog(owner *Form) *OpenDialog {
	d := &OpenDialog{}
	d.init(owner, 0)
	return d
}

// NewSaveDialog creates a logical dialog owned by the form.
func NewSaveDialog(owner *Form) *SaveDialog {
	d := &SaveDialog{}
	d.init(owner, 0)
	return d
}

// SetOptions replaces the options used for subsequent calls to Show.
func (d *fileDialog) SetOptions(options FileDialogOptions) {
	d.guardAlive()
	guardPreparationThread()
	options.Patterns = slices.Clone(options.Patterns)
	d.options = options
}

// Show opens the native chooser using the rules of Form.OpenFileDialog.
// The completion callback is suppressed if the component is destroyed.
func (d *OpenDialog) Show(done func(path string, err error)) error {
	return d.show(false, done)
}

// Show opens the native chooser using the rules of Form.SaveFileDialog.
// The completion callback is suppressed if the component is destroyed.
func (d *SaveDialog) Show(done func(path string, err error)) error {
	return d.show(true, done)
}

func (d *fileDialog) show(save bool, done func(string, error)) error {
	d.guardAlive()
	if !uithread.IsUI() {
		return errFileDialogThread
	}
	owner := d.owner.(*Form)
	if done == nil {
		return owner.chooseFile(save, d.options, nil)
	}
	return owner.chooseFile(save, d.options, func(path string, err error) {
		if !d.Destroyed() {
			done(path, err)
		}
	})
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
		return errFileDialogThread
	}
	r, ok := f.runtime.(*application)
	if !ok || !r.eventsRunning() || f.closing {
		return errors.New("ui: file dialog requires a running form")
	}
	p := r.formPeer(f)
	if p == 0 {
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
	return d.ChooseFile(p, save, backend.FileDialogOptions(options), func(path string, err error) {
		if !f.Destroyed() && !f.closing && r.eventsRunning() {
			r.call(func() { done(path, err) })
		}
	})
}
