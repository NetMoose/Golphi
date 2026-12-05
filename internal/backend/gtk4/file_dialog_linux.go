//go:build linux && amd64

package gtk4

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"unsafe"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
)

type fileDialogAPI struct {
	newDialog                    func() uintptr
	setTitle, setInitialName     func(uintptr, string)
	setModal                     func(uintptr, int32)
	setInitialFolder, setFilters func(uintptr, uintptr)
	open, save                   func(uintptr, uintptr, uintptr, uintptr, uintptr)
	openFinish, saveFinish       func(uintptr, uintptr, **dialogError) uintptr
	dialogErrorDomain            func() uint32
	freeError                    func(*dialogError)
	fileForPath                  func(string) uintptr
	peekPath                     func(uintptr) string
	newCancellable               func() uintptr
	cancel                       func(uintptr)
	filterType, newFilter        func() uintptr
	setFilterName, addPattern    func(uintptr, string)
	newListStore                 func(uintptr) uintptr
	appendToList                 func(uintptr, uintptr)
}

// GError (GLib) on amd64: a GQuark, a gint, and a NUL-terminated message.
type dialogError struct {
	domain  uint32
	code    int32
	message *byte
}

func (a *fileDialogAPI) load(lib uintptr) error {
	for _, s := range []struct {
		dest any
		name string
	}{
		{&a.newDialog, "gtk_file_dialog_new"},
		{&a.setTitle, "gtk_file_dialog_set_title"},
		{&a.setModal, "gtk_file_dialog_set_modal"},
		{&a.setInitialName, "gtk_file_dialog_set_initial_name"},
		{&a.setInitialFolder, "gtk_file_dialog_set_initial_folder"},
		{&a.setFilters, "gtk_file_dialog_set_filters"},
		{&a.open, "gtk_file_dialog_open"},
		{&a.save, "gtk_file_dialog_save"},
		{&a.openFinish, "gtk_file_dialog_open_finish"},
		{&a.saveFinish, "gtk_file_dialog_save_finish"},
		{&a.dialogErrorDomain, "gtk_dialog_error_quark"},
		{&a.freeError, "g_error_free"},
		{&a.fileForPath, "g_file_new_for_path"},
		{&a.peekPath, "g_file_peek_path"},
		{&a.newCancellable, "g_cancellable_new"},
		{&a.cancel, "g_cancellable_cancel"},
		{&a.filterType, "gtk_file_filter_get_type"},
		{&a.newFilter, "gtk_file_filter_new"},
		{&a.setFilterName, "gtk_file_filter_set_name"},
		{&a.addPattern, "gtk_file_filter_add_pattern"},
		{&a.newListStore, "g_list_store_new"},
		{&a.appendToList, "g_list_store_append"},
	} {
		symbol, err := purego.Dlsym(lib, s.name)
		if err != nil {
			return fmt.Errorf("GTK file dialog: %s: %w", s.name, err)
		}
		purego.RegisterFunc(s.dest, symbol)
	}
	return nil
}

type fileDialogRequest struct {
	driver      *driver
	parent      backend.Peer
	token       uintptr
	cancellable uintptr
	save        bool
	done        func(string, error)
}

var fileDialogRequests sync.Map // token -> *fileDialogRequest
var fileDialogCallback struct {
	sync.Once
	address uintptr
}

var _ backend.FileChooser = (*driver)(nil)

