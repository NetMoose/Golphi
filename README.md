**English** | [Русский](docs/README.ru.md)

# Golphi

![Golphi logo](logo/golphi-icon-256.png)

Golphi is an experimental native GUI library for Go with a Delphi VCL-inspired component model. Use Go to wire up events, or design a form on Linux, generate a Go starter and connect your own handlers.

The shared Windows and Linux API supports a single main form, buttons, labels, text fields and panels. The Linux GTK4 backend adds check boxes, drop-down lists, list boxes, multiline text fields and native file dialogs.

```sh
CGO_ENABLED=0 go run ./examples/hello
```

- [Quick start](docs/en/guides/quick-start.md)
- [Design a form and generate Go bindings](docs/en/guides/form-designer.md)
- [Build and run the Linux notes editor](docs/en/guides/notes.md)
- [Build and style a Windows application](docs/en/guides/windows.md)
- [Component and event reference](docs/en/reference/components.md)
- [Architecture](docs/en/development/architecture.md) · [Contributing](docs/en/development/workflow.md) · [Roadmap](docs/en/development/roadmap.md)
- [Documentation archive](docs/archive/README.md)

[MIT license](LICENSE).
