**English** | [Русский](../../ru/reference/components.md)

# Components and API

The [ui](../../../ui) package exposes an experimental Go API for one main form. The [quick start](../guides/quick-start.md) shows how to run examples, and the [form designer guide](../guides/form-designer.md) shows how to bind handlers to a saved form.

| Components | Linux/amd64, GTK4 | Windows/amd64, Win32 |
| --- | --- | --- |
| `Form`, `Panel`, `Label`, `Edit`, `Button` | Yes | Yes |
| `CheckBox`, `ComboBox`, `ListBox`, `Memo` | Yes | — |
| `OpenDialog`, `SaveDialog`, and `Form` file chooser methods | Yes, GTK ≥ 4.10 | — |

The [runtime specification](../../../openspec/specs/native-ui-runtime/spec.md) defines the verified platform and runtime matrix. The [Windows guide](../guides/windows.md) covers the Win32 manifest.

## Ownership, tree, and geometry

`ui.NewForm()` creates the root form. Visual control constructors such as `ui.NewEdit(owner)` take a live `ui.Component` owner and create a detached control. `Owner()` identifies the owner and `Parent()` identifies the visual container. The owner is fixed, and `SetParent(parent) error` attaches a control to a `Form` or `Panel`. Nested panels clip their contents at their bounds. `SetParent(nil)` detaches the subtree and preserves logical state. A recoverable error leaves the original tree intact. A failure to restore it initiates shutdown.

`Destroy()` immediately marks the component and the cascade through both relationships as destroyed. Repeated `Destroy()` calls are safe, and `Destroyed()` reports the status. Other operations on a destroyed component panic. Releasing native resources can wait until the callback exits.

A direct move between attached containers preserves focus, and a retained `Edit` peer preserves the caret and selection. Detaching preserves text, and reattaching leaves focus where it is.

The [lifecycle specification](../../../openspec/specs/component-lifecycle/spec.md) covers graph validation and recovery in detail.

### Migrating from ui.Component

`Document.Build()` still returns a `map[string]ui.Component` containing controls and dialogs. `Parent()` moved to `ui.Control`. Check the role before reading the visual parent of a live component. For dialogs, use `Owner()` to find the form.

Existing forms with Go fields named `Control`, `Controls` or `ControlCount` still load and run. Before regenerating bindings, rename these fields in the inspector and update references in your code.

```go
func visualParent(item ui.Component) ui.Container {
    if c, ok := item.(ui.Control); ok {
        return c.Parent()
    }
    return nil
}
```

`ui.Control` also provides `SetParent`, bounds and anchors. A detached control has a nil parent. A `Panel` implements both `ui.Control` and `ui.Container`. A `Form` implements only `ui.Container` of these two roles. Dialogs implement neither.

### Direct children

Each container numbers its immediate visual children from back to front. `Control(0)` is the backmost child and `Control(ControlCount()-1)` is the frontmost. An index outside this range panics, including 0 in an empty container. Membership follows `Parent()` independently of ownership, visibility or clipping. A detached panel keeps its children.

Attaching or reattaching a control puts it in front. Setting the same parent again preserves its position. Detaching or destroying a child removes it immediately and can shift later indices.

`Controls()` takes an independent snapshot of references in index order. Editing the slice leaves the tree unchanged. A visit can destroy or move a later child, so check that each child is still alive and belongs to this container.

```go
func visitChildren(parent ui.Container, visit func(ui.Control)) {
    for _, c := range parent.Controls() {
        if !c.Destroyed() && c.Parent() == parent {
            visit(c)
        }
    }
}
```

`ui.Container.ClientSize()` returns the full logical client area. If only 250×300 of a 400×300 panel is visible, the size is still 400×300. Changing clipping alone does not trigger `OnResize`.

### Z-order

For a control with a parent, `ZIndex() int` gives the index you can pass to the parent's `Control(i)` or use in a fresh `Controls()` snapshot. A control without a parent returns −1. Children of a detached panel keep their own indices.

| Method on `ui.Control` | Result |
| --- | --- |
| `SetZIndex(index int) error` | Move to the final index, counting from 0 at the back. |
| `BringToFront() error`, `SendToBack() error` | Move to the last or first index, respectively. |
| `MoveAbove(other Control) error`, `MoveBelow(other Control) error` | Move immediately in front of or behind a sibling. |

