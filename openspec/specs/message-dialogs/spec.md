# message-dialogs Specification

## Purpose

Позволить приложению получать решение пользователя о продолжении операции без блокировки цикла событий формы.

## Requirements

### Requirement: Asynchronous form messages

Form.MessageDialog(MessageDialogOptions, func(DialogResult, error)) error и MessageDialog.Show с таким же callback SHALL показывать диалог живой формы-владельца асинхронно без вложенного цикла. Ошибка запуска возвращается сразу без callback. Результат доставляется один раз на UI-потоке после выхода из текущего callback при живом владельце и разрешённой доставке.

#### Scenario: Dialog active
- **WHEN** форма ожидает ответа после Defer
- **THEN** Post продолжает работать, обработчик получает ответ или ошибку завершения

#### Scenario: Launch failure after deferral
- **WHEN** показ диалога после Defer сразу возвращает ошибку
- **THEN** обработчик результата не вызывается, вызывающий код может сразу выполнить Cancel() и затем повторить закрытие

#### Scenario: Owner destroyed
- **WHEN** форму уничтожают до ответа
- **THEN** диалог закрывается, поздняя доставка отменяется

### Requirement: Standard choices

Диалог SHALL поддерживать Title, Message, Detail, Kind, Buttons и кнопку по умолчанию из выбранного набора. Виды — MessageInfo, MessageWarning, MessageError, MessageQuestion. Наборы — OK, OKCancel, YesNo, YesNoCancel, SaveDiscardCancel. Выбранная кнопка определяет результат.

#### Scenario: Save decision
- **WHEN** показан SaveDiscardCancel
- **THEN** «Сохранить» даёт DialogSave, «Не сохранять» даёт DialogDiscard, отмена, Escape или крестик дают DialogCancel
