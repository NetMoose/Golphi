package designerproject

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/NetMoose/Golphi/forms"
)

func TestProjectRelocation(t *testing.T) {
	root, project := fixture(t)
	if err := Save(filepath.Join(root, Filename), &project); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(filepath.Dir(root), "relocated")
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	got, err := Load(filepath.Join(moved, Filename))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, &project) {
		t.Fatalf("reopened project = %+v, want %+v", got, &project)
	}
	module, err := ModulePath(moved)
	if err != nil || module != "example.org/myapp" {
		t.Fatalf("ModulePath = %q, %v", module, err)
	}
	// A source referenced by the project still works with the standalone reader.
	file, err := os.Open(filepath.Join(moved, filepath.FromSlash(got.Forms[1].Path)))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	doc, err := forms.Read(file)
	if err != nil || doc.Title != got.MainForm {
		t.Fatalf("standalone form = %+v, %v", doc, err)
	}
}

func TestProjectValidation(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(*Project)
		want string
	}{
		{"unknown version", func(p *Project) { p.Version++ }, "version"},
		{"invalid command", func(p *Project) { p.Command = "../outside" }, "command"},
		{"nested path", func(p *Project) { p.Forms[1].Path = SourceDir + "/sub/main.form.json" }, "forms[1].path"},
		{"outside path", func(p *Project) { p.Forms[1].Path = "outside/main.form.json" }, "forms[1].path"},
		{"bad suffix", func(p *Project) { p.Forms[1].Path = SourceDir + "/main.json" }, "forms[1].path"},
		{"duplicate path", func(p *Project) { p.Forms[1].Path = p.Forms[0].Path }, "forms[1].path"},
		{"case-folded duplicate path", func(p *Project) { p.Forms[1].Path = SourceDir + "/ſettings.form.json" }, "forms[1].path"},
		{"unexported Go name", func(p *Project) { p.Forms[1].GoName = "local" }, "forms[1].goName"},
		{"invalid Go name", func(p *Project) { p.Forms[1].GoName = "Invalid-Name" }, "forms[1].goName"},
		{"duplicate Go name", func(p *Project) { p.Forms[1].GoName = p.Forms[0].GoName }, "forms[1].goName"},
		{"no main", func(p *Project) { p.MainForm = "UnknownForm" }, "mainForm"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, project := fixture(t)
			tt.edit(&project)
			requireError(t, project.Validate(), tt.want)
		})
	}
}

func TestValidSourcePath(t *testing.T) {
	for _, name := range []string{"help.form.json", "Настройки 2.form.json"} {
		if !ValidSourcePath(SourceDir + "/" + name) {
			t.Errorf("rejected %q", name)
		}
	}
	for _, name := range []string{
		".form.json", "help.FORM.JSON", "sub/help.form.json", "../help.form.json",
		"sub\\help.form.json", "C:help.form.json", "CON.form.json", "a\n.form.json",
	} {
		if ValidSourcePath(SourceDir + "/" + name) {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestLoadRejectsInvalidSourceOrModule(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*testing.T, string, string)
		want   string
	}{
		{"absent form", func(t *testing.T, _, source string) { remove(t, source) }, "main.form.json"},
		{"malformed form", func(t *testing.T, _, source string) { write(t, source, "{}") }, "main.form.json"},
		{"directory as form", func(t *testing.T, _, source string) {
			remove(t, source)
			if err := os.Mkdir(source, 0755); err != nil {
				t.Fatal(err)
			}
		}, "main.form.json"},
		{"symlink as form", func(t *testing.T, root, source string) {
			outside := filepath.Join(filepath.Dir(root), "source.json")
			if err := os.Rename(source, outside); err != nil {
				t.Fatal(err)
			}
			symlink(t, outside, source)
		}, "main.form.json"},
		{"symlink as sources directory", func(t *testing.T, root, _ string) {
			sourceDir := filepath.Join(root, filepath.FromSlash(SourceDir))
			outside := filepath.Join(filepath.Dir(root), "sources")
			if err := os.Rename(sourceDir, outside); err != nil {
				t.Fatal(err)
			}
			symlink(t, outside, sourceDir)
		}, SourceDir},
		{"absent module", func(t *testing.T, root, _ string) { remove(t, filepath.Join(root, "go.mod")) }, "go.mod"},
		{"no module directive", func(t *testing.T, root, _ string) {
			write(t, filepath.Join(root, "go.mod"), "go 1.26\n")
		}, "module directive"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, project := fixture(t)
			path := filepath.Join(root, Filename)
			if err := Save(path, &project); err != nil {
				t.Fatal(err)
			}
			tt.change(t, root, filepath.Join(root, filepath.FromSlash(project.Forms[1].Path)))
			_, err := Load(path)
			requireError(t, err, tt.want)
		})
	}
}

