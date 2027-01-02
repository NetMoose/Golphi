//go:build linux && amd64

// Package gtk4 implements the MVP using the system GTK4 runtime. Importing this
// package does not load GTK. All operations except Wake belong to the UI thread.
package gtk4

import (
	"errors"
	"fmt"
	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/ebitengine/purego"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

type api struct {
	controlsAPI
	overflow                                  func(uintptr, int32)
	overlayNew                                func() uintptr
	overlayAdd                                func(uintptr, uintptr)
	overlayClip                               func(uintptr, uintptr, int32)
	mapped, getVisible                        func(uintptr) int32
	allocate                                  func(uintptr, int32, int32, int32, uintptr)
	computeBounds                             func(uintptr, uintptr, *[4]float32) int32
	translate                                 func(uintptr, *[2]float32) uintptr
	width, height                             func(uintptr) int32
	editableDelegate                          func(uintptr) uintptr
	scrollNew                                 func() uintptr
	scrollChild                               func(uintptr, uintptr)
	scrollPolicy                              func(uintptr, int32, int32)
	scrollGetChild, widgetParent, windowFocus func(uintptr) uintptr
	scrollFocus                               func(uintptr, int32)
	setFocus                                  func(uintptr, uintptr)
	selectRegion                              func(uintptr, int32, int32)
	position                                  func(uintptr) int32
	selection                                 func(uintptr, *int32, *int32) int32

	initCheck                              func() int32
	windowNew, fixedNew, entryNew          func() uintptr
	buttonNew, labelNew                    func(string) uintptr
	refSink                                func(uintptr) uintptr
	unref, windowDestroy                   func(uintptr)
	windowChild                            func(uintptr, uintptr)
	windowSize                             func(uintptr, int32, int32)
	resizable                              func(uintptr, int32)
	size                                   func(uintptr, int32, int32)
	put, move                              func(uintptr, uintptr, float64, float64)
	remove                                 func(uintptr, uintptr)
	nextSibling                            func(uintptr) uintptr
	insertBefore                           func(uintptr, uintptr, uintptr)
	title, editText, buttonText, labelText func(uintptr, string)
	getTitle, getEdit, getButton, getLabel func(uintptr) string
	present                                func(uintptr)
	visible, sensitive                     func(uintptr, int32)
	connect                                func(uintptr, string, uintptr, uintptr, uintptr, uint32) uint64
	disconnect                             func(uintptr, uint64)
	contextDefault                         func() uintptr
	contextRef                             func(uintptr) uintptr
	contextUnref, wake                     func(uintptr)
	iteration                              func(uintptr, int32) int32
}
type peer struct {
	handle, fixed, client uintptr
	host, layer           uintptr // stable stacking unit and its unmeasured GtkFixed
	clip                  *backend.Bounds
	content, buffer       uintptr
	signalObject          uintptr
	kind                  backend.Kind
	parent                backend.Peer
	bounds                backend.Bounds
	generation            uint64
	signal                uint64
	token                 uintptr
	memoQueued            bool
	memoWriting           bool
	listWriting           bool
	canvas                *nativeDesignerSurface
}
type driver struct {
	fenced        bool
	generation    uint64
	retired       []backend.Peer
	callbackDepth int
	memoQueue     []uintptr
	fileAPI       *fileDialogAPI
	fileRequest   *fileDialogRequest
	messageAPI    *messageDialogAPI
	messages      map[backend.Peer]*messageRequest

	api           api
	library       uintptr
	resizable     map[backend.Peer]*peer
	peers         map[backend.Peer]*peer
	next          backend.Peer
	callbacks     backend.Callbacks
	failure       *backend.Panic
	quit          bool
	mu            sync.Mutex // fences Wake against Close, never held while calling Go sinks
	context       uintptr
	ready, closed bool
	pending       atomic.Bool
}

// New constructs an inert driver. Init performs all dynamic loading.
func New() backend.Driver { return &driver{} }

var _ backend.WindowVisibility = (*driver)(nil)

func validText(s string) error {
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return errors.New("GTK text must be valid UTF-8 without NUL")
	}
	return nil
}

