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

## Подключить Golphi в отдельном модуле

В новом каталоге инициализируйте свой модуль и явно выберите ветку Golphi:

```sh
mkdir -p "$HOME/golphi-first-app"
cd "$HOME/golphi-first-app"
go mod init example.com/golphi-first-app
CGO_ENABLED=0 go get github.com/NetMoose/Golphi@develop
go list -m github.com/NetMoose/Golphi
```

У Golphi пока нет тегов выпусков. Указание `@develop` выбирает нужную ветку даже при том, что ветка по умолчанию в репозитории — `master`. Go записывает в `go.mod` псевдоверсию конкретного коммита, которую используют последующие сборки. Чтобы обновить зависимость, повторите `go get github.com/NetMoose/Golphi@develop` и проверьте новую версию. Если прокси вернул прежнюю версию ветки, укажите хеш нужного коммита. Ниже проверенный коммит с поддержкой Go-каркаса редактора:

```sh
CGO_ENABLED=0 go get github.com/NetMoose/Golphi@a23af3cb7d47
go list -m github.com/NetMoose/Golphi
```

Для этого коммита ожидается `v0.0.0-20261203152447-a23af3cb7d47`.

Чтобы запустить код Hello из отдельного модуля, скопируйте [main.go примера](../../../examples/hello/main.go) в каталог с вашим `go.mod` и выполните:

```sh
CGO_ENABLED=0 go mod tidy
CGO_ENABLED=0 go build -o golphi-first-app .
./golphi-first-app
```

Чтобы собрать приложение со своей формой, используйте шаги [руководства по редактору](form-designer.md) в новом каталоге. Поддержку контролов и правила работы с ними описывает [справка по компонентам](../reference/components.md).
