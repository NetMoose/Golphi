// Package backend defines the internal native MVP boundary. It neither loads
// native libraries nor selects a platform implementation when imported.
package backend

// Peer is a backend-issued identity, not an HWND, GTK pointer, or Go pointer.
// Zero is invalid (and denotes no parent). IDs must not be reused within a run.
type Peer uint64

type Kind uint8

const (
	Form Kind = iota + 1
	Edit
	Button
	Label
	Panel
	CheckBox
	ComboBox
	ListBox
	Memo
)

// Bounds are logical client coordinates; conversion is backend-owned.
type Bounds struct{ X, Y, Width, Height int }

// ControlState carries non-text properties through both creation paths.
// SelectedIndex is zero-based, or -1 when no item is selected.
type ControlState struct {
	Checked       bool
	Items         []string
	SelectedIndex int
}

type Config struct {
	Hidden        bool // local child visibility, independent of the window
	Resizable     bool
	MinClientSize Bounds
	// Input optionally supplies the logical Edit snapshot for Text. Creation
	// preserves text but need not restore its positions and must not steal focus.
	Input   *InputState
	Kind    Kind
	Parent  Peer
	Text    string
	Bounds  Bounds
	Clip    *Bounds // Optional allocation clip in parent coordinates.
	Control ControlState
}

type EventKind uint8

const (
	Click EventKind = iota + 1
	Change
	CloseRequest
	CheckedChange
	SelectionChange
	ClientResize
)

// Event contains Go-owned data. Change.Text is a snapshot copied before returning
// from the native callback. CloseRequest addresses the form that received it.
type Event struct {
	// DeferredChange identifies text input accepted before a later hide.
	// Generation, attachment and lifetime checks still apply at delivery.
	DeferredChange bool
	Bounds         Bounds // ClientResize in logical units
	Kind           EventKind
	Peer           Peer
	Text           string
	Checked        bool
	SelectedIndex  int
	// Generation is a routing epoch for dynamic peers; zero is the legacy
	// static path. Native signals retain the epoch captured at their origin.
	Generation uint64
}

// Callbacks are retained from Init until Close. Failure is an internal,
// non-panicking hook that immediately stops queue admission and application
// delivery and records the panic. It must never invoke user code. Adapters
// latch failure before invoking it, suppress further events, and also return
// the first captured panic from Run.
type Callbacks struct {
	Event   func(Event)
	Failure func(*Panic)
	// HasWork reports queued UI work without invoking application code.
	// Check on the UI thread before blocking, after any native callbacks.
	// A nil hook means the dispatcher has no remaining work.
	HasWork func() bool
}

// Driver is implemented separately by gtk4 and win32. Except Wake, every method
// must run on the pinned UI thread. Methods return native failures as errors.
// Init may partially allocate: Close must work even after Init fails.
// The event sink is synchronous and may cause nested native signals; adapters
// guard every FFI entry using Capture and defer cleanup until Run has returned.
// See docs/archive/dynamic-tree/backend-contract.md for ownership, readiness, and teardown rules.
type Driver interface {
	// PrepareTree starts a delivery fence and owns hidden attempt resources.
	// A non-nil transaction MUST be returned with any error needing rollback
	// or cleanup. nil+error certifies no state change and no caller-owned work.
	// Call ApplyTree to complete every returned transaction on the UI thread.
	PrepareTree(TreeChange) (TreeTransaction, error)
	// SnapshotInput reads effective native Edit state without changing it.
	// PrepareTree must snapshot all affected input itself before mutation;
	// this hook also lets core retain detached state without native types.
	SnapshotInput(Peer) (InputState, error)
	Init(Callbacks) error
	// A nonzero peer returned with an error still belongs to the caller
	// and must be released with Destroy, then covered by Close on shutdown.
	Create(Config) (Peer, error)
	Destroy(Peer) error
	SetText(Peer, string) error
	Text(Peer) (string, error)
	Show(Peer) error
	// Run services native events and calls dispatch at safe loop turns, never
	// inside an event sink or a native operation reentered by an application callback.
	// Captured callback panic must be returned as data alongside a native error.
	Run(dispatch func() *Panic) (*Panic, error)
	// Quit requests exit without destroying resources or invoking application code.
	Quit()
	// Wake schedules a future loop turn. Safe across goroutines, nonblocking,
	// never inline dispatch. Valid after Init succeeds until queue Stop returns.
	Wake() error
	// Close releases infrastructure after all peers have been attempted; no
	// callbacks may reference the Go event sink once Close has returned.
	Close() error
}

// WindowVisibility operates on an existing top-level form on the UI thread.
// Activate shows a hidden form or raises a visible one without replacing it.
// Hide preserves the native peer and does not request closure.
type WindowVisibility interface {
	Activate(Peer) error
	Hide(Peer) error
}

// Geometry is optional. SetBounds changes an existing child in place and
// may be called again with the previous rectangle to roll back a failure.
// No application callbacks may be delivered during the operation.
type Geometry interface {
	SetBounds(Peer, Bounds) error
}

// ListBoxUpdater applies the complete list and selection synchronously on the
// UI thread. Implementations must copy retained items, preserve focus, emit no
// selection events and leave the peer unchanged on error.
type ListBoxUpdater interface {
	UpdateListBox(Peer, ControlState) error
}

// SiblingOrder optionally moves one existing child just before its next
// sibling in back-to-front order. Zero means frontmost. An error may follow
// a partial move, so the caller can repeat the operation with the old neighbor.
type SiblingOrder interface {
	SetSiblingOrder(id, before Peer) error
}

// ControlVisibility supports local hiding in Config and TreeNode. Live
// operations preserve peers. After an error following a mutation, rollback
// must restore the previous visibility and focus before returning control.
type ControlVisibility interface {
	SetControlVisible(id Peer, visible bool) (rollback func() error, err error)
}

// Allocation changes logical bounds and the optional visible region together.
// A non-nil empty clip suppresses painting and input without changing Hidden.
type Allocation interface {
	SetAllocation(Peer, Bounds, *Bounds) error
}

// AllocationFocus captures input focus before an allocation becomes empty.
// The returned function runs only after a failed layout has been restored.
type AllocationFocus interface {
	CaptureAllocationFocus(Peer) (func() error, error)
}
