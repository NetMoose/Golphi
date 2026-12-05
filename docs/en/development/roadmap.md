**English** | [Русский](../../ru/development/roadmap.md)

# Roadmap

The first working Linux designer delivers the milestone from the [original design](../../archive/project/design.md#161-ближайший-рубеж-mvp-с-визуальным-редактором-на-linux), from a blank form to running your own application with a handler. This scope includes editing and saving forms, the extended GTK4 palette, loading components into Go, file dialogs, and generating a Go scaffold with refreshable bindings. The [form designer guide](../guides/form-designer.md) covers the workflow and the [archive](../../archive/README.md) holds evidence from previous checks.

After verifying this workflow, the original design leaves expansion to Windows and other platforms, advanced layout, preview fidelity, undo and redo, designer polish, and internal contracts for separate decisions. The [original design](../../archive/project/design.md#162-долгосрочные-этапы) records the long-term stages E0–E5 and their criteria. Full E0 and the full E1 verification suite (T-01–T-09) remain planned.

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

## Open questions

This register covers the full library. Decisions for the current UI, form documents, designer, and Windows appearance apply within the scope of their specifications. The [original decision register](../../archive/project/design.md#18-реестр-проектных-предложений) lists accepted decisions D-01–D-14 and proposed ADRs ADR-001–ADR-008.

| ID | What remains to decide |
| --- | --- |
| Q-03 | The verified configuration is Linux Mint 22.3 / amd64 / X11 with GTK 4.14.5. File dialogs require GTK 4.10 or later. Verification on Wayland and other distributions remains open. [MVP matrix](../../../openspec/specs/native-ui-runtime/spec.md) |
| Q-04 | Bootstrap, readiness, and UI thread enforcement beyond the MVP, post-exit state, and subsequent Run calls. The final Post receiver, rejection types, result waiting, individual cancellation, owned tasks, queue capacity, overload, and fairness remain open. The MVP defines the startup thread, readiness after preparation, one Run attempt, and cancellation on shutdown. |
| Q-05 | Constructor, materialization, and setter errors outside the accepted scope, public diagnostics types and API, stack representation, aggregation, ordering, and distinguishing recoverable and fatal causes. Dependent cleanup order, how to identify dependencies, retries, unreleased resources, hangs, timeouts, and interruption. Standalone Destroy and internal failures outside the accepted startup, shutdown, cleanup, and SetParent cases remain open. |
| Q-06 | Event signatures beyond `func()` for current controls, Program/User, mutual updates, ordering across Post, native events, and OnChange, fairness, diagnostics for endless updates, and unspecified combinations. In the single-form tree, successful reattachment resets the text comparison baseline, including within the same callback. The current replacement, cancellation, and repeat delivery rules apply, including cancellation of pending OnChange on normal shutdown. |
| Q-07 | General Close, Hide, and exit policies and remaining destruction details. Closing the main form stops the current runtime. |
| Q-08 | Multiple windows, a public Application, general modality, and nested loops. Native file selection has a narrower contract of its own. |
| Q-09 | Final layout API, resizing and geometry for attached controls, and runtime DPI changes. Current geometry is fixed with startup scaling. |
| Q-10 | Long-term form format and compatibility guarantees. The current implementation provides versioned single-form JSON, stable IDs, and typed Go bindings. |
| Q-11 | System or bundled Linux runtime distribution. The current scope uses system GTK4. |
| Q-12 | Qt, Auto backend selection, and additional architectures or platforms. |
| Q-13 | Final designer scope and an API for third-party components. |
| Q-14 | Accessibility, IME, localization, and native integration quality criteria. |

The single-form tree already defines graph validation, moves to a detached panel, recoverable rollback and shutdown on fatal `SetParent`, and the guarantees for preserving input. For the general model, cycle checks, changing Owner, ownerless components, transfers between forms and applications, attachment to a container that has yet to be displayed, cascade order, and general peer lifecycle and rollback rules remain open. Deferred items include preserving the caret and selection when recreating `Edit` during direct transfer or detach/reattach, a public API for these positions, and any further guarantees for `SetText` on an attached field. Further decisions cover calls after a fatal `SetParent` before the callback exits and a later panic in that callback. [Dynamic tree open questions](../../../openspec/changes/archive/2026-11-20-implement-dynamic-component-tree/design.md#open-questions)

See the archived [destruction and event](../../../openspec/changes/archive/2026-10-27-define-destruction-and-event-failure-contract/design.md#open-questions), [Post](../../../openspec/changes/archive/2026-10-27-define-post-dispatch-contract/design.md#open-questions), and [cleanup failure](../../../openspec/changes/archive/2026-10-27-define-cleanup-failure-contract/design.md#open-questions) decisions for how the smaller contracts developed and which parts remain open. The [main specifications](../../../openspec/specs) define current behavior.