Other siblings retain their relative order. Earlier snapshots keep their original order. Moving a panel moves its whole subtree without changing ownership, parentage, geometry, anchors, layout order or pending `OnResize` delivery. The move itself generates no `OnResize`.

Suppose overlapping panels `editor` and `preview` were attached to the form in that order. Inside `editor`, a label covers `field`. In this [tested example](../../../ui/z_example_test.go), the first call raises the field above the label. Only the second call raises the editor above the preview.

```go
if err := field.BringToFront(); err != nil {
    return err
}
return editor.BringToFront()
```

Set the order before showing the form on either platform. Once native controls exist, only GTK4 supports reordering them. Use a UI event handler or a callback submitted through `Post`. On Win32 a required live change returns an error. An already satisfied request returns `nil` on either platform. During `Closing`, the form rejects reordering.

A move requires a parent. Relative moves reject `nil`, the receiver itself, a destroyed control or a control with a different parent. For an invalid final index, check `errors.Is(err, ui.ErrIndexOutOfRange)`. A rejected move leaves the order intact. Calling these methods on a destroyed receiver panics.

In an overlap, the frontmost eligible native target receives the click. Native hit testing may include the exact right or bottom edge. At a shared edge, Z-order breaks ties without extending the painted area or delivering the click twice.

### Control visibility

`Visible() bool` reads a control's own flag, initially `true`. Call `SetVisible(bool) error` even before attaching the control or calling `Run`. In this [tested example](../../../ui/visibility_example_test.go), `field` is the first child of a hidden `panel`. Its flag is still `true`. To show the panel while keeping the field hidden, use the following in a function returning `error`.

```go
if err := field.SetVisible(false); err != nil {
    return err
}
return panel.SetVisible(true)
```

- `SetVisible(false)` hides the subtree and blocks user input. It preserves child flags, values, handlers, native controls, pending notifications and each child's position in `Controls()` and both `ZIndex()` and `LayoutIndex()`. Toggling visibility alone fires neither `OnClick` nor `OnChange`. Programmatic text changes follow the usual rules.
- `Form.Hide()` hides the entire window. All control flags survive the next `Show()`. Hiding the window or clipping the entire control leaves `Visible()` unchanged and anchor calculations active.
- `SetParent(nil)` detaches the subtree and cancels pending text and resize notifications. Reattaching applies the saved flags under the new parent.

Hiding a subtree moves focus out of it without choosing a specific successor. Focus elsewhere stays put. Showing the subtree does not restore focus. A direct move under a hidden panel fails if it cannot preserve focus.

Only a control's own `false` flag defers its response to parent resizing. Its `Bounds()` and anchor baseline stay fixed until you explicitly adjust its geometry or show it. For example, hide a 200-wide panel anchored left and right while its parent grows from 800 to 900 to 1200. Both intermediate reads still give 200. On success the first visible frame shows width 600, followed by one `OnResize`. Returning to 800 before showing, or moving without resizing, produces no new notification. If you explicitly resize a hidden panel, its children with `Visible() == true` still follow their alignment and anchors.

GTK4 supports initially hidden controls and live changes. Win32 accepts `SetVisible(false)` before `Run`, but creating native controls with that flag or changing visibility on a live native control returns an error. During execution, call the setter on the UI thread. Repeating the current value succeeds without work on an available control. During `Closing` even a repeated request fails. A recoverable error preserves the previous state, including focus and geometry. Failed recovery starts shutdown.

## Window size and anchors

Use `Form.SetTitle` for the title. Set the client size without decorations using `SetClientSize(width, height int)` before `Run` or the first successful `Show`. Windows are fixed by default. On GTK4, enable `SetResizable(true)`. The optional `SetMinClientSize(width, height int)` takes two positive values within the initial size. Otherwise the system minimum applies. A theme may enlarge a control without increasing the window minimum.

In a function returning `error`, the following field shrinks to 370×290 at a client size of 640×420 and returns to 630×470 at 900×600.

```go
form := ui.NewForm()
form.SetClientSize(900, 600)
form.SetResizable(true)
form.SetMinClientSize(640, 420)

body := ui.NewMemo(form)
if err := body.SetParent(form); err != nil {
    return err
}
if err := body.SetBounds(250, 80, 630, 470); err != nil {
    return err
}
if err := body.SetAnchors(ui.AnchorLeft | ui.AnchorTop | ui.AnchorRight | ui.AnchorBottom); err != nil {
    return err
}
```

