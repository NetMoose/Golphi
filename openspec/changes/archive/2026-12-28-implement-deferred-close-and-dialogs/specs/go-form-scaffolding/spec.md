## ADDED Requirements

### Requirement: Typed message dialog bindings

Генератор SHALL предоставлять поле *ui.MessageDialog по имени в Go с проверкой ID и типа при загрузке в одиночном и проектном режимах. Обновление привязок сохраняет пользовательский main.go.

#### Scenario: Regenerate confirmation
- **WHEN** форме добавляют MessageDialog с именем ConfirmSave и обновляют привязки
- **THEN** приложение может вызвать f.ConfirmSave.Show с обработчиком результата, существующие обработчики в main.go сохранены
