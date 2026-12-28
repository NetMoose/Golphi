# Proposal

## Why

При поиске работающий ListBox должен принимать новый набор строк вместе с выбором без промежуточного события.

## What Changes

- Разрешить динамические SetItems и SetSelectedIndex у ListBox на UI-потоке.
- Добавить SetItemsAndSelection с проверкой нового индекса и сохранением старого состояния при отказе.
- Сохранить пользовательский OnChange и тихую программную запись без смены фокуса.

## Capabilities

### New Capabilities

Нет.

### Modified Capabilities

- `basic-form-controls` — Атомарное обновление работающего ListBox.

## Impact

Этап 2 следует за implement-anchored-layout. Требуется диспетчер этапа 0. Привязки нужны для совместной проверки фильтрации при resize, сам API списка от геометрии не зависит. Изменятся ui и GTK4. ComboBox и формат формы сохраняют свои правила.