### Anchors and container edges

With `ui.AlignNone` (the default), `SetAnchors(ui.Anchors) error` attaches edges to the immediate parent's `ContentRect()` before any strips are taken. Initial flags are `ui.AnchorLeft | ui.AnchorTop`. One anchor on an axis preserves the distance to that edge and the control size. Two anchors stretch the control down to a minimum of 1. With neither anchor, client position and size stay fixed. Distances can be negative. For example, increasing left padding from 16 to 24 after showing the window moves a left-anchored field from X=0 to X=8. Padding alone does not clip content.

The initial baseline uses the final settings before first show. Moving a manually placed subtree preserves its root's local bounds and rebases them against the new parent's `ContentRect()`. Assigning the same parent leaves the baseline intact. During alignment, `SetAnchors` stores the flags. Switching back to `ui.AlignNone` applies them from the current bounds and content rectangle.

### Alignment on GTK4

On `Form` and `Panel`, use `SetPadding(left, top, right, bottom int) error` for inner spacing. `Padding()` returns four values in the same order. `ContentRect() (x, y, width, height int)` subtracts padding from `ClientSize()`, clamping dimensions to zero without moving the client origin. On each control, `SetMargins(left, top, right, bottom int) error` and `Margins()` write and read outer spacing. Both kinds of spacing default to zero. A negative argument panics.

`Align() ui.Align` and `SetAlign(ui.Align) error` read and change the mode. An unknown mode panics. `Left()`, `Top()`, `Width()` and `Height()` each return one `int` from `Bounds() (x, y, width, height int)`. Each individual setter takes one `int` and returns an `error`.

| Mode | Placement | Available geometry setters |
| --- | --- | --- |
| `ui.AlignNone` | Manual bounds and anchors | `SetBounds`, `SetLeft`, `SetTop`, `SetWidth`, `SetHeight` |
| `ui.AlignTop`, `ui.AlignBottom` | Top or bottom strip spanning the remaining width | `SetHeight` |
| `ui.AlignLeft`, `ui.AlignRight` | Left or right strip spanning the remaining height | `SetWidth` |
| `ui.AlignClient` | Shared remainder after all edge strips | None |

In the [tested example](../../../ui/alignment_example_test.go), an 800×600 form with padding 16 gives the top panel height 48, then the left panel width 200. This leaves (216, 64, 568, 520) for `ui.AlignClient`. Multiple clients can overlap. Placing the left panel first gives it the full height of 568 and starts the top panel at X=216.

Containers place edge strips in increasing `LayoutIndex()` order starting at zero. A detached control returns −1. Attaching or moving to a new parent appends the control. Assigning the same parent or hiding the control preserves its index. `SetLayoutIndex(index int) error` sets the final index. `LayoutBefore(other Control) error` and `LayoutAfter(other Control) error` place the control immediately before or after a sibling. An invalid index returns `ui.ErrIndexOutOfRange` without reordering. These methods preserve `Controls()`, `ZIndex()` and the delivery order of `OnResize`.

Margins apply only to aligned children whose own `Visible()` flag is true. They add to padding and to adjacent margins. In a width of 500, a left panel of width 200 with right margin 8 and a client panel with left margin 12 leave a gap of 20 and a client panel width of 280. A hidden child keeps its last bounds and releases its strip and margins. Before showing it, the container lays out its subtree and siblings again.

Margins remain in effect when space runs out. With only 180 left, a left panel of width 200 with right margin 10 shows 170 and leaves the client panel zero. The left panel's logical width stays 200. Painting and input are limited to the intersection of the allocation after margins, the control bounds and all ancestor clips. An empty intersection prevents painting and hits while preserving `Visible()` and the subtree.

### Size limits and positioning

Every `ui.Control` has `Constraints() ui.Constraints` and `SetConstraints(ui.Constraints) error`. The four `int` fields are `MinWidth`, `MinHeight`, `MaxWidth` and `MaxHeight`. Zero disables that limit. Equal positive limits fix the dimension. The default `ui.Constraints{}` clears all limits. Logical dimensions remain at least 1, exclude margins and leave the window minimum unchanged.

Add these lines to the anchored `body` example above. At a client width of 900 the desired width is 630. The field occupies 500 units starting at X=315. At 640 the desired width is 370, so the field occupies 400 units starting at X=235.

