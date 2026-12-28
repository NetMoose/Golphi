**English** | [Русский](../../ru/guides/form-designer.md)

# Form designer

The designer runs on Linux/amd64 in an X11 graphical session. File dialogs require GTK 4.10 or later. Use the Go version in [go.mod](../../../go.mod). The designer includes a control palette, a schematic canvas, and a property inspector. Run the application to see how its native controls look and behave.

## Install the designer

Install the published version from any directory:

```sh
CGO_ENABLED=0 go install github.com/NetMoose/Golphi/cmd/golphi-designer@latest
golphi-designer
```

If the shell cannot find `golphi-designer`, add Go's binary directory to `PATH`. It is `GOBIN` when set, or the `bin` directory under the first `GOPATH` entry otherwise. To install a fixed version, use `@v0.0.1-alpha` in place of `@latest`.

## Open an existing form

The walkthroughs below use files from a Golphi checkout. From the repository root, open the [Hello form](../../../examples/designer-hello/hello.form.json) with the installed designer. You can also select the form with **Открыть** (Open). Drag a control to move it or drag the lower-right corner of its border to resize it. Click **Сохранить как…** (Save As) and save a copy as `my.form.json` in the Golphi root.

```sh
golphi-designer examples/designer-hello/hello.form.json
```

Run the [designer Hello example](../../../examples/designer-hello/main.go) from the same directory:

```sh
CGO_ENABLED=0 go run ./examples/designer-hello -form my.form.json
```

Enter a name and click **Поздороваться** (Greet). The label displays a greeting. If you move the button in the designer and save the form, the same handler works with the new layout the next time you run the example.

The [note settings example](../../../examples/designer-notes/main.go) demonstrates ComboBox, ListBox, Memo, and CheckBox. List items go on separate lines, indices start at zero, and leaving the initial index blank lets the list start with no selection.

```sh
golphi-designer examples/designer-notes/notes.form.json
CGO_ENABLED=0 go run ./examples/designer-notes
```

## Preview anchored controls

Use a designer and library that support v2 forms. From the repository root, open the [anchored example](../../../examples/designer-notes/anchored.form.json) and run it separately.

```sh
CGO_ENABLED=0 go run ./cmd/golphi-designer examples/designer-notes/anchored.form.json
CGO_ENABLED=0 go run ./examples/designer-notes -form examples/designer-notes/anchored.form.json
```

1. Select the form. Above the canvas, enable **Изменять размер** (Allow resizing) and enter a 640×420 minimum for the original 900×600 form. Apply the properties. Leave both fields empty for the system minimum. A missing dimension, zero or a value above the original size is invalid.
2. Select the list. Check **Слева**, **Сверху** and **Снизу** (left, top and bottom) to preserve its width. Select all four edges for the Memo. Apply each edit.
3. Click **Минимальный размер** (Minimum size). At the same scale, the Memo shrinks from 630×470 to 370×290. Controls outside their parent are clipped and counted next to the client size. Geometry changes, insertion and deletion are unavailable in this mode.
4. Click **Исходный размер** (Original size). Switching preserves the document and its unsaved status. The switch is hidden without an explicit minimum.

Older `.form.json` files stay at version 1 until new properties are applied. The designer upgrades to version 2 without automatic downgrade. The `app.golphi.json` version stays at 1. In v2, form fields `resizable` and `minClientSize` (an object with `width` and `height`) are optional. A visual control's `anchors` array takes unique names from `left`, `top`, `right`, `bottom`. Omitting the field selects left and top. Use `[]` to remove all anchors. Only original coordinates are saved. See [geometry and events](../reference/components.md).

## Work on a project with several forms

Project mode keeps a list of forms and marks the main one. Try the [main window and settings example](../../../examples/designer-project/app.golphi.json). Start the designer from the checkout root, then run the application in another terminal.

```sh
CGO_ENABLED=0 go run ./cmd/golphi-designer examples/designer-project/app.golphi.json
```

```sh
cd examples/designer-project
CGO_ENABLED=0 go run ./cmd/myapp
```

