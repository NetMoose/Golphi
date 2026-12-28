**English** | [Русский](../../ru/guides/notes.md)

# Linux notes editor

Open a local collection, search titles and text, and save all entries in one JSON file. Use the Go version in [go.mod](../../../examples/notes/go.mod), Linux amd64 and system GTK 4.10 or later. Run the designer from the same Golphi checkout.

## Run on a copy

From the repository root, run these commands in one terminal.

```sh
cd examples/notes
export CGO_ENABLED=0
go list -m github.com/NetMoose/Golphi
work=$(mktemp -d)
cp sample.json "$work/notes.json"
go run ./cmd/notes "$work/notes.json"
```

Look for `=> ../..` in the output of `go list`. The example uses the local library. Run its tests from the separate module in `examples/notes`. Without an argument the application starts with one in-memory note and prompts for a destination on the first save. With a file open, Save replaces the entire file.

## Layout and generation

In a second terminal, open the [project](../../../examples/notes/app.golphi.json) from the repository root.

```sh
CGO_ENABLED=0 go run ./cmd/golphi-designer examples/notes/app.golphi.json
```

1. Select MainForm and switch from **Исходный размер** (Original size) to **Минимальный размер** (Minimum size). As the form changes from 900×560 to 680×400, the list stays 224 units wide and Memo changes from 628×390 to 408×230. Restore the original size.
2. After closing the app, run `sha256sum cmd/notes/main.go` in the first terminal. Save the form and click **Обновить привязки** (Update bindings). Run the checksum command again. The hashes should match.
3. Run `go test -count=1 ./...`, `go vet ./...`, `go build ./...` and start the application again on the same copy.

To recreate the project, create `examples/my-notes` alongside `examples/notes` and copy just the example's `go.mod` and `go.sum` there. In the [designer](form-designer.md), click **Новый проект…** (New project), select the copied `go.mod`, set the command to `notes` and save the project with MainForm. Close the designer. Copy the [layout](../../../examples/notes/internal/src_forms/main.form.json) over the empty form at `internal/src_forms/main.form.json`. Reopen the new `app.golphi.json`, check the size and click **Создать Go-каркас** (Create Go scaffold). To add behavior, copy `internal/collection`, `sample.json` and the contents of [cmd/notes](../../../examples/notes/cmd/notes) to the new module, replacing the fresh entry point. The designer generates the bindings in `internal/forms` and embeds the form through `internal/src_forms`.

## Check your edits

1. Select the second “Маяк” with the sunset text. Type `sunset` in the search box and append `zz`. The list empties and the status reads “Скрыта фильтром” (Hidden by filter). Edit the text on the right, clear the search and check that the same note is selected.
2. Select another row and switch back. The asterisk in the window title tracks changes to the whole file. While typing in Memo, resize to the minimum and back. Text and focus should survive.
3. Close the window. Enter selects **Отмена** (Cancel). Click **Открыть…** (Open), select **Не сохранять** (Discard) and cancel the file chooser. Edits remain. Selecting a valid file replaces the collection. Any new edits made during selection trigger another confirmation.
4. Close again and select **Сохранить** (Save). Run `go run ./cmd/notes "$work/notes.json"`. All five entries and your edits should be present. If reading or writing fails, check the status and the full error in the terminal.

The [form handlers](../../../examples/notes/cmd/notes/editor.go) map rows to IDs. [File operations](../../../examples/notes/cmd/notes/files.go) check current fields before deferred OnChange delivery. The data file contains a nonempty array of objects with string fields `id`, `title`, `text`. IDs must be unique and titles single-line. This example edits existing entries and does not provide commands to add or delete them.

Titles are limited to 65,534 UTF-8 bytes to avoid GTK4 truncation. Save to a regular file. The example refuses to overwrite a symbolic link and replaces the file using a temporary file with mode `0600`.