```go
if err := body.SetConstraints(ui.Constraints{MinWidth: 400, MaxWidth: 500}); err != nil {
    return err
}
if err := body.SetHorizontalAlignment(ui.JustifyCenter); err != nil {
    return err
}
```

`HorizontalAlignment()` and `VerticalAlignment()` return `ui.Justify`. `SetHorizontalAlignment(ui.Justify) error` and `SetVerticalAlignment(ui.Justify) error` set each axis independently. For available size minus logical size D, `ui.JustifyStart` (default) adds 0, `ui.JustifyCenter` adds floor(D/2) and `ui.JustifyEnd` adds D. For example, centering 400 in 249 shifts the origin by −76.

- With `ui.AlignNone`, positioning applies only between two anchored edges on the same axis. Their desired span can become negative. A single anchor keeps its edge distance. Without anchors the client coordinate stays fixed. Margins do not apply.
- Edge strips reserve their limited thickness plus margins and the full cross axis. Positioning applies horizontally for top and bottom, vertically for left and right. Each `ui.AlignClient` uses both axes in the shared remainder after its own margins. Inactive settings are retained.

Permitted `SetBounds`, `SetWidth` and `SetHeight` calls retain the positive request. For example, a width request of 300 under a maximum of 200 gives 200. Clearing the maximum restores 300. Changes to clipping alone preserve `ClientSize()` and child geometry and do not trigger `OnResize`.

The three setters check for destruction, then the UI thread during execution, then invalid arguments. Each violation panics without changing state. Invalid arguments include negative limits, a nonzero maximum below the corresponding minimum and unknown `ui.Justify` values. Valid calls during `Closing` return an error even for unchanged settings.

### Validation and recovery

On GTK4, `SetBounds(x, y, width, height int) error` and `SetAnchors(ui.Anchors) error` also work after showing the window, including while hidden. In manual mode, successful changes reset the baseline. Changing flags preserves the rectangle. Read the flags with `Anchors() ui.Anchors`. Win32 supports fixed windows. Configuring resizing or a minimum on Win32 fails at startup or first show. Changing live anchors or bounds returns an error from the setter.

`SetBounds` and the individual setters check the receiver for destruction first, then the UI thread during execution, then explicit arguments. Violations panic. Supply nonnegative coordinates and positive sizes. Computed coordinates can be negative. The application and form state checks follow, including `Closing`. Only after these checks does writing a managed property or setting the entire rectangle during alignment return an error matching `errors.Is(err, ui.ErrLayoutManaged)`, even for unchanged values.

Successful rollback preserves order, geometry, anchor baselines and pending notifications. After a `Destroy()` cascade, containers lay out surviving children again. Destruction is irreversible. If the application cannot keep layout consistent after destruction, during native resizing or during rollback, it cancels pending tasks and notifications. The current callback can finish. After cleanup, `Run` returns the original error with available recovery and cleanup diagnostics.

### When OnResize runs

Use `SetOnResize(func())` on a `Form` or `Panel`. The first notification follows initial layout. Subsequent notifications require a size change. A handler can already read the updated child rectangles. Moving a control without resizing it or changing only its flags does not trigger a resize. Changing padding or clipping alone does not trigger the container's own `OnResize`. Child panels receive notifications when their logical client size changes.

The dispatcher visits pending containers depth first, parents before children and siblings in creation order. It accounts for moves during a turn. New notifications wait for the next turn, including changes to an already visited panel. The usual callback and time budgets apply. Multiple pending changes produce one call with the final size. Returning to the original size cancels the change notification. Replacing a handler redirects pending delivery. Passing `nil`, detaching or destroying the component cancels it.

For example, create panels A and B in that order, attach B then A to the form, and place panel I inside A. The form lists B, A in `Controls()`. If all four containers have pending `OnResize` handlers, they run in the order form, A, I, B.

## Properties and events

`Button.SetOnClick(func())` and `SetOnChange(func())` each set one replaceable handler. Passing `nil` disables the event. `Edit` and `Memo` use `Text()` and `SetText(string)`. Preparing a subtree and creating its native controls are silent. On an effective text change, the handler sees the new text. Outside application callbacks, an initial text change calls an installed `OnChange` synchronously when no notification is pending. Inside any handler, dialog completion or `Post` function, text changes immediately. Each field coalesces changes until delivery after the outer callback returns. Returning to the original text suppresses the notification. A replacement handler receives any pending notification. Disabling the handler, detachment, destruction, and shutdown cancel pending text notifications. A direct move between attached containers preserves them.

