**English** | [Русский](../../ru/guides/quick-start.md)

# Quick start

Golphi uses native GTK4 controls on Linux and Win32 controls on Windows. To build it, use the Go version in [go.mod](../../../go.mod) or later (currently 1.26.5). Go needs access to its modules on the first download. The commands use `CGO_ENABLED=0` and require no C compiler.

## Run examples from a checkout

Check out the `develop` branch to try the examples. Run these commands from the Golphi repository root after cloning.

```sh
git clone --branch develop https://github.com/NetMoose/Golphi.git
cd Golphi
```

On Linux/amd64, you need a graphical session and the GTK4 runtime library `libgtk-4.so.1` with its dependencies. If the window fails to open, run the example from a terminal in the graphical session to see GTK loading or startup errors. On systems with `ldconfig`, check for GTK with this command:

```sh
ldconfig -p | grep -F 'libgtk-4.so.1'
```

Build and run the two examples in turn:

```sh
CGO_ENABLED=0 go build -o /tmp/golphi-hello ./examples/hello
/tmp/golphi-hello
CGO_ENABLED=0 go build -o /tmp/golphi-dynamic-tree ./examples/dynamic-tree
/tmp/golphi-dynamic-tree
```

In [Hello](../../../examples/hello/main.go), enter a name and click **Поздороваться** (Greet). The label immediately reports that work has started and shows the result about two seconds later. [Dynamic tree](../../../examples/dynamic-tree/main.go) demonstrates adding, moving, and removing controls while the form is running.

On Windows/amd64, you need a graphical session. The examples use system DLLs. See the [Windows guide](windows.md) for PowerShell commands and cross-compilation from Linux.

## Add Golphi to a separate module

Initialize your module in a new directory and explicitly select the Golphi branch:

```sh
mkdir -p "$HOME/golphi-first-app"
cd "$HOME/golphi-first-app"
go mod init example.com/golphi-first-app
CGO_ENABLED=0 go get github.com/NetMoose/Golphi@develop
go list -m github.com/NetMoose/Golphi
```

Golphi has no release tags yet. Requesting `@develop` selects that branch even though the repository defaults to `master`. Go records a pseudo-version for the selected commit in `go.mod`, and subsequent builds use it. To update the dependency, rerun `go get github.com/NetMoose/Golphi@develop` and check the new version. If the proxy returns an older version of the branch, use the desired commit hash. The following verified commit supports generating a Go scaffold in the designer:

```sh
CGO_ENABLED=0 go get github.com/NetMoose/Golphi@a23af3cb7d47
go list -m github.com/NetMoose/Golphi
```

The expected version for this commit is `v0.0.0-20261203152447-a23af3cb7d47`.

To run the Hello code from a separate module, copy the [example's main.go](../../../examples/hello/main.go) into the directory containing your `go.mod` and run:

```sh
CGO_ENABLED=0 go mod tidy
CGO_ENABLED=0 go build -o golphi-first-app .
./golphi-first-app
```

To build an application with your own form, follow the [form designer guide](form-designer.md) in a new directory. See the [component reference](../reference/components.md) for supported controls and their behavior.
