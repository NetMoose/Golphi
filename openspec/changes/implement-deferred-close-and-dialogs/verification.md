# Проверка отложенного закрытия и диалогов

28 декабря 2026 года. Linux Mint 22.3 amd64, GTK 4.14.5, X11/Xvfb.
База develop — 05a50e1.

## Автоматические проверки

Все команды прошли.

```sh
CGO_ENABLED=0 go test -count=1 ./...
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...
openspec validate implement-deferred-close-and-dialogs --strict
openspec validate --all --strict
git diff --check develop...HEAD
```

На тестовом драйвере проверены повторные запросы и рекурсия, подписки,
явное уничтожение, отложенные самостоятельные запросы до выхода, отказ
скрытого окна, блокировка ввода, тихая запись, переполнение Post и гонка
с остановкой, ошибки очистки и паника. Проверены чтение старых форм,
валидация v2 и сборка привязок в обоих режимах генерации.

## Нативная проверка Linux

При CGO_ENABLED=0 и GDK_BACKEND=x11 прошли без пропусков следующие тесты.

- На Xvfb с Metacity и GOLPHI_NATIVE_MODELESS=1 прошли TestNativeModelessWindows
  в internal/backend/gtk4 и TestNativeModelessApplication в ui. Проверены
  скрытое окно, отмена выхода, возврат ввода и повторное закрытие.
- GOLPHI_GTK_NATIVE=1 xvfb-run -a go test -count=1 -run '^TestNativeMessageDialog$' ./internal/backend/gtk4
  проверяет наборы кнопок, закрытие через gtk_window_close и уничтожение владельца.
- GOLPHI_NATIVE_DIALOG=1 go test -count=1 -run '^TestNativeMessageDialogCloseAsync$' ./ui
  запускает отдельный Xvfb для XTest. Проверены ошибка показа с явным Cancel,
  повторная попытка, Post во время Defer, Escape и Enter для DialogDiscard.

В дизайнере на Xvfb проверен общий сценарий инструкций ru/en с английским
текстом полей. После добавления ConfirmSave и обновления привязок main.go
совпал побайтно. Приложение собрано и запущено, Enter дал Cancel, кнопка
«Сохранить» дала Save. Два запроса закрытия изменённой формы редактора
открыли одно подтверждение. После отмены удалось повторить закрытие и
выйти без сохранения.

## Windows amd64

Пользователь запустил проверку на Windows 11 amd64 (10.0.26200.0)
28 декабря 2026 года в 10:31 UTC с `GOLPHI_NATIVE_MODELESS=1`.
В журнале `modeless.log` оба теста прошли без пропусков с кодом выхода 0.

- `TestNativeModelessWindows` (Win32) — PASS, 0,04 с.
- `TestNativeModelessApplication` (ui) — PASS, 0,56 с. Проверены восстановление
  после скрытия всех окон, отказ при отложенном выходе, восстановление ввода
  и освобождение ресурсов.

SHA-256 обоих исполняемых файлов в журнале совпали с файлами из
`modeless-windows-amd64.zip`. Пункт 4.4 выполнен. MessageDialog в этом
изменении реализован только для GTK4.
