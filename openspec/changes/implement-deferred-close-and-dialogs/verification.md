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

Кросс-сборка приложения и двух тестовых бинарников прошла. Нативная проверка
пункта 4.4 ожидает журнал modeless.log из комплекта modeless-windows-amd64.zip.
На рабочем столе Windows с GOLPHI_NATIVE_MODELESS=1 должны пройти
TestNativeModelessWindows из internal/backend/win32 и TestNativeModelessApplication
из ui без пропусков. MessageDialog в этом изменении реализован только для GTK4.