func TestSaveKeepsExistingProjectOnValidationError(t *testing.T) {
	root, project := fixture(t)
	path := filepath.Join(root, Filename)
	if err := Save(path, &project); err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	project.Forms[1].Path = SourceDir + "/missing.form.json"
	requireError(t, Save(path, &project), "missing.form.json")
	current, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(old) != string(current) {
		t.Fatal("failed save changed the existing project")
	}
	project.Forms[1].Path = SourceDir + "/main.form.json"
	project.Forms[1].GoName = "Dashboard"
	project.MainForm = "Dashboard"
	if err := Save(path, &project); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || !reflect.DeepEqual(got, &project) {
		t.Fatalf("reopened project = %+v, %v", got, err)
	}
}

func TestSaveRevisionRejectsStaleManifestBytes(t *testing.T) {
	root, project := fixture(t)
	path := filepath.Join(root, Filename)
	if err := Save(path, &project); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	current := project
	current.Command = "current"
	if err := SaveRevision(path, &current, first); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	project.Command = "stale"
	requireError(t, SaveRevision(path, &project, first), "changed on disk")
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(second) {
		t.Fatalf("stale revision changed the newer manifest: %q, %v", got, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	requireError(t, SaveRevision(path, &project, second), "changed on disk")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("checked save unexpectedly recreated the missing manifest: %v", err)
	}
}

func TestSaveRejectsLinkedManifest(t *testing.T) {
	root, project := fixture(t)
	target := filepath.Join(filepath.Dir(root), "manifest.json")
	write(t, target, "previous contents")
	path := filepath.Join(root, Filename)
	symlink(t, target, path)
	requireError(t, Save(path, &project), Filename)
	targetData, err := os.ReadFile(path)
	if err != nil || string(targetData) != "previous contents" {
		t.Fatalf("manifest link after failed save = %q, %v", targetData, err)
	}
}

func TestLoadRejectsInvalidManifest(t *testing.T) {
	root, _ := fixture(t)
	for _, tt := range []struct {
		json string
		want string
	}{
		{`{"version":2}`, "version"},
		{`{"version":1,"command":"app","mainForm":"MainForm","forms":[{"path":"internal/src_forms/sub/main.form.json","goName":"MainForm"}]}`, "forms[0].path"},
		{`{"version":1,"command":"app","mainForm":"MainForm","forms":[{"path":"main.form.json","goName":"MainForm"}]}`, "forms[0].path"},
		{`{"version":1,"command":"app","mainForm":"MainForm","forms":[{"path":"internal/src_forms/main.json","goName":"MainForm"}]}`, "forms[0].path"},
		{`{"version":1,"unknown":true}`, "unknown"},
		{`{} {}`, "single JSON document"},
	} {
		path := filepath.Join(root, Filename)
		write(t, path, tt.json)
		_, err := Load(path)
		requireError(t, err, tt.want)
	}
}

func TestModulePathIgnoresBlockEntries(t *testing.T) {
	root, _ := fixture(t)
	for _, module := range []string{"module myapp\n", "module (\n\tmyapp\n)\n"} {
		write(t, filepath.Join(root, "go.mod"), module+"\nreplace (\n\tmodule => ../module\n)\n")
		got, err := ModulePath(root)
		if err != nil || got != "myapp" {
			t.Errorf("ModulePath for %q = %q, %v", module, got, err)
		}
	}
}

func fixture(t *testing.T) (string, Project) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(SourceDir)), 0755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "go.mod"), "// Module comment\nmodule \"example.org/myapp\" // inline comment\n\ngo 1.26\n")
	project := Project{
		Version: Version, Command: "my-app", MainForm: "MainForm",
		Forms: []Entry{
			{Path: SourceDir + "/settings.form.json", GoName: "SettingsForm"},
			{Path: SourceDir + "/main.form.json", GoName: "MainForm"},
			{Path: SourceDir + "/help.form.json", GoName: "HelpForm"},
		},
	}
	for _, entry := range project.Forms {
		path := filepath.Join(root, filepath.FromSlash(entry.Path))
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		doc := &forms.Document{Version: forms.CurrentVersion, Title: entry.GoName, Width: 200, Height: 100}
		writeErr := doc.Write(file)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			t.Fatalf("write %s: %v, %v", path, writeErr, closeErr)
		}
	}
	return root, project
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
}

func requireError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to mention %q", err, want)
	}
}