When migrating code that relied on a nested handler, read the new value directly. A subsequent `Post` does not guarantee delivery of `OnChange`.

```go
button.SetOnClick(func() {
    name.SetText("Ada")
    greeting.SetText("Hello, " + name.Text())
})
```

Read the state of a `CheckBox` with `Checked()` and the selection of a `ComboBox` or `ListBox` with `SelectedIndex()`. Indices start at zero and `-1` means no selection. Labels can repeat. Use `CheckBox.SetChecked`, `ComboBox.SetItems` and `ComboBox.SetSelectedIndex` before first show or while detached.

### Filtering a ListBox

On Linux/amd64 with GTK4 you can update the list before first show, while detached and in a running window. During execution, call these methods on the UI thread, for example in a handler or through `ui.Post`.

- `SetItems(items []string)` copies the items and clears the selection. It panics on backend failure.
- `SetSelectedIndex(index int) error` changes the selection. Pass `-1` to clear it.
- `SetItemsAndSelection(items []string, index int) error` replaces items and selection together. The index is checked against the new list. An error preserves both the old items and selection. An empty list accepts only `-1`.

`Items()` returns a copy. Programmatic changes never fire or queue `OnChange`. A user selection change fires it once with the new index available.

All three methods preserve the focused control on success. You can keep typing in a nearby `Edit`. If the list had focus, keyboard navigation works after clearing and refilling it without another click. Detaching and reattaching preserves the last accepted items and selection. Win32 does not yet support `ListBox`.

The [filter example](../../../examples/listbox-filter/main.go) keeps the active record ID separate from its visible index. Run `CGO_ENABLED=0 go run ./examples/listbox-filter` from the repository root. Type `ori` and check that the second Orion (ID 45) stays selected. Add `z`, then clear the search. Selection returns to the same record. You can open the [form](../../../examples/listbox-filter/filter.form.json) in the designer.

See the [events](../../../openspec/specs/component-events/spec.md) and [extended controls](../../../openspec/specs/basic-form-controls/spec.md) specifications for the exact rules.

## Startup, Post, and errors

Importing `ui` locks the startup thread. Build the tree and call `form.Run()` from `main` or a synchronous helper on the same thread. There is one attempt per process once the `Run` preconditions pass, even if initialization fails. While running, update the UI on the UI thread.

`ui.Post(func()) error` accepts a non-nil function from any goroutine from the time the window is ready until shutdown starts. A `nil` result confirms queue admission, and the task can still be canceled before it starts. Functions run sequentially on the UI thread. Sequential admissions preserve FIFO, including a nested submission that joins the queue. Destroying a captured component leaves the task queued, so check `Destroyed()` before using the component.

The dispatcher snapshots both queues at the start of each turn. New tasks and notifications wait for the next turn. Pending notifications can still reflect later text changes. Tasks and notifications alternate in batches, with a chance to process native input between turns. Internal limits bound callback counts and check elapsed time between calls. A long handler still blocks the UI until it returns.

The queue holds 1024 waiting tasks by default. Call `app.SetPostQueueCapacity(256)` before `app.Run()` to change the limit. A nonpositive capacity or a call after startup validation passes causes a panic. A rejected Run attempt still allows configuration. `form.Run()` uses the default. Starting a task frees a slot. Notifications and cleanup use no slots.

`Post` checks for `ui.ErrNilTask`, `ui.ErrNotRunning` and `ui.ErrPostQueueFull` in that order. A wake failure also rejects the task. The caller never waits for space. For an optional status update, you can drop intermediate results when the queue is full.

```go
err := ui.Post(func() {
    if !status.Destroyed() {
        status.SetText(progress)
    }
})
if err != nil && !errors.Is(err, ui.ErrPostQueueFull) {
    log.Print(err)
}
```

Closing the main window or shutting down after a failure closes the queue and cancels work that has yet to start. The current call can finish. On normal exit, `Run` returns `nil` if cleanup succeeds. After startup failure or a panic in an application callback or Post function, `Run` returns the original cause and the collected cleanup diagnostics. Failure of one cleanup operation still allows independent operations to be attempted. The public diagnostic error format remains open.

