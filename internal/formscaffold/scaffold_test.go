package formscaffold

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type testControl struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	GoName string `json:"goName"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func namedControl(kind, name string) testControl {
	return testControl{ID: "id_" + name, Kind: kind, GoName: name, Width: 100, Height: 34}
}

func createTestForm(t *testing.T, path string, controls ...testControl) {
	t.Helper()
	doc := struct {
		Version  int           `json:"version"`
		Title    string        `json:"title"`
		Width    int           `json:"width"`
		Height   int           `json:"height"`
		Controls []testControl `json:"controls"`
	}{Version: 1, Title: "Проверка", Width: 400, Height: 200, Controls: controls}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, path, data)
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestGenerateScaffoldAndRefresh(t *testing.T) {
	dir := t.TempDir()
	form := filepath.Join(dir, "main.form.json")
	main := filepath.Join(dir, "main.go")
	first := namedControl("Button", "Greet")
	createTestForm(t, form, first)
	originalJSON := readTestFile(t, form)
	created, err := Generate(form, true)
	if err != nil {
		t.Fatal(err)
	}
	if created.BindingsPath != filepath.Join(dir, "main_form_gen.go") || !created.MainCreated {
		t.Fatalf("unexpected result %+v", created)
	}
	for _, path := range []string{main, created.BindingsPath} {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			if imp.Name != nil && (imp.Name.Name != "_" || imp.Path.Value != `"embed"`) {
				t.Errorf("%s unexpectedly renames import %s to %s", path, imp.Path.Value, imp.Name.Name)
			}
		}
	}
	if !bytes.Equal(readTestFile(t, form), originalJSON) {
		t.Fatal("generator changed the saved form")
	}
	userMain := append(readTestFile(t, main), []byte("\n// User handler goes here.\n")...)
	writeTestFile(t, main, userMain)
	again, err := Generate(form, true)
	if err != nil || again.MainCreated || !bytes.Equal(readTestFile(t, main), userMain) {
		t.Fatalf("create did not preserve existing main.go: %+v, %v", again, err)
	}

	second := namedControl("Edit", "Name")
	createTestForm(t, form, first, second)
	refreshed, err := Generate(form, false)
	if err != nil || refreshed.MainCreated {
		t.Fatalf("refresh: %+v, %v", refreshed, err)
	}
	got := readTestFile(t, refreshed.BindingsPath)
	if !strings.Contains(string(got), ".Edit") || !bytes.Equal(readTestFile(t, main), userMain) {
		t.Fatal("refresh failed to add typed field or changed main.go")
	}

	second.X = 130
	createTestForm(t, form, second, first)
	if _, err := Generate(form, false); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readTestFile(t, refreshed.BindingsPath), got) {
		t.Fatal("the same bindings generated different Go code")
	}
	if err := os.Remove(main); err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(form, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(main); !os.IsNotExist(err) {
		t.Fatalf("refresh unexpectedly created main.go: %v", err)
	}
}

func TestGenerateRefusesConflictingOutputs(t *testing.T) {
	for _, item := range []struct {
		name, file, content string
	}{
		{"foreign bindings", "demo_form_gen.go", "package main\n"},
		{"other package", "main.go", "package other\n"},
		{"existing entry point", "entry.go", "package main\nfunc main() {}\n"},
		{"reserved main identifier", "other.go", "package main\nvar main int\n"},
		{"reserved generated type", "types.go", "package main\ntype MainForm struct{}\n"},
		{"reserved explicit import name", "other.go", "package main\nimport NewMainForm \"fmt\"\nvar _ = NewMainForm.Sprint\n"},
		{"bindings import conflict", "helpers.go", "package main\nvar bytes int\n"},
		{"starter import conflict", "helpers.go", "package main\nvar os int\n"},
	} {
		t.Run(item.name, func(t *testing.T) {
			dir := t.TempDir()
			form := filepath.Join(dir, "demo.json")
			createTestForm(t, form, namedControl("Button", "Greet"))
			conflict := filepath.Join(dir, item.file)
			writeTestFile(t, conflict, []byte(item.content))
			if res, err := Generate(form, true); err == nil || res.BindingsPath != "" || res.MainCreated {
				t.Fatalf("bad conflict result: %+v, %v", res, err)
			}
			if !bytes.Equal(readTestFile(t, conflict), []byte(item.content)) {
				t.Fatal("conflicting file changed")
			}
			if got, err := os.ReadDir(dir); err != nil || len(got) != 2 {
				t.Fatalf("unexpected files: %v, %v", got, err)
			}
		})
	}
}

func TestGenerateReservesMainFormMethodNames(t *testing.T) {
	dir := t.TempDir()
	form := filepath.Join(dir, "main.form.json")
	greet := namedControl("Button", "Greet")
	createTestForm(t, form, greet)
	res, err := Generate(form, true)
	if err != nil {
		t.Fatal(err)
	}
	before := readTestFile(t, res.BindingsPath)
	methods := filepath.Join(dir, "methods.go")
	writeTestFile(t, methods, []byte("package main\nfunc (*MainForm) Name() {}\nfunc (MainForm) Caption() {}\n"))
	for _, name := range []string{"Name", "Caption"} {
		createTestForm(t, form, greet, namedControl("Edit", name))
		if _, err := Generate(form, false); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("conflicting field %s: %v", name, err)
		}
		if !bytes.Equal(readTestFile(t, res.BindingsPath), before) {
			t.Fatal("bindings changed on conflict")
		}
	}
}

func TestGenerateRefusesSymlinkDestinations(t *testing.T) {
	for _, name := range []string{"main.go", "main_form_gen.go"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			form := filepath.Join(dir, "main.form.json")
			createTestForm(t, form, namedControl("Button", "Greet"))
			protected := filepath.Join(dir, "protected.txt")
			writeTestFile(t, protected, []byte("protected"))
			destination := filepath.Join(dir, name)
			if err := os.Symlink(protected, destination); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
			if _, err := Generate(form, true); err == nil {
				t.Fatal("generation unexpectedly accepted a symlink")
			}
			if b := readTestFile(t, protected); string(b) != "protected" {
				t.Fatal("symlink target changed")
			}
			if got, err := os.Readlink(destination); err != nil || got != protected {
				t.Fatalf("symlink removed: %q, %v", got, err)
			}
		})
	}
}

func TestGenerateRefusesBindingsOfAnotherForm(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "main.form.json"), filepath.Join(dir, "main.json")
	both := namedControl("Button", "Greet")
	createTestForm(t, first, both)
	res, err := Generate(first, true)
	if err != nil {
		t.Fatal(err)
	}
	before := readTestFile(t, res.BindingsPath)
	createTestForm(t, second, both)
	if _, err := Generate(second, false); err == nil {
		t.Fatal("generation accepted binding file owned by another form")
	}
	if !bytes.Equal(readTestFile(t, res.BindingsPath), before) {
		t.Fatal("bindings changed")
	}
	third := filepath.Join(dir, "different.json")
	createTestForm(t, third, both)
	if _, err := Generate(third, false); err == nil {
		t.Fatal("generation accepted a second scaffold in one package")
	}
}

func TestGeneratedApplicationBuildsAndChecksStaleBindings(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("extended controls run on Linux/amd64")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), fmt.Appendf(nil,
		"module scaffold.test\n\ngo 1.26.5\nrequire github.com/NetMoose/Golphi v0.0.0\nreplace github.com/NetMoose/Golphi => %q\n", root))
	writeTestFile(t, filepath.Join(dir, "go.sum"), readTestFile(t, filepath.Join(root, "go.sum")))
	form := filepath.Join(dir, "Моя форма.form.json")
	controls := []testControl{
		namedControl("Edit", "Name"), namedControl("Button", "Greet"),
		namedControl("Label", "Result"), namedControl("Panel", "Group"),
		namedControl("CheckBox", "Checked"), namedControl("ComboBox", "Options"),
		namedControl("ListBox", "List"), namedControl("Memo", "Notes"),
		{ID: "open-file", Kind: "OpenDialog", GoName: "OpenFile"},
		{ID: "save-file", Kind: "SaveDialog", GoName: "SaveFile"},
	}
	createTestForm(t, form, controls...)
	if _, err := Generate(form, true); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(dir, "scaffold_test.go")
	writeTestFile(t, probe, []byte(`package main
