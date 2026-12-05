**Русский** | [English](../../en/guides/quick-start.md)

# Быстрый старт

Golphi использует нативные контролы GTK4 на Linux и Win32 на Windows. Для сборки нужен Go версии из [go.mod](../../../go.mod) или новее (сейчас 1.26.5) и доступ к Go-модулям при первой загрузке. Команды используют `CGO_ENABLED=0` и обходятся без компилятора C.

## Запустить примеры из checkout

Для просмотра примеров возьмите ветку `develop` и выполняйте команды из корня Golphi.

```sh
git clone --branch develop https://github.com/NetMoose/Golphi.git
cd Golphi
```

На Linux/amd64 нужен графический сеанс и установленная библиотека GTK4 `libgtk-4.so.1` с зависимостями. При отсутствии окна запустите пример из терминала в графическом сеансе, чтобы увидеть ошибку загрузки GTK или запуска. На системах с `ldconfig` наличие GTK можно проверить так:

```sh
ldconfig -p | grep -F 'libgtk-4.so.1'
```

Соберите и по очереди запустите два примера:

```sh
CGO_ENABLED=0 go build -o /tmp/golphi-hello ./examples/hello
/tmp/golphi-hello
CGO_ENABLED=0 go build -o /tmp/golphi-dynamic-tree ./examples/dynamic-tree
/tmp/golphi-dynamic-tree
```

В [Hello](../../../examples/hello/main.go) введите имя и нажмите «Поздороваться». Метка сразу сообщит о начале работы, а примерно через две секунды покажет результат. [Динамическое дерево](../../../examples/dynamic-tree/main.go) показывает добавление, перенос и удаление контролов во время работы формы.

На Windows/amd64 нужен графический сеанс. Примеры используют системные DLL. Команды PowerShell и кросс-сборки из Linux приведены в [руководстве по Windows](windows.md).

### Проверить пример с немодальными окнами

На Linux запустите [пример](../../../examples/modeless-forms/main.go) командой `CGO_ENABLED=0 go run ./examples/modeless-forms`. На Windows/amd64 соберите и запустите его в PowerShell.

```powershell
$env:CGO_ENABLED = "0"
go build -ldflags="-H windowsgui" -o golphi-modeless.exe ./examples/modeless-forms
.\golphi-modeless.exe
```

1. Нажмите **Open Settings**, измените текст и нажмите **Hide Settings**. Кнопка **Open Settings** снова откроет окно с тем же текстом. Если окно уже видно, эта кнопка выводит его на передний план.
2. Нажмите **Toggle permission to close Settings**, затем крестик в заголовке окна настроек. Окно останется открытым. Снова переключите разрешение и закройте его. При следующем открытии появится новая форма.
3. Нажмите **Hide both windows for 3 seconds**. Главное окно вернётся через `ui.Post`.
4. Нажмите **Toggle permission to exit**, чтобы запретить выход, затем крестик в заголовке главного окна. Приложение продолжит работу. Восстановите разрешение, оставьте настройки открытыми или скрытыми и закройте главное окно. Приложение завершится и закроет оба окна.

## Подключить Golphi в отдельном модуле

В новом каталоге инициализируйте свой модуль и подключите последнюю опубликованную версию Golphi:

```sh
mkdir -p "$HOME/golphi-first-app"
cd "$HOME/golphi-first-app"
go mod init example.com/golphi-first-app
CGO_ENABLED=0 go get github.com/NetMoose/Golphi@latest
go list -m github.com/NetMoose/Golphi
```

Go записывает выбранную версию в `go.mod`. Для обновления повторите ту же команду, а для фиксированной версии укажите тег:

```sh
CGO_ENABLED=0 go get github.com/NetMoose/Golphi@v0.0.1-alpha
go list -m github.com/NetMoose/Golphi
```

Чтобы запустить код Hello из отдельного модуля, скопируйте [main.go примера](../../../examples/hello/main.go) в каталог с вашим `go.mod` и выполните:

```sh
CGO_ENABLED=0 go mod tidy
CGO_ENABLED=0 go build -o golphi-first-app .
./golphi-first-app
```

Чтобы собрать приложение со своей формой, используйте шаги [руководства по редактору](form-designer.md) в новом каталоге. Поддержку контролов и правила работы с ними описывает [справка по компонентам](../reference/components.md).
