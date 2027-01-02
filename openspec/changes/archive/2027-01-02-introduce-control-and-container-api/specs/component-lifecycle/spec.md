# Spec Delta

## MODIFIED Requirements

### Requirement: General ownership and container roles
Owner SHALL иметь роль ui.Component, Parent — ui.Container. ui.Control и ui.Container SHALL независимо встраивать ui.Component. Form SHALL быть только контейнером из этих двух ролей, Panel — обеими. У обычного компонента Owner SHALL оставаться обязательным и неизменяемым на этом этапе. NewForm создаёт корень без Owner. Это не фиксирует навсегда политику полной библиотеки.

#### Scenario: Different owner and parent
- **WHEN** кнопка создана с Owner panelA, а Parent назначается panelB с той же корневой формой
- **THEN** Owner остаётся panelA, Parent становится panelB, прежний каскад уничтожения действует по обеим связям

#### Scenario: Invalid constructor owner
- **WHEN** конструктору обычного компонента передан пустой или уничтоженный Owner
- **THEN** возникает panic до регистрации компонента и любых нативных действий

#### Scenario: Roles in a mixed collection
- **WHEN** приложение проверяет типы компонентов через ui.Component
- **THEN** Label, Button, Edit, CheckBox, ComboBox, ListBox и Memo поддерживают только ui.Control из двух ролей, Panel поддерживает обе, Form только ui.Container, а OpenDialog, SaveDialog и MessageDialog ни одну

## ADDED Requirements

### Requirement: Control geometry and parenting
ui.Component SHALL сохранять Owner() Component, Destroy(), Destroyed() bool и закрытую идентичность. Parent() Container SHALL перейти из ui.Component в ui.Control. ui.Control SHALL также предоставлять SetParent(Container) error, Bounds() (x, y, width, height int), SetBounds(x, y, width, height int) error, Anchors() Anchors и SetAnchors(Anchors) error с действующими гарантиями времени жизни, потока и отката.

#### Scenario: Generic client
- **WHEN** приложение получает отсоединённый Edit как ui.Component и проверяет его роль ui.Control
- **THEN** через ui.Control оно видит Parent() равным nil, задаёт геометрию, привязки и родителя и читает их без приведения к Edit

### Requirement: Local control enumeration
ui.Container SHALL предоставлять ControlCount() int, Control(index int) Control и Controls() []Control для непосредственных визуальных детей по локальному Z-order от заднего плана (0) к переднему без пропусков. Учёт SHALL зависеть от Parent независимо от Owner, видимости, обрезки и присоединения контейнера к форме. Control вне [0, ControlCount()) SHALL вызывать panic. Обычные обращения к уничтоженному контейнеру SHALL вызывать panic.

#### Scenario: Direct children only
- **WHEN** панель содержит Edit и вложенную Panel с кнопкой, а ещё один Edit только принадлежит внешней панели
- **THEN** у внешней панели два ребёнка, у вложенной один, после отсоединения внешней панели её собственная коллекция сохраняется

#### Scenario: Invalid index
- **WHEN** индекс отрицателен, равен количеству детей либо больше него, включая индекс 0 для пустого контейнера
- **THEN** Control вызывает panic без изменения коллекции

### Requirement: Control snapshots and tree transactions
Controls SHALL возвращать независимый снимок ссылок на сами контролы в порядке Control(i) без продления их логической жизни. Успешное новое присоединение SHALL помещать контрол впереди. Отсоединение и логическое уничтожение SHALL сразу исключать его, сохраняя взаимный порядок остальных. Повторный SetParent текущему родителю и обычная ошибка SHALL сохранять обе коллекции и их порядок.

#### Scenario: Insertion and rollback
- **WHEN** B создана после A, но присоединена раньше A, и попытка переноса B из [B,A] к другому контейнеру откатилась
- **THEN** Control(0) возвращает исходную B, Control(1) исходную A, целевой контейнер не изменился, повторное назначение прежнего родителя B сохраняет порядок

#### Scenario: Successful transfer
- **WHEN** B переносится из [B,A] к [C]
- **THEN** в источнике остаётся [A], а получатель перечисляет [C,B]

#### Scenario: Independent snapshot
- **WHEN** клиент переставляет записи в снимке и уничтожает один контрол во время callback
- **THEN** перестановка не меняет дерево, новый снимок уже исключает уничтоженный контрол, старый сохраняет ссылку с Destroyed() равным true

### Requirement: Logical container client size
ui.Container SHALL предоставлять ClientSize() (width, height int) и SetOnResize(func()) с действующей доставкой anchored-layout. Клиентский размер SHALL отражать полную логическую область без декоративных границ независимо от обрезки и нативного минимума темы.

#### Scenario: Clipped panel
- **WHEN** из панели без рамки 400×300 в родителе видно только 250×300 и затем восстанавливается полная видимость без изменения размера
- **THEN** через ui.Container в обоих состояниях доступно 400×300, изменение обрезки само по себе не создаёт OnResize

### Requirement: Initial native stacking
При первом показе формы, динамическом присоединении и повторной материализации поддерева нативное наложение детей каждого контейнера SHALL совпадать с порядком Control(i). Среди перекрывающихся доступных целей в глубине общей области ввод получает передняя. При обычном отказе переноса исходное наложение сохраняется.

#### Scenario: Opposite attachment before display
- **WHEN** перекрывающиеся кнопки A и B созданы в таком порядке, присоединены B, A и показаны впервые
- **THEN** Control(1) возвращает A, сверху видна A и клик внутри пересечения получает только A, в том числе после повторной материализации их панели