Click **Open Settings** and change the text in the settings window. The main window displays the new value. The handler is in the [example's main.go](../../../examples/designer-project/cmd/myapp/main.go).

To make your own project, start with an existing Go module that can resolve the current Golphi version. In the designer, click **Новый проект…** (New project), select its `go.mod`, and enter the command name. In the project panel, choose **Добавить форму…** (Add form) or **Импортировать JSON…** (Import JSON). Select a form and click **Назначить главной** (Set as main).

**Создать Go-каркас** (Create Go scaffold) prompts you to save edits and creates `cmd/<command>/main.go`, bindings in `internal/forms`, and a shared `internal/src_forms/embed.go`. The form files live alongside `embed.go`. Run your command with `CGO_ENABLED=0 go run ./cmd/<command>` from the module root. Add handlers in your own `main.go` and use `app.Show` to open additional windows.

**Обновить привязки** (Refresh bindings) changes the project's bindings only. Check calls to removed constructors in your Go code after renaming or excluding a form. Changing the main form affects the next creation of a missing `main.go`. Edit the existing entry point yourself when you want to change startup. For layout-only edits, save the JSON and rebuild.

If a project or form file changes on disk after opening, the designer asks you to reopen the project before saving or generating.

## Create an application in a separate Go module

1. Create a new `$HOME/golphi-first-app` directory and add Golphi by following the [quick start steps](quick-start.md#add-golphi-to-a-separate-module).
2. From your new module directory, start the installed designer with a blank form:

   ```sh
   golphi-designer
   ```

3. Add an Edit, a Button, and a Label from **Палитра** (Palette). Move each control away from its starting position before adding the next, and leave room in the label for the greeting. Select each control, set its **Имя в Go** (Go name) to `Name`, `Greet`, or `Result` respectively, and click **Применить свойства** (Apply properties). You can give the Button a `Greet` caption in the **Текст** (Text) field.
4. Click **Сохранить** (Save) and choose `main.form.json` in your module directory. The designer prompts for a file on the first save. Subsequent clicks on **Сохранить** write to the selected path. Click **Создать Go-каркас** (Generate Go scaffold). The designer writes `main.go` and `main_form_gen.go` next to the form. The bindings embed the JSON in the binary and expose each control as a field with its Go type.
5. In `main.go`, add this handler immediately before `return f.Run()`:

   ```go
   f.Greet.SetOnClick(func() {
       f.Result.SetText("Hello, " + f.Name.Text() + "!")
   })
   ```

6. Build and run the application from your module directory:

   ```sh
   cd "$HOME/golphi-first-app"
   CGO_ENABLED=0 go mod tidy
   CGO_ENABLED=0 go build -o golphi-first-app .
   ./golphi-first-app
   ```

Enter `Ada` and click the button. The label should display `Hello, Ada!`. This application uses Edit, Button, and Label, so you can also [build it for Windows](windows.md).

If you change a control's layout or initial text, save the form and rebuild. If you add or remove a control or change its type or Go name, save the form, click **Обновить привязки** (Update bindings), and rebuild. The designer updates `main_form_gen.go` and your handlers stay in `main.go`.

To connect a form manually, use the [Hello source](../../../examples/designer-hello/main.go) as a template. `forms.Document.Build` returns the form and a map of components. Use the **ID компонента** (Component ID) from the inspector as the map key.

## Add a file dialog

1. Choose `OpenDialog` or `SaveDialog` in the palette. The component appears in the **Диалоги** (Dialogs) list below the canvas.
2. Select the component in the list. Fill in **Имя в Go** (Go name), **Заголовок диалога** (Dialog title), and **Шаблоны (по одному в строке)** (Patterns, one per line). For example, enter `*.json` as a pattern. Click **Применить свойства** (Apply properties), save the form, and update the bindings. The name `OpenDialog1` generates an `f.OpenDialog1` field of type `*ui.OpenDialog`.
3. For a form with an `OpenButton` button and a `Status` label, add the following handler to `main.go` before `f.Run()`:

   ```go
   f.OpenButton.SetOnClick(func() {
       err := f.OpenDialog1.Show(func(path string, err error) {
           switch {
           case err != nil:
               f.Status.SetText(err.Error())
           case path != "":
               f.Status.SetText(path)
           }
       })
       if err != nil {
           f.Status.SetText(err.Error())
       }
   })
   ```

`SaveDialog.Show` selects a path for your code to write to. On cancellation, the result callback receives an empty path and `nil`.

To open the dialog in a specific directory, set `ui.FileDialogOptions.InitialPath` to an absolute path ending in `/`, such as `/tmp/`, and pass the options to `f.OpenDialog1.SetOptions` before `f.Run()`. The call replaces all dialog options, so include the title and file patterns again if needed. See the [file dialog reference](../reference/components.md#file-dialogs) for callback rules and platform support.

## Confirm a save on GTK4

1. In the example application above, add another button with Go name `Ask` and caption “Save”. Choose `MessageDialog` in the palette. It appears under the canvas in **Диалоги** (Dialogs). The designer saves the form in v2 format.
2. Set the Go name to `ConfirmSave`, the title to “File”, **Сообщение** (Message) to “Save changes?” and **Дополнительный текст** (Detail) to “You have unsaved changes”. Above the canvas, choose `MessageQuestion` for **Вид** (Kind) and `SaveDiscardCancel` for **Кнопки** (Buttons). Select `DialogCancel` for **Кнопка по умолчанию** (Default button) in the inspector.
3. Click **Применить свойства** (Apply properties), **Сохранить** (Save) and **Обновить привязки** (Update bindings). Both standalone and project forms gain a `ConfirmSave` field of type `*ui.MessageDialog`. Your `main.go` stays intact.
4. Import `"github.com/NetMoose/Golphi/ui"` in `main.go` and insert this handler before `return f.Run()`. It displays the selected action in the label. Your application handles writing the file.

   ```go
   f.Ask.SetOnClick(func() {
       err := f.ConfirmSave.Show(func(result ui.DialogResult, err error) {
           if err != nil {
               f.Result.SetText(err.Error())
               return
           }
           switch result {
           case ui.DialogSave:
               f.Result.SetText("Save")
           case ui.DialogDiscard:
               f.Result.SetText("Discard")
           case ui.DialogCancel:
               f.Result.SetText("Cancel")
           }
       })
       if err != nil {
           f.Result.SetText(err.Error())
       }
   })
   ```

5. Rebuild and run as above. Click Save and press Enter. The label should read `Cancel`. Open the dialog again and choose **Сохранить** (Save). The label should read `Save`.
