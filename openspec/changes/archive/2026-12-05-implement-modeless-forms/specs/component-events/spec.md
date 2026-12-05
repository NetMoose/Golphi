## ADDED Requirements

### Requirement: Close query decides whether a form closes
Форма SHALL поддерживать один обработчик `SetOnCloseQuery(func() bool)` по действующему правилу замены и отключения через nil. Нативный запрос закрытия и `Close()` SHALL использовать одну проверку на UI-потоке. Результат true или отсутствие обработчика SHALL разрешать закрытие. Результат false SHALL отменять действия исходного запроса до начала закрытия или остановки. Изменения, выполненные самим обработчиком, отмене не подлежат.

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
- **WHEN** проверяется закрытие главной формы при открытых или скрытых дополнительных формах
- **THEN** решение принимает только OnCloseQuery главной формы, а после разрешения все окна закрываются без дополнительных запросов

### Requirement: Programmatic close reports its outcome
`Close() (closed bool, err error)` SHALL возвращать false, nil при отмене и true, nil при принятом запросе. Принятое закрытие дополнительной формы SHALL означать её логическое уничтожение, а принятие закрытия главной формы SHALL означать начало остановки. Сбои очистки при выходе SHALL возвращаться из Application.Run().

#### Scenario: Application confirms a main form close
- **WHEN** Close() главной формы принимает запрос
- **THEN** метод возвращает true, nil, а результат очистки приложения становится доступен из Run

#### Scenario: Handler calls Close again on the same form
- **WHEN** во время OnCloseQuery код повторно вызывает Close() той же формы
- **THEN** вложенный вызов возвращает false и ненулевую ошибку, повторного OnCloseQuery нет, исходный запрос решается по результату первого обработчика

### Requirement: Close query uses the application panic policy
Паника OnCloseQuery SHALL начинать аварийную остановку по правилам application-failure.

#### Scenario: The close query panics
- **WHEN** OnCloseQuery паникует при запросе закрытия
- **THEN** приложение применяет общую политику паники обработчика, а Run возвращает исходное значение паники и её стек с доступной диагностикой очистки
