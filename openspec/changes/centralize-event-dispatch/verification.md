# Проверка centralize-event-dispatch

## Автоматические проверки

Linux Mint 22.3 amd64, Go 1.26.5. В рабочей ветке прошли следующие команды.

```sh
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go vet ./...
go test -race -count=1 ./ui ./internal/backend ./internal/backend/gtk4
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
openspec validate centralize-event-dispatch --strict
```

В повторном прогоне race использован GORACE=atexit_sleep_ms=0 для дочерних процессов. Подставные часы и backend проверяют границу снимка, отмену и повторную постановку, 8 вызовов в порции, 32 за проход, границы 4 и 10 мс, пробуждение при засыпании, очистку и блокировку вложенного прохода. Проверены лимиты 1024 и 2, конкурентные вызовы, Stop и отказ Wake.

## Нативный GTK4

Системная GTK 4.14.5, X11 через Xvfb 21.1.12, GDK_BACKEND=x11, GTK_A11Y=none, CGO_ENABLED=0. Каждый тест запускался отдельным процессом на изолированном дисплее. Пример команды из корня проекта после подстановки переменной и имени из таблицы.

```sh
CGO_ENABLED=0 go test -c -o /tmp/gol-ui.test ./ui
xvfb-run -a env GDK_BACKEND=x11 GTK_A11Y=none GOLPHI_NATIVE_DISPATCH=1 /tmp/gol-ui.test -test.v -test.run='^TestNativeDispatchStress$' -test.timeout=35s
```

| Тест | Переменная со значением 1 | Результат |
|---|---|---|
| TestNativeCoreIntegration | GOLPHI_NATIVE_CORE | PASS. Выход из простоя, отложенная доставка и освобождение трёх peer |
| TestNativeModelessApplication | GOLPHI_NATIVE_MODELESS | PASS. Две формы, скрытие, восстановление и отмена закрытия |
| TestNativeNotificationChainWithoutPost | GOLPHI_NATIVE_DISPATCH | PASS. Один клик, два последовательных прохода 18 и 19, ни одного Post |
| TestNativeDispatchStress | GOLPHI_NATIVE_DISPATCH | PASS. Непрерывная цепочка Post, ввод в Memo и закрытие из OnClick. Счётчик задач при вводе 44711, при закрытии 100954 |
| TestNativeDynamicTreeIntegration | GOLPHI_NATIVE_TREE | PASS. Перенос и отсоединение поддерева, включая проверки устаревших событий с инъекцией |
| TestNativeExtendedControlsIntegration | GOLPHI_NATIVE_DESIGNER | PASS. Выбор, отметки, многострочный текст и повторное присоединение |

Пропусков нет. Счётчики относятся к конкретному запуску, порог производительности не установлен. Xvfb выдал предупреждения libEGL об отсутствии DRI3. Ручная проверка не проводилась.

## Windows amd64

Кросс-сборка приложения и тестовых бинарников ui и win32 прошла. Нативные результаты пока отсутствуют. Для задач 4.4–4.6 нужны четыре отдельных PASS на Windows без SKIP, версия ОС и архитектура.

Из корня проекта выполнить `scripts/package-event-dispatch-windows.sh`. В распакованном архиве `artifacts/event-dispatch-windows-amd64.zip` следовать HOWTO-RU.md. Скрипт формирует logs-* с окружением и результатами первых четырёх тестов таблицы. В нагрузочном сценарии Win32 получает ввод через Edit. SHA256 выданного ui.test.exe — `605d5331646237b195d18958359aca600932795ca44c350d3c6033260d4602db`.
