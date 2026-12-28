**English** | [Русский](../../ru/development/architecture.md)

# Golphi architecture

Golphi provides its own Go component model over native Win32 and GTK4 windows and controls. Windows have a fixed size by default. On GTK4 you can enable resizing and anchor controls to parent edges. Extended controls and visual form design are available on Linux with GTK4. The [component reference](../reference/components.md) describes the public API and its limits.

## Tree and platform layer

Before `Form.Run`, the form and components exist as Go objects. The Owner relationship defines ownership, and the Parent relationship defines the visual tree. During Run, the core creates native objects for the form and attached tree. The backend holds platform handles and performs creation, property updates, event loop wakeups, and resource release.

The core checks relationships and runtime readiness, maps logical objects to native peers, moves subtrees transactionally, and filters preparation events and stale callbacks. The backend performs the platform-specific part of a move and applies an input snapshot where the contract calls for it. Win32 can move an existing HWND, and a backend that recreates an `Edit` preserves its text. The guarantees for text, focus, caret, and selection depend on the operation. The [lifecycle specification](../../../openspec/specs/component-lifecycle/spec.md) defines those limits.

All native Run operations and application callbacks run on the startup thread. The `Post` queue synchronizes background task admission with shutdown. The runtime suppresses application event delivery during preparation and cleanup, catches handler panics before control returns to native code, and collects exit diagnostics.

## Form documents and designer

Versioned JSON stores one form, component order, stable IDs, kinds, and initial properties. The `forms` package validates the document, builds ordinary `ui` components, and returns an index by ID. The application sets handlers in Go and calls `Form.Run`. The Linux designer edits the document, generates starter Go code, and regenerates typed bindings. Handwritten application logic lives separately from the bindings file. See the [form designer guide](../guides/form-designer.md) for the workflow.

## Source map

| Path | Purpose |
| --- | --- |
| [ui](../../../ui) | Public components, geometry, events, tree, Run, and Post |
| [internal/uithread](../../../internal/uithread) | Startup thread locking and checks |
| [internal/backend](../../../internal/backend) | Internal Driver and tree contracts, queue, and platform adapters for [GTK4](../../../internal/backend/gtk4) and [Win32](../../../internal/backend/win32) |
| [forms](../../../forms) | Document, validation, building components by ID, and binding names |
| [cmd/golphi-designer](../../../cmd/golphi-designer) and [internal/designersurface](../../../internal/designersurface) | Designer command and internal canvas interface |
| [internal/formscaffold](../../../internal/formscaffold) | Go scaffold generation and binding refresh |
| [examples](../../../examples) | Applications for running and verifying workflows |

[OpenSpec](../../../openspec/specs) holds the precise requirements. The [roadmap](roadmap.md) lists open questions, and the [archive](../../archive/README.md) holds the original design and evidence from previous stages.