import "testing"
func TestBuild(t *testing.T) {
	f, err := NewMainForm()
	if err != nil { t.Fatal(err) }
	defer f.Destroy()
	f.Name.SetText("Ada")
	f.Greet.SetOnClick(func(){
		_ = f.OpenFile.Show(func(path string, err error) { f.Result.SetText(path) })
		_ = f.SaveFile.Show(func(path string, err error) { f.Result.SetText(path) })
	})
	if f.Form == nil || f.Group == nil || f.Checked == nil || f.Options == nil || f.List == nil || f.Notes == nil { t.Fatal("missing field") }
	if f.OpenFile.Owner() != f.Form || f.OpenFile.Parent() != nil ||
		f.SaveFile.Owner() != f.Form || f.SaveFile.Parent() != nil { t.Fatal("dialogs must be owned by the form and have no visual parent") }
}
`))
	goTest := func() {
		t.Helper()
		cmd := exec.Command("go", "test", "-mod=mod", "-buildvcs=false", ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generated app: %v\n%s", err, out)
		}
	}
	goTest()

	writeTestFile(t, probe, []byte(`package main
import (
	"strings"
	"testing"
)
func TestStale(t *testing.T) {
	f, err := NewMainForm()
	if f != nil || err == nil || !strings.Contains(err.Error(), "id_Name") || !strings.Contains(err.Error(), "*ui.Edit") { t.Fatalf("NewMainForm = %v, %v", f, err) }
}
`))
	createTestForm(t, form, controls[1:]...)
	goTest()
	controls[0].Kind = "Label"
	createTestForm(t, form, controls...)
	goTest()
}

func TestRefreshMessageDialogBuilds(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "go.mod"), fmt.Appendf(nil, "module message.test\n\ngo 1.26.5\nrequire github.com/NetMoose/Golphi v0.0.0\nreplace github.com/NetMoose/Golphi => %q\n", repo))
	writeTestFile(t, filepath.Join(dir, "go.sum"), readTestFile(t, filepath.Join(repo, "go.sum")))
	path := filepath.Join(dir, "main.form.json")
	createTestForm(t, path, namedControl("Button", "Ask"), namedControl("Label", "Result"))
	result, err := Generate(path, true)
	if err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "main.go")
	source := strings.Replace(string(readTestFile(t, main)), "import (", `import (
 "github.com/NetMoose/Golphi/ui"`, 1)
	source = strings.Replace(source, "return f.Run()", `f.Ask.SetOnClick(func() {
    err := f.ConfirmSave.Show(func(result ui.DialogResult, err error) {
        if err != nil {
            f.Result.SetText(err.Error())
            return
        }
        f.Result.SetText(fmt.Sprint(result))
    })
    if err != nil {
        f.Result.SetText(err.Error())
    }
})
return f.Run()`, 1)
	writeTestFile(t, main, []byte(source))
	writeTestFile(t, path, []byte(`{"version":2,"width":400,"height":200,"controls":[
 {"kind":"Button","id":"id_Ask","goName":"Ask","width":100,"height":34},
 {"kind":"Label","id":"id_Result","goName":"Result","width":100,"height":34,"y":50},
 {"kind":"MessageDialog","id":"ask","goName":"ConfirmSave","message":"Save?","messageKind":3,"buttons":4,"defaultButton":2}]}`))
	if _, err := Generate(path, false); err != nil {
		t.Fatal(err)
	}
	if string(readTestFile(t, main)) != source {
		t.Fatal("refresh changed user main.go")
	}
	if !bytes.Contains(readTestFile(t, result.BindingsPath), []byte(`golphiBind[*ui.MessageDialog](controls, "ask", "ConfirmSave")`)) {
		t.Fatal("missing typed message binding")
	}
	cmd := exec.Command("go", "build", "-mod=mod", "-buildvcs=false", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated app: %v\n%s", err, out)
	}
}
