[English](../README.md) | **Русский**

# Golphi

![Логотип Golphi](../logo/golphi-icon-256.png)

Golphi — экспериментальная библиотека нативного GUI для Go с компонентной моделью в духе Delphi VCL. Можно описать форму на Go или собрать её в редакторе на Linux, сгенерировать каркас приложения и дописать обработчики событий.

Общий API для Windows и Linux поддерживает одну главную форму, кнопки, подписи, поля ввода и панели. Backend GTK4 на Linux также поддерживает флажки, выпадающие и обычные списки, многострочные поля и нативные файловые диалоги.

```sh
CGO_ENABLED=0 go run ./examples/hello
```

- [Быстрый старт](ru/guides/quick-start.md)
- [Визуальный редактор и генерация Go-привязок](ru/guides/form-designer.md)
- [Сборка и запуск редактора заметок на Linux](ru/guides/notes.md)
- [Сборка и оформление приложений Windows](ru/guides/windows.md)
- [Справка по компонентам и событиям](ru/reference/components.md)
- [Архитектура](ru/development/architecture.md) · [Разработка](ru/development/workflow.md) · [Дорожная карта](ru/development/roadmap.md)
- [Архив документации](archive/README.md)

[Лицензия MIT](../LICENSE).
