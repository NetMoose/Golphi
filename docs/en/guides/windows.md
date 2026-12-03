**English** | [Русский](../../ru/guides/windows.md)

# Build for Windows

Golphi uses system Win32 DLLs on Windows/amd64. The finished EXE needs a Windows graphical session. To build it, use the Go version in [go.mod](../../../go.mod) and make sure Go can access its modules. With `CGO_ENABLED=0`, you can build the application without a C compiler or Windows SDK.

## Build and run an example

From the repository root in Windows PowerShell, build and run [Hello](../../../examples/hello/main.go):

```powershell
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
go build -ldflags '-H windowsgui' -o hello.exe ./examples/hello
if ($LASTEXITCODE -eq 0) { Start-Process -FilePath .\hello.exe -Wait }
```

From the repository root on Linux, build the same EXE and copy it to Windows:

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui" -o hello.exe ./examples/hello
```

For your own application from the [form designer](form-designer.md), build the current package from the directory containing its `go.mod`:

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui" -o golphi-first-app.exe .
```

In PowerShell, use the same environment variables for your own application, change the output name to `golphi-first-app.exe`, and use `.` as the package. The `-H windowsgui` flag selects the graphical subsystem for Explorer launches. Omit the flag for console test executables.

## Embed a visual styles manifest

[Hello](../../../examples/hello), [Dynamic tree](../../../examples/dynamic-tree), and [Windows appearance](../../../examples/windows-appearance) already include `app.manifest.xml`, `winres.json`, and a generated `rsrc_windows_amd64.syso`. Go includes this resource automatically in Windows/amd64 builds. The embedded manifest declares the Common Controls v6 dependency and lets you distribute a single EXE.

For a new application, copy Hello's [app.manifest.xml](../../../examples/hello/app.manifest.xml) and [winres.json](../../../examples/hello/winres.json) into the `main` package directory and set your application's `assemblyIdentity` name. If the application has a manifest already, add the following dependency to its `assembly` or update its existing Common Controls entry. Preserve your DPI settings, privileges, and other resources. Under `RT_MANIFEST` → `#1` → `0409`, configure the XML path relative to the JSON file. The EXE needs one application manifest.

```xml
<dependency>
  <dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls"
        version="6.0.0.0" processorArchitecture="*"
        publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly>
</dependency>
```

The [tools/winres module](../../../tools/winres/go.mod) pins the `go-winres` version. After changing XML or JSON in the Golphi examples, run the following command from the repository root:

```sh
./scripts/generate-windows-resources.sh
```

For your application, set the absolute path to your Golphi checkout and run the generator from the `main` package directory. The generator runs on the host. The `--arch amd64` option selects the Windows resource architecture. Replace the resource containing the old manifest with the generated `rsrc_windows_amd64.syso` and rebuild your application.

```sh
golphi='/absolute/path/to/Golphi'
CGO_ENABLED=0 GOWORK=off GOFLAGS=-mod=readonly GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)" \
  go -C "$golphi/tools/winres" tool go-winres make --in "$PWD/winres.json" --out "$PWD/rsrc" --arch amd64
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui" -o golphi-first-app.exe .
```

On Windows, run the equivalent commands from the `main` package directory in a new PowerShell session:

```powershell
$golphi = 'C:\absolute\path\to\Golphi'
$env:CGO_ENABLED = '0'
$env:GOWORK = 'off'
$env:GOFLAGS = '-mod=readonly'
$env:GOOS = go env GOHOSTOS
$env:GOARCH = go env GOHOSTARCH
go -C "$golphi/tools/winres" tool go-winres make --in "$PWD/winres.json" --out "$PWD/rsrc" --arch amd64
if ($LASTEXITCODE -ne 0) { throw 'go-winres make failed' }
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
go build -ldflags '-H windowsgui' -o golphi-first-app.exe .
```

## Check the system appearance

With visual styles enabled, the Common Controls v6 manifest activates themed controls. An application without it can start with the classic appearance. In both cases Win32 applies the system UI font for the startup DPI to Button, Edit, and Label. Set control bounds with `SetBounds` in logical units. Allow room for text and inspect the native window at the scales you support.

To check appearance and text clipping, build `./examples/windows-appearance` using the same command as for Hello and run it separately on Windows at 100% and 150%. Cross-compiling verifies the build. Check appearance and interaction in a Windows graphical session. See the [Windows appearance specification](../../../openspec/specs/windows-native-appearance/spec.md) and [archive index](../../archive/README.md) for precise requirements and previous verification records.
