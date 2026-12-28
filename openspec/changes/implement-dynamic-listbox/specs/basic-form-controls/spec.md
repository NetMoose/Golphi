## ADDED Requirements

### Requirement: Live ListBox replacement

ListBox на GTK4 SHALL поддерживать SetItems, SetSelectedIndex и SetItemsAndSelection(items []string, index int) error до показа, в отсоединённом состоянии и во время работы на UI-потоке. Последний метод SHALL заменять пункты и выбор как единое состояние. Недопустимый индекс возвращает ошибку без изменения списка или выбора.

#### Scenario: Replace and select
- **WHEN** для старого списка из одного пункта задают три строки, две из них одинаковы, и индекс 2
- **THEN** выбран третий пункт нового списка без наблюдаемого промежуточного сброса, замена сохраняется при повторном присоединении

#### Scenario: Rejected replacement
- **WHEN** для нового списка длины 1 указан индекс 1 или меньше −1
- **THEN** метод возвращает ошибку, старые строки и выбор сохранены в UI и Go

#### Scenario: Clear selection
- **WHEN** передают пустой список и −1 либо вызывают SetItems с новым набором
- **THEN** SelectedIndex возвращает −1

### Requirement: Only user selection notifies

Программные операции ListBox MUST NOT вызывать OnChange ни синхронно, ни отложенно. Реальная смена выбора пользователем SHALL уведомлять один раз с доступным новым индексом.

#### Scenario: Filter and click
- **WHEN** из Post несколько раз обновляют список и выбор, затем пользователь выбирает другой пункт
- **THEN** единственный OnChange соответствует выбору пользователя

### Requirement: List updates preserve focus

Успешные программные SetItems, SetSelectedIndex и SetItemsAndSelection у работающего ListBox SHALL сохранять фокус текущего контрола, включая сам список.

#### Scenario: Continuous search
- **WHEN** пользователь вводит несколько символов в Edit, а список обновляется после каждого символа вплоть до пустой выдачи
- **THEN** все символы попадают в Edit без повторного клика, список не забирает фокус

#### Scenario: Focused list
- **WHEN** у сфокусированного списка заменяют строки и снимают выбор
- **THEN** фокус остаётся в ListBox, после заполнения клавиатурный выбор работает без клика