var registry = struct {
	sync.Mutex
	entries map[uintptr]struct {
		d  *driver
		id backend.Peer
	}
}{entries: make(map[uintptr]struct {
	d  *driver
	id backend.Peer
})}
var sequence atomic.Uint64
var trampolineOnce sync.Once
var clickedTrampoline, changedTrampoline, closeTrampoline uintptr
var toggledTrampoline, selectedTrampoline uintptr

func callback(token uintptr, kind backend.EventKind) {
	routeCallback(token, kind, true)
}

func routeCallback(token uintptr, kind backend.EventKind, native bool) {
	var d *driver
	failure := backend.Capture(func() {
		registry.Lock()
		e, ok := registry.entries[token]
		registry.Unlock()
		if !ok {
			return
		}
		d = e.d
		if d.failure != nil || d.quit || d.fenced {
			return
		}
		p := d.peers[e.id]
		if p == nil || p.token != token {
			return
		}
		if kind == backend.Change && p.kind == backend.Memo {
			// A TextBuffer emission occurs before GTK finishes the edit. Do
			// not let Go handlers mutate the buffer until GTK has unwound.
			if native {
				if !p.memoWriting && !p.memoQueued && d.controlsVisible(p) {
					p.memoQueued = true
					d.memoQueue = append(d.memoQueue, token)
				}
				return
			}
			if !p.memoQueued {
				return
			}
			p.memoQueued = false
		}
		d.callbackDepth++
		defer func() { d.callbackDepth-- }()
		event := backend.Event{Kind: kind, Peer: e.id, Generation: p.generation, DeferredChange: !native && kind == backend.Change}
		switch kind {
		case backend.Change:
			if p.kind == backend.Memo {
				event.Text = d.readBuffer(p)
			} else {
				event.Text = d.api.getEdit(p.handle)
			}
		case backend.CheckedChange:
			event.Checked = d.api.checkGet(p.handle) != 0
		case backend.SelectionChange:
			if p.listWriting {
				return
			}
			event.SelectedIndex = d.readSelection(p)
		}
		if d.callbacks.Event != nil {
			d.callbacks.Event(event)
		}
	})
	if failure != nil && d != nil {
		d.latch(failure)
	}
}
func clicked(_, token uintptr)            { callback(token, backend.Click) }
func changed(_, token uintptr)            { callback(token, backend.Change) }
func toggled(_, token uintptr)            { callback(token, backend.CheckedChange) }
func selected(_, _, token uintptr)        { callback(token, backend.SelectionChange) }
func closeRequest(_, token uintptr) int32 { callback(token, backend.CloseRequest); return 1 }
func (d *driver) latch(p *backend.Panic) {
	if d.failure != nil {
		return
	}
	d.failure = p
	d.quit = true
	if d.callbacks.Failure != nil {
		d.callbacks.Failure(p)
	}
}
func (d *driver) Init(c backend.Callbacks) (err error) {
	if d.ready || d.closed {
		return errors.New("GTK driver already initialized or closed")
	}
	d.callbacks = c
	d.resizable = make(map[backend.Peer]*peer)
	d.peers = make(map[backend.Peer]*peer)
	lib, e := purego.Dlopen("libgtk-4.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if e != nil {
		return e
	}
	d.library = lib
	// GTK installs process-wide TLS/handlers. Keep the library loaded for process
	// lifetime; Close releases owned objects and callback roots, not GTK globals.
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("GTK symbol registration: %v", p)
		}
	}()
	a := &d.api
	for _, s := range []struct {
		p any
		n string
	}{
		{&a.overflow, "gtk_widget_set_overflow"}, {&a.overlayNew, "gtk_overlay_new"}, {&a.overlayAdd, "gtk_overlay_add_overlay"}, {&a.overlayClip, "gtk_overlay_set_clip_overlay"},
		{&a.move, "gtk_fixed_move"}, {&a.mapped, "gtk_widget_get_mapped"},
		{&a.allocate, "gtk_widget_allocate"}, {&a.computeBounds, "gtk_widget_compute_bounds"}, {&a.translate, "gsk_transform_translate"}, {&a.width, "gtk_widget_get_width"}, {&a.height, "gtk_widget_get_height"}, {&a.editableDelegate, "gtk_editable_get_delegate"}, {&a.scrollNew, "gtk_scrolled_window_new"}, {&a.scrollChild, "gtk_scrolled_window_set_child"}, {&a.scrollPolicy, "gtk_scrolled_window_set_policy"}, {&a.scrollGetChild, "gtk_scrolled_window_get_child"}, {&a.scrollFocus, "gtk_viewport_set_scroll_to_focus"}, {&a.widgetParent, "gtk_widget_get_parent"}, {&a.windowFocus, "gtk_window_get_focus"}, {&a.setFocus, "gtk_window_set_focus"}, {&a.selectRegion, "gtk_editable_select_region"}, {&a.position, "gtk_editable_get_position"}, {&a.selection, "gtk_editable_get_selection_bounds"}, {&a.initCheck, "gtk_init_check"}, {&a.windowNew, "gtk_window_new"}, {&a.fixedNew, "gtk_fixed_new"}, {&a.entryNew, "gtk_entry_new"}, {&a.buttonNew, "gtk_button_new_with_label"}, {&a.labelNew, "gtk_label_new"},
		{&a.refSink, "g_object_ref_sink"}, {&a.unref, "g_object_unref"}, {&a.windowDestroy, "gtk_window_destroy"}, {&a.windowChild, "gtk_window_set_child"}, {&a.windowSize, "gtk_window_set_default_size"}, {&a.resizable, "gtk_window_set_resizable"}, {&a.size, "gtk_widget_set_size_request"}, {&a.put, "gtk_fixed_put"}, {&a.remove, "gtk_fixed_remove"},
		{&a.nextSibling, "gtk_widget_get_next_sibling"}, {&a.insertBefore, "gtk_widget_insert_before"},
		{&a.title, "gtk_window_set_title"}, {&a.editText, "gtk_editable_set_text"}, {&a.buttonText, "gtk_button_set_label"}, {&a.labelText, "gtk_label_set_text"}, {&a.getTitle, "gtk_window_get_title"}, {&a.getEdit, "gtk_editable_get_text"}, {&a.getButton, "gtk_button_get_label"}, {&a.getLabel, "gtk_label_get_text"},
		{&a.getVisible, "gtk_widget_get_visible"},
		{&a.present, "gtk_window_present"}, {&a.visible, "gtk_widget_set_visible"}, {&a.sensitive, "gtk_widget_set_sensitive"}, {&a.connect, "g_signal_connect_data"}, {&a.disconnect, "g_signal_handler_disconnect"}, {&a.contextDefault, "g_main_context_default"}, {&a.contextRef, "g_main_context_ref"}, {&a.contextUnref, "g_main_context_unref"}, {&a.wake, "g_main_context_wakeup"}, {&a.iteration, "g_main_context_iteration"},
	} {
		purego.RegisterLibFunc(s.p, lib, s.n)
	}
	a.controlsAPI.register(lib)
	if a.initCheck() == 0 {
		return errors.New("gtk_init_check failed (display unavailable)")
	}
	trampolineOnce.Do(func() {
		clickedTrampoline = purego.NewCallback(clicked)
		changedTrampoline = purego.NewCallback(changed)
		closeTrampoline = purego.NewCallback(closeRequest)
		toggledTrampoline = purego.NewCallback(toggled)
		selectedTrampoline = purego.NewCallback(selected)
	})
	d.context = a.contextRef(a.contextDefault())
	if d.context == 0 {
		return errors.New("GTK default context unavailable")
	}
	d.ready = true
	return nil
}
func (d *driver) lookup(id backend.Peer) (*peer, error) {
	p := d.peers[id]
	if p == nil {
		return nil, errors.New("unknown GTK peer")
	}
	return p, nil
}
func validDimensions(b backend.Bounds) error {
	const maxNativeDimension = 1<<31 - 1
	if b.Width <= 0 || b.Height <= 0 || b.Width > maxNativeDimension || b.Height > maxNativeDimension {
		return errors.New("GTK dimensions must be positive signed 32-bit integers")
	}
	return nil
}

