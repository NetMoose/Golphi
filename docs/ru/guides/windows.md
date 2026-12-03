**Русский** | [English](../../en/guides/windows.md)

# Сборка для Windows

Golphi использует системные Win32 DLL на Windows/amd64. Для готового EXE нужен графический сеанс Windows. Для сборки нужен Go версии из [go.mod](../../../go.mod) и доступные Go-модули. `CGO_ENABLED=0` позволяет собрать приложение без C-компилятора и Windows SDK.

## Собрать и запустить пример

Из корня Golphi в Windows PowerShell соберите [Hello](../../../examples/hello/main.go) и запустите его:

```powershell
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
go build -ldflags '-H windowsgui' -o hello.exe ./examples/hello
if ($LASTEXITCODE -eq 0) { Start-Process -FilePath .\hello.exe -Wait }
```

Из корня Golphi на Linux можно собрать тот же EXE и перенести его на Windows:

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui" -o hello.exe ./examples/hello
```

Для своего приложения из [редактора форм](form-designer.md) соберите текущий пакет из каталога с его `go.mod`:

```sh
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui" -o golphi-first-app.exe .
```

В PowerShell для своего приложения используйте тот же набор переменных окружения, подставьте `golphi-first-app.exe` и укажите `.` в качестве пакета. Флаг `-H windowsgui` выбирает графическую подсистему для запуска из Проводника. Для консольных тестовых EXE этот флаг опускают.

## Встроить манифест оформления

[Hello](../../../examples/hello), [Dynamic tree](../../../examples/dynamic-tree) и [Windows appearance](../../../examples/windows-appearance) уже содержат `app.manifest.xml`, `winres.json` и готовый `rsrc_windows_amd64.syso`. Go включает этот ресурс автоматически при сборке Windows/amd64. Встроенный манифест подключает Common Controls v6 и позволяет передавать пользователю один EXE.

Для нового приложения возьмите за основу [app.manifest.xml](../../../examples/hello/app.manifest.xml) и [winres.json](../../../examples/hello/winres.json) из Hello, поместите их в каталог пакета `main` и укажите собственное имя в `assemblyIdentity` приложения. Если манифест уже есть, добавьте в его `assembly` следующую зависимость Common Controls или обновите существующую. Сохраните настройки DPI, прав и остальные ресурсы. В конфигурации ресурсного файла укажите путь к XML относительно самого JSON в записи `RT_MANIFEST` → `#1` → `0409`. В EXE нужен один манифест приложения.

```xml
<dependency>
  <dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls"
        version="6.0.0.0" processorArchitecture="*"
        publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly>
</dependency>
```

[Модуль tools/winres](../../../tools/winres/go.mod) закрепляет версию `go-winres`. После изменения XML или JSON примеров Golphi запустите из корня репозитория:

```sh
./scripts/generate-windows-resources.sh
```

Для собственного приложения укажите абсолютный путь к локальному checkout Golphi и запустите генератор из каталога пакета `main`. Генератор запускается на хосте, а `--arch amd64` задаёт архитектуру Windows-ресурса. Используйте созданный `rsrc_windows_amd64.syso` вместо ресурса со старым манифестом и пересоберите приложение.

```sh
golphi='/absolute/path/to/Golphi'
CGO_ENABLED=0 GOWORK=off GOFLAGS=-mod=readonly GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)" \
  go -C "$golphi/tools/winres" tool go-winres make --in "$PWD/winres.json" --out "$PWD/rsrc" --arch amd64
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui" -o golphi-first-app.exe .
```

На Windows из каталога пакета `main` выполните эквивалентные команды в новой сессии PowerShell:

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

## Проверить системное оформление

При включённых visual styles манифест Common Controls v6 даёт тематизированные контролы. Без него приложение может запуститься с классическим оформлением. В обоих случаях Win32 использует для Button, Edit и Label системный UI-шрифт для DPI запуска. Границы контролов задаются через `SetBounds` в логических единицах. Оставляйте место для текста и проверяйте его в нативном окне при нужных масштабах.

Чтобы проверить оформление и обрезку текста, соберите пакет `./examples/windows-appearance` той же командой, что и Hello, и запустите его на Windows отдельно при 100% и 150%. Проверка кросс-сборки подтверждает компиляцию. Оформление и взаимодействие проверяются в рабочем графическом сеансе Windows. Точные требования и свидетельства предыдущих проверок доступны в [спецификации оформления Windows](../../../openspec/specs/windows-native-appearance/spec.md) и [указателе архива](../../archive/README.md).
