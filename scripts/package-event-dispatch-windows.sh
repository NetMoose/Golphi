#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p artifacts
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c -o "$stage/ui.test.exe" ./ui
cp scripts/verify-event-dispatch-windows.ps1 "$stage/"
cat >"$stage/HOWTO-RU.md" <<'HOWTO'
# Проверка диспетчера Golphi на Windows x64

1. Распакуйте архив в доступную для записи папку. Go и права администратора не нужны.
2. Откройте PowerShell в этой папке на интерактивном рабочем столе и выполните

   `powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\verify-event-dispatch-windows.ps1`

3. Дождитесь завершения. Окна открываются и закрываются автоматически. Не вводите текст и не нажимайте кнопки в них.
4. Ожидается PASS 4/4 за четыре отдельных запуска. SKIP считается ошибкой.
5. При любом результате пришлите всю созданную папку logs-* с версией ОС и четырьмя журналами. Если скрипт прервался, приложите вывод консоли.
HOWTO
(cd "$stage" && zip -q dispatch.zip ui.test.exe verify-event-dispatch-windows.ps1 HOWTO-RU.md)
mv "$stage/dispatch.zip" artifacts/event-dispatch-windows-amd64.zip
