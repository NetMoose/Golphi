**English** | [Русский](../../ru/development/roadmap.md)

# Roadmap

The first working Linux designer delivers the milestone from the [original design](../../archive/project/design.md#161-ближайший-рубеж-mvp-с-визуальным-редактором-на-linux), from a blank form to running your own application with a handler. This scope includes editing and saving forms, the extended GTK4 palette, loading components into Go, file dialogs, and generating a Go scaffold with refreshable bindings. The [form designer guide](../guides/form-designer.md) covers the workflow and the [archive](../../archive/README.md) holds evidence from previous checks.

[Accepted decisions](#accepted-decisions-for-the-current-scope) · [Index of open questions](#index-of-open-questions)

## Next milestone: a small Linux application built with the designer

Build a small application in the Golphi designer, generate the Go scaffold, add handlers, and run it on the verified Linux configuration. Use the example to determine how the form and controls should respond to window resizing (Q-09) and which controls or designer operations are needed to finish the application (Q-13). The milestone requires a reproducible example with steps from editing to running the application and a testable resizing scenario.

The long-term stages E0–E5 and checks T-01–T-09 remain in the [original design](../../archive/project/design.md#162-долгосрочные-этапы).

## DOC-01

- [x] Bilingual documentation. Both editions, navigation, commands, and the migration of historical material were checked. Agreed on November 2, 2026 as work separate from the dynamic tree implementation.

English and Russian use paired pages, switchers in both directions, and shared links to code, OpenSpec, and historical evidence. Each PR updates both language versions together. Completion includes checking navigation, anchors, commands, and preservation of historical statuses. [Development workflow](workflow.md)

## WIN-01

- [x] Modern native Windows appearance. Implementation and native Windows acceptance at 100% and 150% are complete.

Agreed on November 13, 2026 after a manual check of the dynamic example. The work covers application manifest visual styles, the system UI font at startup DPI, and safe ownership of font resources. Acceptance covers appearance before and after the change, control sizing, text and Cyrillic without clipping, focus, and keyboard input. Builds use `CGO_ENABLED=0` without a C toolchain, GUI examples use `-ldflags="-H windowsgui"`, and test executables retain the console subsystem. Runtime DPI switching, custom themes, and additional platforms require separate decisions.

[WIN-01 results](../../archive/windows/win01-progress.md) · [Specification](../../../openspec/specs/windows-native-appearance/spec.md) · [Archived change](../../../openspec/changes/archive/2026-11-23-modernize-win32-appearance/proposal.md) · [PR #13 into develop](https://github.com/NetMoose/Golphi/pull/13)

## Q-01 — Go module path and licensing

- [x] The permanent Go module path is [`github.com/NetMoose/Golphi`](../../../go.mod). This path is used to add the library, install the designer, and generate Go imports.
- [x] Licensing is closed as a separate roadmap question. Golphi is distributed under the [MIT license](../../../LICENSE).

## Q-02 — Golphi independence and native bridges

- [x] Golphi defines the public Go API, the component model, event behavior, layout, and the form format.
- [x] Backends call platform APIs directly by default. When needed, a specific backend can use a prebuilt native bridge as an internal implementation detail. Applications use Golphi's Go API and build with `CGO_ENABLED=0`.

## Q-11 — GTK4 distribution

- [x] Golphi and the designer use the system GTK4 library and dependencies supplied by the distribution. File dialogs require GTK 4.10 or later. [Runtime requirements](../guides/quick-start.md) · [Designer guide](../guides/form-designer.md)

## Accepted decisions for the current scope

Q-01, Q-02, and Q-11 are closed. The table records the accepted decisions for the remaining questions within the current implementation. [Original decision register](../../archive/project/design.md#18-реестр-проектных-предложений)

| Area | Accepted and implemented |
| --- | --- |
| Q-03, Q-12 — platforms | Linux Mint 22.3 / amd64 / X11 with GTK 4.14.5 is the verified configuration. Windows uses Win32, and the initial scope was verified on Windows 11 / amd64. [MVP matrix](../../../openspec/specs/native-ui-runtime/spec.md#requirement-native-mvp-platform-matrix) |
| Q-04 — startup and Post | `ui` locks the startup thread. `Form.Run` starts one main form and allows one attempt per process once the admission checks pass. `ui.Post` accepts work after the form is ready and before shutdown, always queues it without recursion, and executes it on the UI thread. Sequential submissions follow FIFO. Ordinary Post tasks have no owner. Shutdown cancels tasks that have yet to start. [Startup](../../../openspec/specs/native-ui-runtime/spec.md) · [Post](../../../openspec/specs/post-dispatch/spec.md) |
| Q-05, Q-07 — shutdown and cleanup | An accepted close of the main form starts normal shutdown and closes every window, including hidden ones. A panic in a handler or Post starts failure shutdown. Cleanup after callback exit continues independent operations after failures. `Run` retains the primary cause and available cleanup diagnostics. Destruction is logically immediate and idempotent. Native release can wait until callback exit. [Startup and exit](../../../openspec/specs/native-ui-runtime/spec.md) · [Application failures](../../../openspec/specs/application-failure/spec.md) · [Lifecycle](../../../openspec/specs/component-lifecycle/spec.md) |
| Q-06 — events | Each event has one replaceable handler. Click and Change handlers use `func()`. Text changes in a handler are coalesced into a deferred notification. Shutdown, destruction, and detachment cancel pending delivery. Disabling the handler clears accumulated changes. Reattachment starts a new text comparison baseline. Direct moves between attached parents preserve it. [Events](../../../openspec/specs/component-events/spec.md) |
| Q-07, Q-09 — tree and geometry | In a single-form tree, the owner is immutable and the visual parent can change. `SetParent` validates the graph before native operations, moves subtrees transactionally, and starts shutdown if rollback fails. Direct moves preserve Edit text and focus within the contract. Moving an existing native Edit preserves its caret and selection. Detachment preserves text, and reattachment does not itself restore focus. Geometry is fixed, with scaling determined at startup. [Lifecycle](../../../openspec/specs/component-lifecycle/spec.md) |
| Q-07, Q-08 — windows and dialogs | `Application` starts the main form and shows additional modeless windows in one event loop. Showing a form again activates its existing window, Hide preserves it, and OnCloseQuery can cancel a close. GTK4 provides modal file selection with asynchronous results. The designer has nonvisual OpenDialog and SaveDialog components. [File dialogs](../../../openspec/specs/native-file-dialogs/spec.md) · [Form documents](../../../openspec/specs/form-documents/spec.md) · [Modeless window acceptance](../../../openspec/changes/archive/2026-12-05-implement-modeless-forms/tasks.md#5-итоговая-проверка) |
| Q-10, Q-13 — forms and designer | The project has version 1 single-form JSON with stable IDs, visual editing on Linux, typed Go scaffolding, and binding refresh that preserves the user's `main.go`. Existing forms without Go names can be opened and assigned names. Project mode supports editing several forms, selecting the main form by Go name, and generating one application scaffold. [Form format](../../../openspec/specs/form-documents/spec.md) · [Designer](../../../openspec/specs/visual-form-designer/spec.md) · [Go scaffolding](../../../openspec/specs/go-form-scaffolding/spec.md) · [Project file](../../../openspec/specs/designer-project-documents/spec.md) |
| Q-14 — native verification | Native acceptance covers the current scope, including input, focus, and Windows appearance at 100% and 150%. [Windows](../../../openspec/specs/windows-native-appearance/spec.md) · [Verification archive](../../archive/README.md) |

## Index of open questions

The original IDs are preserved. The [main specifications](../../../openspec/specs) define current behavior. Q-09 and Q-13 are the focus of the next milestone. The remaining questions stay open and can return to active work when a relevant use case arises.

### Platforms and distribution

| ID | What remains to decide |
| --- | --- |
| Q-03 | Which Linux configurations should join Mint 22.3 / amd64 / X11 in the support matrix? Define minimum system requirements and run native acceptance checks for each addition. Wayland support requires separate verification. |
| Q-12 | Which use cases require a new backend, platform, or architecture? Revisit Qt and automatic backend selection when a use case requires such an extension. |

### Startup, errors, and events

| ID | What remains to decide |
| --- | --- |
| Q-04 | Which use cases need more than the current startup, UI thread, and package-level Post contracts? Use those cases to refine readiness, post-exit state and repeat Run, the Post receiver and rejection types, results, individual cancellation, owned tasks, queue capacity, overload, and fairness. |
| Q-05 | What diagnostics do callers need for construction, materialization, setter, SetParent, and standalone Destroy failures? Public error types, diagnostic access, stack representation, error aggregation and ordering, and the distinction between recoverable and fatal SetParent outcomes remain open. Use concrete cases to refine dependent cleanup order and dependency identification, retries, unreleased resources, hangs, timeouts and interruption, other internal failures, and behavior after a fatal SetParent until callback exit, including a subsequent panic. |
| Q-06 | Which events and details about the source of a change do new controls need? Use concrete cases to refine signatures, mutual component updates, relative ordering of Post, native events and OnChange, fairness, diagnostics for notification cycles, and unspecified combinations, including notifications on normal shutdown beyond the accepted contract. |

### Components, windows, and layout

| ID | What remains to decide |
| --- | --- |
| Q-07 | Which operations on other forms are valid inside OnCloseQuery, and how should cleanup failures be reported when only a secondary form closes? Hide currently has the signature `Hide() error`. Its final result contract remains open. |
| Q-08 | How should an application open a custom modal form, which windows should it block, and how should the caller receive the result? Consider nested loops when choosing the modality API. Revisit the final signatures for creating Application and assigning the main form when the current API limits a concrete use case. [Open design questions](../../../openspec/changes/archive/2026-12-05-implement-modeless-forms/design.md#open-questions) |
| Q-09 | How should the form and its controls respond to resizing in the next Linux example? Use the example to determine the layout and geometry rules needed for attached controls. Runtime DPI changes, caret and selection when recreating Edit, including direct moves and detach/reattach, public access to these positions, and further SetText guarantees remain separate open questions. |

Shutdown, destruction, and transfer rules for the single-form tree are accepted. Changing or omitting `Owner` and transferring components between forms or applications are deferred until the tree model expands. The archived register retains questions about cycle checks in the expanded model, attachment to a container that has yet to be displayed, cascade order, and general native-object lifecycle and rollback guarantees. [Dynamic tree scope](../../../openspec/changes/archive/2026-11-20-implement-dynamic-component-tree/design.md#open-questions) · [Original register](../../archive/project/design.md#17-открытые-вопросы)

### Form format, designer, and integration quality

| ID | What remains to decide |
| --- | --- |
| Q-10 | What guarantees should existing `.form.json` and `app.golphi.json` files have across Golphi and designer upgrades? Define backward compatibility and migration rules when the first incompatible format change is needed. |
| Q-13 | Which controls or designer operations are needed to build the small Linux application in the next milestone? The final designer scope, an API for third-party components, preview fidelity, undo and redo, and porting the designer to Windows and other platforms remain open. |
| Q-14 | What testable requirements do supported applications need for accessibility, IME, and localization? Define native integration quality criteria for each of these areas. |

The historical open-question lists remain available in the archives for [destruction and events](../../../openspec/changes/archive/2026-10-27-define-destruction-and-event-failure-contract/design.md#open-questions), [Post](../../../openspec/changes/archive/2026-10-27-define-post-dispatch-contract/design.md#open-questions), [cleanup](../../../openspec/changes/archive/2026-10-27-define-cleanup-failure-contract/design.md#open-questions), and the [dynamic tree](../../../openspec/changes/archive/2026-11-20-implement-dynamic-component-tree/design.md#open-questions).