See the [runtime](../../../openspec/specs/native-ui-runtime/spec.md), [Post](../../../openspec/specs/post-dispatch/spec.md), and [application failure](../../../openspec/specs/application-failure/spec.md) contracts.

## File dialogs

`Form.OpenFileDialog(options, done)` selects one existing local file. `Form.SaveFileDialog(options, done)` selects a destination with native overwrite confirmation. The application writes the file. `FileDialogOptions` sets the title, an optional absolute `InitialPath`, and filename `Patterns` under `FilterName`. GTK4 uses the directory from the initial path and uses its filename for saving.

`ui.NewOpenDialog(form)` and `ui.NewSaveDialog(form)` create nonvisual components owned by the `Form`. Use `SetOptions(options)` and `Show(done)`. Form documents can also create these components. Their visual parent must be empty and their bounds must be zero.

Open the dialog on the UI thread while the form is running. GTK4 allows one active request at a time. A startup error is returned immediately, including `ui.ErrFileDialogUnsupported` when the backend has no chooser. After a successful start, `done(path, err)` runs on the UI thread with a path, an error, or `("", nil)` on cancellation. Application shutdown or destruction of the relevant form or component suppresses the call to `done`.

See the [file dialog contract](../../../openspec/specs/native-file-dialogs/spec.md), [form documents](../../../openspec/specs/form-documents/spec.md), and the [designer walkthrough](../guides/form-designer.md).

## Closing a window

On the UI thread, use `result, err := form.Close()` and compare the result with
`ui.CloseAccepted`, `ui.CloseCancelled` or `ui.ClosePending` (formerly a boolean).
The window close button uses the same handler. `SetOnCloseQuery(func() bool)`
and `SetOnCloseRequest(func(*ui.CloseRequest))` replace each other. Passing
`nil` allows closing. Call `Accept()`, `Cancel()` or `Defer()` on the request.
Returning without a decision cancels. After deferral, resolve once on the UI
thread. Repeated requests join the pending decision. Recursive calls on the
same form during the query return an error.

`form.CloseAsync(func(ui.CloseResult, error))` reports the final decision.
A launch error means no callback. Callbacks run in registration order after
the current callback returns, before automatic destruction. Explicit
`Destroy()` immediately invalidates the request and skips remaining callbacks
for that form. A panic stops delivery. Cleanup failures reach `app.Run()`.
During an accepted local close the window permits reads and silent value
writes only, plus destruction. Another Close returns CloseAccepted. Other
windows continue running.

### Application exit

Closing a secondary window independently uses `ui.CloseReasonForm`. Main window
exit waits for those requests. A veto cancels exit. Windows already closed
stay closed. The application then asks the main form followed by all remaining
windows in first-show order, including hidden windows, with
`ui.CloseReasonApplication`. Each can veto. Post and dialogs remain available
during deferral, but new forms cannot open. Approved windows block input until
a veto. Programmatic edits do not revoke approval. The application must protect
any subsequent changes.

After all approvals Post returns `ui.ErrNotRunning`. Pending tasks and ordinary
notifications are cancelled. Final callbacks can read live properties and
write values silently. Show, Hide, launching dialogs, new CloseAsync calls,
geometry changes and reparenting return errors.

### Confirm closing on GTK4

Each form supports one open MessageDialog. Button labels are in Russian.
Choose `OK`, `OKCancel`, `YesNo`, `YesNoCancel` or `SaveDiscardCancel`.
Enter defaults to the first button. Escape and window dismissal return
`DialogCancel`. On Win32 the call returns `ui.ErrMessageDialogUnsupported`.
A launch error means no result callback, so cancel the deferred request
immediately. Here `save()` returns an error if saving fails.

```go
form.SetOnCloseRequest(func(q *ui.CloseRequest) {
    q.Defer()
    err := form.MessageDialog(ui.MessageDialogOptions{
        Message: "Save changes?", Kind: ui.MessageQuestion,
        Buttons: ui.SaveDiscardCancel, DefaultButton: ui.DialogCancel,
    }, func(choice ui.DialogResult, err error) {
        if err == nil && (choice == ui.DialogDiscard ||
            (choice == ui.DialogSave && save() == nil)) {
            q.Accept()
        } else {
            q.Cancel()
        }
    })
    if err != nil {
        q.Cancel()
    }
})
```