// ChooseFile opens a modal GTK chooser for a form. The
// application keeps servicing the ordinary GTK context while it is visible.
func (d *driver) ChooseFile(parent backend.Peer, save bool, opts backend.FileDialogOptions, done func(string, error)) error {
	p, err := d.lookup(parent)
	if err != nil {
		return err
	}
	if !d.ready || d.closed || d.quit || p.kind != backend.Form || done == nil {
		return errors.New("GTK file dialog requires a running form and a completion handler")
	}
	if d.fileRequest != nil {
		return errors.New("GTK file dialog is already open")
	}
	if opts.InitialPath != "" && !filepath.IsAbs(opts.InitialPath) {
		return errors.New("GTK file dialog requires an absolute initial path")
	}
	for _, value := range []string{opts.InitialPath, opts.Title, opts.FilterName} {
		if err := validText(value); err != nil {
			return err
		}
	}
	for _, pattern := range opts.Patterns {
		if err := validText(pattern); err != nil {
			return err
		}
	}
	if d.fileAPI == nil {
		api := new(fileDialogAPI)
		if err := api.load(d.library); err != nil {
			return err
		}
		d.fileAPI = api
	}
	a := d.fileAPI
	dialog := a.newDialog()
	if dialog == 0 {
		return errors.New("GTK file dialog creation failed")
	}
	defer d.api.unref(dialog) // the async task retains its source object

	a.setModal(dialog, 1)
	if opts.Title != "" {
		a.setTitle(dialog, opts.Title)
	}
	if opts.InitialPath != "" {
		folder, name := filepath.Split(opts.InitialPath)
		file := a.fileForPath(folder)
		a.setInitialFolder(dialog, file)
		d.api.unref(file)
		if save && name != "" {
			a.setInitialName(dialog, name)
		}
	}

	if len(opts.Patterns) != 0 {
		filter := a.newFilter()
		defer d.api.unref(filter)
		if opts.FilterName != "" {
			a.setFilterName(filter, opts.FilterName)
		}
		for _, pattern := range opts.Patterns {
			a.addPattern(filter, pattern)
		}
		filters := a.newListStore(a.filterType())
		defer d.api.unref(filters)
		a.appendToList(filters, filter)
		a.setFilters(dialog, filters)
	}

	cancellable := a.newCancellable()
	if cancellable == 0 {
		return errors.New("GTK file dialog cancellation setup failed")
	}
	fileDialogCallback.Do(func() { fileDialogCallback.address = purego.NewCallback(fileDialogFinished) })
	r := &fileDialogRequest{driver: d, parent: parent, token: uintptr(sequence.Add(1)), cancellable: cancellable, save: save, done: done}
	d.fileRequest = r
	fileDialogRequests.Store(r.token, r)
	begin := a.open
	if save {
		begin = a.save
	}
	begin(dialog, p.handle, cancellable, fileDialogCallback.address, r.token)
	return nil
}

func (d *driver) cancelFileDialog() {
	r := d.fileRequest
	if r == nil {
		return
	}
	d.fileRequest = nil
	// Cancellation may schedule a late callback. Discard its Go target first.
	fileDialogRequests.Delete(r.token)
	d.fileAPI.cancel(r.cancellable)
	d.api.unref(r.cancellable)
}

func fileDialogFinished(dialog, result, token uintptr) {
	value, ok := fileDialogRequests.LoadAndDelete(token)
	if !ok {
		return
	}
	r := value.(*fileDialogRequest)
	d := r.driver
	d.fileRequest = nil
	if p := backend.Capture(func() {
		defer d.api.unref(r.cancellable)
		path, err := r.result(dialog, result)
		if d.quit || d.closed || d.failure != nil {
			return
		}
		d.callbackDepth++
		defer func() { d.callbackDepth-- }()
		r.done(path, err)
	}); p != nil {
		d.latch(p)
	}
}

func (r *fileDialogRequest) result(dialog, result uintptr) (string, error) {
	d := r.driver
	a := d.fileAPI
	finish := a.openFinish
	if r.save {
		finish = a.saveFinish
	}
	var nativeErr *dialogError
	file := finish(dialog, result, &nativeErr)
	if nativeErr != nil {
		defer a.freeError(nativeErr)
		const gtkDialogDismissed = 2
		if nativeErr.domain == a.dialogErrorDomain() && nativeErr.code == gtkDialogDismissed {
			return "", nil
		}
		return "", fmt.Errorf("GTK file dialog: %s", nativeErrorMessage(nativeErr.message))
	}
	if file == 0 {
		return "", errors.New("GTK file dialog returned no file")
	}
	defer d.api.unref(file)
	path := a.peekPath(file)
	if path == "" {
		return "", errors.New("GTK file dialog: select a local file")
	}
	return path, nil
}

func nativeErrorMessage(message *byte) string {
	if message == nil {
		return "unknown error"
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(message), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(message, n))
}