func (d *driver) Create(c backend.Config) (backend.Peer, error) {
	if !d.ready || d.closed {
		return 0, errors.New("GTK driver not ready")
	}
	if err := validText(c.Text); err != nil {
		return 0, err
	}
	if err := validAllocation(c.Bounds, c.Clip); err != nil {
		return 0, err
	}
	if err := validateControlState(c.Kind, c.Control); err != nil {
		return 0, err
	}
	var parent *peer
	if c.Kind != backend.Form {
		var err error
		parent, err = d.lookup(c.Parent)
		if err != nil || (parent.kind != backend.Form && parent.kind != backend.Panel) {
			return 0, errors.New("GTK control requires container parent")
		}
	} else if c.Parent != 0 {
		return 0, errors.New("GTK form cannot have parent")
	}
	// A new Edit preserves the snapshot text, but its native positions are
	// unspecified. Saved offsets must not prevent recreation.
	if c.Input != nil && c.Input.Text != c.Text {
		return 0, errors.New("GTK input text mismatch")
	}
	p := &peer{kind: c.Kind, parent: c.Parent, bounds: c.Bounds}
	a := &d.api
	switch c.Kind {
	case backend.Form:
		p.handle = a.windowNew()
	case backend.Panel:
		p.handle = a.scrollNew()
	case backend.Edit:
		p.handle = a.entryNew()
	case backend.Button:
		p.handle = a.buttonNew(c.Text)
	case backend.Label:
		p.handle = a.labelNew(c.Text)
	default:
		if err := d.createExtended(p, c); err != nil {
			return 0, err
		}
	}
	if p.handle == 0 {
		return 0, errors.New("GTK widget creation failed")
	}
	a.refSink(p.handle)
	if d.fenced || c.Hidden {
		a.visible(p.handle, 0)
	}
	d.next++
	id := d.next
	d.peers[id] = p
	if c.Kind == backend.Form {
		// Overlay children do not contribute to GTK's minimum requisition.
		// Clip the fixed canvas to the client even when a native control
		// needs more space than the application's explicit minimum.
		p.client = a.overlayNew()
		if p.client == 0 {
			_ = d.Destroy(id)
			return 0, errors.New("GTK client creation failed")
		}
		a.windowChild(p.handle, p.client)
		p.fixed = a.fixedNew()
		if p.fixed == 0 {
			_ = d.Destroy(id)
			return 0, errors.New("GTK fixed creation failed")
		}
		a.overlayAdd(p.client, p.fixed)
		a.overlayClip(p.client, p.fixed, 1)
		a.windowSize(p.handle, int32(c.Bounds.Width), int32(c.Bounds.Height))
		if c.Resizable {
			a.resizable(p.handle, 1)
			if min := c.MinClientSize; min != (backend.Bounds{}) {
				if err := validDimensions(min); err != nil {
					_ = d.Destroy(id)
					return 0, err
				}
				a.size(p.client, int32(min.Width), int32(min.Height))
			}
			d.resizable[id] = p
		} else {
			a.resizable(p.handle, 0)
		}
	} else {
		if c.Kind == backend.Panel {
			p.fixed = a.fixedNew()
			if p.fixed == 0 {
				_ = d.Destroy(id)
				return 0, errors.New("GTK panel content creation failed")
			}
			a.scrollPolicy(p.handle, 3, 3)
			a.scrollChild(p.handle, p.fixed)
			a.scrollFocus(a.scrollGetChild(p.handle), 0)
		}
		// Keep the same host when Align is toggled. Removing the widget
		// to install a clip later would unroot its entire focused subtree.
		p.host = a.overlayNew()
		if p.host == 0 {
			_ = d.Destroy(id)
			return 0, errors.New("GTK clip host creation failed")
		}
		a.refSink(p.host)
		p.layer = a.fixedNew()
		if p.layer == 0 {
			_ = d.Destroy(id)
			return 0, errors.New("GTK clip layer creation failed")
		}
		a.overlayAdd(p.host, p.layer)
		a.put(p.layer, p.handle, 0, 0)
		a.put(parent.fixed, p.host, 0, 0)
		d.place(p, parent, c.Bounds, c.Clip)
	}
	if err := d.SetText(id, c.Text); err != nil {
		_ = d.Destroy(id)
		return 0, err
	}
	d.connect(id, p)
	return id, nil
}
func (d *driver) connect(id backend.Peer, p *peer) {
	a := &d.api
	var signal string
	var cb uintptr
	object := p.handle
	switch p.kind {
	case backend.Form:
		signal = "close-request"
		cb = closeTrampoline
	case backend.Edit:
		signal = "changed"
		cb = changedTrampoline
	case backend.Button:
		signal = "clicked"
		cb = clickedTrampoline
	case backend.CheckBox:
		signal = "toggled"
		cb = toggledTrampoline
	case backend.ComboBox:
		signal = "notify::selected"
		cb = selectedTrampoline
	case backend.ListBox:
		signal = "row-selected"
		cb = selectedTrampoline
		object = p.content
	case backend.Memo:
		signal = "changed"
		cb = changedTrampoline
		object = p.buffer
	}
	if cb != 0 {
		p.token = uintptr(sequence.Add(1))
		registry.Lock()
		registry.entries[p.token] = struct {
			d  *driver
			id backend.Peer
		}{d, id}
		registry.Unlock()
		p.signalObject = object
		p.signal = a.connect(object, signal, cb, p.token, 0, 0)
	}
}
func (d *driver) Destroy(id backend.Peer) error {
	p, err := d.lookup(id)
	if err != nil {
		return err
	}
	if d.callbackDepth > 0 {
		d.invalidate(p)
		if p.kind == backend.Form {
			// A failed presentation may already have mapped the window.
			d.api.visible(p.handle, 0)
		}
		d.retired = append(d.retired, id)
		return nil
	}
	delete(d.peers, id)
	delete(d.resizable, id)
	if p.canvas != nil {
		p.canvas.close()
		p.canvas = nil
	}
	d.invalidate(p)
	if p.kind == backend.Form || p.kind == backend.Panel {
		// Fence all child callback roots before destroying their native parent.
		for child, q := range d.peers {
			if q.parent == id {
				_ = d.Destroy(child)
			}
		}
	}
	if p.kind == backend.Form {
		if req := d.messages[id]; req != nil {
			req.close()
		}
		if d.fileRequest != nil && d.fileRequest.parent == id {
			d.cancelFileDialog()
		}
		d.api.windowDestroy(p.handle)
	} else if p.host != 0 {
		if parent := d.peers[p.parent]; parent != nil && d.api.widgetParent(p.host) == parent.fixed {
			d.api.remove(parent.fixed, p.host)
		}
		d.api.unref(p.host)
	}
	d.api.unref(p.handle)
	return nil
}
func (d *driver) SetText(id backend.Peer, s string) error {
	if err := validText(s); err != nil {
		return err
	}
	p, err := d.lookup(id)
	if err != nil {
		return err
	}
	switch p.kind {
	case backend.Form:
		d.api.title(p.handle, s)
	case backend.Edit:
		d.api.editText(p.handle, s)
	case backend.Button:
		d.api.buttonText(p.handle, s)
	case backend.Label:
		d.api.labelText(p.handle, s)
	case backend.CheckBox:
		d.api.checkSetText(p.handle, s)
	case backend.Memo:
		// The core reads the actual text and publishes this write. A prior
		// queued native change is superseded by the programmatic value.
		p.memoQueued = false
		p.memoWriting = true
		func() {
			defer func() { p.memoWriting = false }()
			d.api.bufferSetText(p.buffer, s, -1)
		}()
	}
	return nil
}
func (d *driver) Text(id backend.Peer) (string, error) {
	p, err := d.lookup(id)
	if err != nil {
		return "", err
	}
	switch p.kind {
	case backend.Form:
		return d.api.getTitle(p.handle), nil
	case backend.Edit:
		return d.api.getEdit(p.handle), nil
	case backend.Button:
		return d.api.getButton(p.handle), nil
	case backend.Label:
		return d.api.getLabel(p.handle), nil
	case backend.CheckBox:
		return d.api.checkText(p.handle), nil
	case backend.Memo:
		return d.readBuffer(p), nil
	default:
		return "", nil
	}
}
func (d *driver) Show(id backend.Peer) error {
	p, err := d.lookup(id)
	if err != nil {
		return err
	}
	if p.kind == backend.Form {
		d.api.present(p.handle)
	} else {
		d.setLocalVisibility(p, 1)
	}
	return nil
}
func (d *driver) Activate(id backend.Peer) error {
	p, err := d.lookupWindow(id)
	if err != nil {
		return err
	}
	d.api.present(p.handle)
	return nil
}
func (d *driver) Hide(id backend.Peer) error {
	p, err := d.lookupWindow(id)
	if err != nil {
		return err
	}
	d.api.visible(p.handle, 0)
	return nil
}
func (d *driver) lookupWindow(id backend.Peer) (*peer, error) {
	p, err := d.lookup(id)
	if err != nil {
		return nil, err
	}
	if p.kind != backend.Form {
		return nil, errors.New("GTK window operation requires a form")
	}
	return p, nil
}
func (d *driver) Wake() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.ready || d.closed {
		return errors.New("GTK wake target unavailable")
	}
	d.pending.Store(true)
	d.api.wake(d.context)
	return nil
}
func (d *driver) Quit() { d.quit = true }
func (d *driver) Run(dispatch func() *backend.Panic) (*backend.Panic, error) {
	if !d.ready || d.closed {
		return nil, errors.New("GTK driver not ready")
	}
	for !d.quit {
		d.releaseRetired()
		d.pending.Swap(false)
		d.deliverClientSizes()
		if d.quit {
			break
		}
		d.deliverMemoChanges()
		if d.quit {
			break
		}
		if dispatch != nil {
			if p := dispatch(); p != nil {
				d.latch(p)
			}
		}
		if d.quit {
			break
		}
		// Give native sources a turn even when every dispatch calls Wake.
		mayBlock := int32(1)
		if d.pending.Load() || len(d.memoQueue) != 0 ||
			(d.callbacks.HasWork != nil && d.callbacks.HasWork()) {
			mayBlock = 0
		}
		// wakeup is sticky through the next iteration, closing the check/sleep race.
		d.api.iteration(d.context, mayBlock)
	}
	d.releaseRetired()
	return d.failure, nil
}
func (d *driver) Close() error {
	if d.closed {
		return nil
	}
	d.mu.Lock()
	d.closed = true
	d.ready = false
	d.mu.Unlock()
	d.cancelFileDialog()
	d.releaseRetired()
	d.memoQueue = nil
	for id := range d.peers {
		_ = d.Destroy(id)
	}
	if d.context != 0 {
		d.api.contextUnref(d.context)
		d.context = 0
	}
	d.callbacks = backend.Callbacks{}
	return nil
}
