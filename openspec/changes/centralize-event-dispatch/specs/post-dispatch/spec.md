## MODIFIED Requirements

### Requirement: Package Post for MVP
Golphi SHALL предоставлять ui.Post(func()) error и при запуске через Application.Run, и при Form.Run. API SHALL сохранять безопасность между goroutine, UI-выполнение, FIFO, отсутствие рекурсии и владельца, отказ nil. При открытом приёме допустимая задача SHALL приниматься при наличии места и успешном пробуждении.

#### Scenario: Worker posts through package API
- **WHEN** после готовности при открытом приёме фоновая goroutine вызывает ui.Post с допустимой функцией, есть место и пробуждение успешно
- **THEN** функция принимается и выполняется по существующему контракту Post, если не отменена

## ADDED Requirements

### Requirement: Application configures pending Post capacity
Application.SetPostQueueCapacity(n int) SHALL задавать положительную ёмкость до начала прошедшей проверки попытки Run. Неположительное значение или настройка после начала этой попытки SHALL вызывать panic. По умолчанию Application.Run и Form.Run SHALL допускать 1024 ожидающие задачи Post. В лимит SHALL входить все принятые и ещё не начатые задачи, включая остаток снимка. Место освобождается при извлечении на исполнение.

#### Scenario: Default limit
- **WHEN** до начала исполнения при успешном пробуждении последовательно отправляют 1025 допустимых задач с настройками по умолчанию
- **THEN** первые 1024 принимаются, последняя отклоняется без вытеснения предыдущих

#### Scenario: Configured limit and recovery
- **WHEN** при ёмкости 2 в снимке есть А и Б, выполняющаяся А отправляет В и Г
- **THEN** В занимает освободившееся место, Г отклоняется, Б выполняется перед В, В доступна со следующего прохода

#### Scenario: Invalid capacity or late change
- **WHEN** передают ноль или отрицательное число либо пытаются изменить ёмкость во время Run или после использованной попытки
- **THEN** setter вызывает panic

### Requirement: Nonblocking rejection distinguishes causes
Из любой goroutine ui.Post SHALL возвращать ошибки, распознаваемые errors.Is, в порядке проверки ui.ErrNilTask для nil, ui.ErrNotRunning при закрытом приёме, ui.ErrPostQueueFull при заполнении. При отказе нет ожидания свободного места, выполнения отклонённой задачи или аварийной остановки из-за переполнения. Сбой пробуждения SHALL возвращать ошибку без принятия. Внутренние уведомления и очистка MUST NOT расходовать ёмкость Post.

#### Scenario: Saturated queue on UI and worker threads
- **WHEN** очередь полна и UI-поток и фоновая goroutine отправляют по допустимой функции до освобождения места
- **THEN** оба вызова возвращают ui.ErrPostQueueFull, отложенный OnChange продолжает доставляться

#### Scenario: Admission races with stop
- **WHEN** заполненная очередь закрывается одновременно с Post
- **THEN** для корректной функции до закрытия при полной очереди возвращается ui.ErrPostQueueFull, после закрытия ui.ErrNotRunning, а для nil всегда ui.ErrNilTask

#### Scenario: Failed wake frees capacity
- **WHEN** пробуждение для единственного свободного места завершилось ошибкой
- **THEN** функция не исполняется и место остаётся доступным для следующей попытки
