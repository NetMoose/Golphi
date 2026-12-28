## MODIFIED Requirements

### Requirement: Close query decides whether a form closes

Форма SHALL поддерживать один общий слот для SetOnCloseRequest(func(*CloseRequest)) и `SetOnCloseQuery(func() bool)` по действующему правилу замены и отключения через nil. Нативный запрос закрытия и `Close()` SHALL использовать одну проверку на UI-потоке. Для данной формы результат true или отсутствие обработчика SHALL разрешать закрытие. Результат false SHALL отменять действия исходного запроса до начала закрытия или остановки. Изменения, выполненные самим обработчиком, отмене не подлежат.

#### Scenario: Query rejects a native or programmatic request
- **WHEN** пользователь нажимает крестик или код вызывает Close(), а текущий OnCloseQuery возвращает false
- **THEN** исходный запрос не скрывает и не уничтожает форму, не начинает остановку, не закрывает приём Post и не отменяет ожидающие задачи или уведомления

#### Scenario: Handler updates a property before rejecting close
- **WHEN** OnCloseQuery изменяет заголовок формы и возвращает false
- **THEN** форма остаётся открытой с изменённым заголовком

#### Scenario: Query is replaced or disabled
- **WHEN** обработчик заменяют или отключают через SetOnCloseQuery(nil)
- **THEN** следующий запрос проверяет текущий обработчик, а при его отсутствии закрытие разрешено

#### Scenario: Main query alone decides application exit
- **WHEN** главная форма единственная и её обработчик принимает закрытие
- **THEN** согласование завершено, приложение переходит в Closing

#### Scenario: Main approval starts additional queries
- **WHEN** проверяется закрытие главной формы при открытых или скрытых дополнительных формах
- **THEN** согласие главной формы требует дальнейшего согласования с остальными участниками выхода

### Requirement: Programmatic close reports its outcome

Close() (CloseResult, error) SHALL возвращать CloseAccepted при окончательном согласии, CloseCancelled при отказе и ClosePending при ожидании, без ошибки для штатных исходов. Сбои очистки при выходе возвращает Application.Run().

#### Scenario: Application confirms a main form close
- **WHEN** все участники разрешили выход синхронно
- **THEN** Close главной формы возвращает CloseAccepted, nil, очистка завершается в Run

#### Scenario: Handler calls Close again on the same form
- **WHEN** внутри проверки повторяют Close той же формы
- **THEN** возвращаются CloseCancelled и ошибка без повторного входа и без изменения исходного решения

#### Scenario: Pending request
- **WHEN** после Defer повторяют Close или нажимают крестик
- **THEN** новой проверки нет, Close возвращает ClosePending, nil

### Requirement: Close query uses the application panic policy

Паника OnCloseQuery, OnCloseRequest или callback CloseAsync SHALL начинать аварийную остановку по правилам application-failure.

#### Scenario: The close query panics
- **WHEN** OnCloseQuery паникует при запросе закрытия
- **THEN** приложение применяет общую политику паники обработчика, а Run возвращает исходное значение паники и её стек с доступной диагностикой очистки

## ADDED Requirements

### Requirement: Deferred decision on the UI thread

У формы SHALL быть не более одного активного CloseRequest. Reason() различает CloseReasonForm и CloseReasonApplication. Accept() разрешает, Cancel() отменяет, Defer() оставляет запрос до решения на UI-потоке. Возврат без решения и без Defer означает отмену. Уничтожение инвалидирует запрос.

#### Scenario: Resolve once
- **WHEN** после Defer вызывают Accept, затем Cancel
- **THEN** действует только первое окончательное решение, поздние ответы безопасны

#### Scenario: Replace query
- **WHEN** после SetOnCloseQuery назначают SetOnCloseRequest, завершающийся без решения
- **THEN** вызывается только последний обработчик, запрос отменён, nil отключает общий слот

### Requirement: Final close callbacks

CloseAsync(done func(CloseResult, error)) error SHALL присоединяться к ожидающему запросу. Ошибка запуска возвращается сразу без вызова done. При штатном завершении каждый принятый callback SHALL получить окончательное решение на UI-потоке один раз в порядке регистрации после выхода из текущего callback до автоматического уничтожения формы, включая главную. Явный Destroy() отменяет все ещё не начатые callbacks этой формы. Отменить принятое решение нельзя.

#### Scenario: Two callers
- **WHEN** форма остаётся живой до доставки двух подписок на один запрос, завершившийся отказом
- **THEN** обе получают CloseCancelled, nil без повторной проверки

#### Scenario: Accepted main
- **WHEN** общий выход согласован и главную форму явно не уничтожают
- **THEN** зарегистрированные callbacks получают CloseAccepted, nil при живой форме до обычной остановки

#### Scenario: Explicit destruction wins
- **WHEN** у одного отложенного запроса две подписки и первый callback вызывает Destroy() своей формы
- **THEN** Destroyed() сразу возвращает true, первый callback продолжает работу, второй не начинается, повторный Destroy() безопасен

#### Scenario: Failure
- **WHEN** первый callback вызывает panic
- **THEN** не начатые callbacks отменяются, Run сохраняет панику, стек и диагностику очистки
