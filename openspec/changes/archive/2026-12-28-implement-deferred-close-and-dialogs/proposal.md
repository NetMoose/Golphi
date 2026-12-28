# Proposal

## Why

Синхронный bool не позволяет дождаться сохранения без вложенного цикла. Сегодня при выходе дополнительные формы не могут защитить свои данные.

## What Changes

- Добавить MessageDialog через API формы, дизайнер и генератор.
- **BREAKING** Close возвращает CloseResult вместо bool. Добавить CloseRequest и CloseAsync, сохранить SetOnCloseQuery. Явный Destroy() отменяет ещё не начатые callbacks CloseAsync уничтожаемой формы.
- **BREAKING** Выход требует согласия всех окон, включая скрытые. Разделить согласование, Closing и очистку.

## Capabilities

### New Capabilities

- `message-dialogs` — Асинхронный диалог формы и компонент.

### Modified Capabilities

- `component-events` — Решение запроса и окончательный результат.
- `component-lifecycle` — Момент уничтожения дополнительной формы.
- `native-ui-runtime` — Двухфазный выход и Closing.
- `form-documents` — Описание MessageDialog.
- `visual-form-designer` — Невизуальный компонент в палитре.
- `go-form-scaffolding` — Типизированный доступ к диалогу.

## Impact

Этап 3 следует за implement-dynamic-listbox. Технические зависимости — диспетчер этапа 0 и формат v2 этапа 1. ListBox нужен будущему примеру, механизму закрытия он не требуется. Изменятся ui, циклы backend, формы, генератор, дизайнер и вызывающий код.
