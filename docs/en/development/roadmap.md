**English** | [Русский](../../ru/development/roadmap.md)

# Roadmap

The first working Linux designer delivers the milestone from the [original design](../../archive/project/design.md#161-ближайший-рубеж-mvp-с-визуальным-редактором-на-linux), from a blank form to running your own application with a handler. This scope includes editing and saving forms, the extended GTK4 palette, loading components into Go, file dialogs, and generating a Go scaffold with refreshable bindings. The [form designer guide](../guides/form-designer.md) covers the workflow and the [archive](../../archive/README.md) holds evidence from previous checks.

Full E0 and the full E1 verification suite (T-01–T-09) remain planned. The [original design](../../archive/project/design.md#162-долгосрочные-этапы) records the long-term stages E0–E5 and their criteria.

[Accepted decisions](#accepted-decisions-for-the-current-scope) · [Index of open questions](#index-of-open-questions)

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

The original IDs are preserved. The [main specifications](../../../openspec/specs) define current behavior.

### Platforms and distribution

| ID | What remains to decide |
| --- | --- |
| Q-03 | Which other Linux distributions to include in the matrix and which minimum system requirements to specify for them. Wayland support and native verification. |
| Q-12 | Whether to add a Qt backend, how to select a backend in Auto mode, and which architectures and platforms to add. |

### Startup, errors, and events

| ID | What remains to decide |
| --- | --- |
| Q-04 | UI thread, readiness, and repeat-run policy beyond the MVP, including post-exit state. The final Post receiver, rejection types, waiting for results, individual task cancellation, an API for owned tasks, queue capacity, overload, and fairness. |
| Q-05 | Constructor, materialization, and setter errors outside the accepted scope. Public error types and diagnostic access, stack representation, aggregation and ordering, and how callers distinguish recoverable from fatal `SetParent` outcomes. Dependent cleanup order, identification of dependencies, retries, unreleased resources, hangs, timeouts, and interruption. Standalone Destroy failures and internal failures outside the accepted cases. Which operations to allow after a fatal SetParent before callback exit, and how to handle a subsequent panic in that callback. |
| Q-06 | Signatures for additional events, distinguishing changes from code and user input, mutual component updates, relative ordering of Post, native events, and OnChange, fairness, diagnostics for endless updates, and unspecified combinations, including notifications on normal shutdown beyond the MVP. |

### Components, windows, and layout

| ID | What remains to decide |
| --- | --- |
| Q-07 | The exact `Hide` result, calls on other forms from `OnCloseQuery`, and cleanup diagnostics when only a secondary form closes. |
| Q-08 | Final signatures for creating Application and assigning the main form, general modality, nested loops, and an API for awaiting modal results. [Open design questions](../../../openspec/changes/archive/2026-12-05-implement-modeless-forms/design.md#open-questions) |
| Q-09 | Final layout API, resizing and geometry for attached controls, and runtime DPI changes. Preserving the caret and selection when recreating Edit, including direct moves and detach/reattach, a public API for these positions, and further SetText guarantees for attached fields. |

Shutdown, destruction, and transfer rules for the single-form tree are accepted. Changing or omitting `Owner` and transferring components between forms or applications are deferred until the tree model expands. The archived register retains questions about cycle checks in the expanded model, attachment to a container that has yet to be displayed, cascade order, and general native-object lifecycle and rollback guarantees. [Dynamic tree scope](../../../openspec/changes/archive/2026-11-20-implement-dynamic-component-tree/design.md#open-questions) · [Original register](../../archive/project/design.md#17-открытые-вопросы)

### Form format, designer, and integration quality

| ID | What remains to decide |
| --- | --- |
| Q-10 | Long-term form format contract, backward compatibility, and migrations. |
| Q-13 | Final designer scope and an API for third-party components. Extending the designer to Windows and other platforms, preview fidelity, undo and redo, and further improvements. |
| Q-14 | Accessibility, IME, localization, and native integration quality criteria. |

The historical open-question lists remain available in the archives for [destruction and events](../../../openspec/changes/archive/2026-10-27-define-destruction-and-event-failure-contract/design.md#open-questions), [Post](../../../openspec/changes/archive/2026-10-27-define-post-dispatch-contract/design.md#open-questions), [cleanup](../../../openspec/changes/archive/2026-10-27-define-cleanup-failure-contract/design.md#open-questions), and the [dynamic tree](../../../openspec/changes/archive/2026-11-20-implement-dynamic-component-tree/design.md#open-questions).
