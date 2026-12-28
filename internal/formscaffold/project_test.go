package formscaffold

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const projectMainSource = "internal/src_forms/home.form.json"
const projectSecondSource = "internal/src_forms/settings.form.json"

type projectFormFixture struct {
	Path   string `json:"path"`
	GoName string `json:"goName"`
}

func saveProjectFixture(t *testing.T, root, main string, entries ...projectFormFixture) string {
	t.Helper()
	data, err := json.Marshal(struct {
		Version  int                  `json:"version"`
		Command  string               `json:"command"`
		MainForm string               `json:"mainForm"`
		Forms    []projectFormFixture `json:"forms"`
	}{1, "demo", main, entries})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "app.golphi.json")
	writeTestFile(t, path, data)
	return path
}

func makeProjectFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "internal/src_forms"), 0755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, "go.mod"), fmt.Appendf(nil,
		"module project.test/demo\n\ngo 1.26.5\nrequire github.com/NetMoose/Golphi v0.0.0\nreplace github.com/NetMoose/Golphi => %q\n", repo))
	writeTestFile(t, filepath.Join(root, "go.sum"), readTestFile(t, filepath.Join(repo, "go.sum")))
	createTestForm(t, filepath.Join(root, projectMainSource), namedControl("Button", "Open"))
	createTestForm(t, filepath.Join(root, projectSecondSource), namedControl("Edit", "Name"))
	path := saveProjectFixture(t, root, "Home", projectFormFixture{projectMainSource, "Home"}, projectFormFixture{projectSecondSource, "Settings"})
	return root, path
}

func runProjectFixture(t *testing.T, root string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command("go", "test", "-mod=mod", "-buildvcs=false", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local")
	return cmd.CombinedOutput()
}

func TestGenerateProjectBuildsSavedForms(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("logical forms run on Linux/amd64")
	}
	root, path := makeProjectFixture(t)
	saveProjectFixture(t, root, "Settings", projectFormFixture{projectMainSource, "Home"}, projectFormFixture{projectSecondSource, "Settings"})
	// Exercise a v2 form alongside v1 under the unchanged v1 manifest.
	writeTestFile(t, filepath.Join(root, projectMainSource), []byte(`{"version":2,"width":400,"height":200,"resizable":true,"minClientSize":{"width":320,"height":120},"controls":[{"kind":"Button","id":"open","goName":"Open","width":120,"height":36,"anchors":["bottom","right"]},{"kind":"MessageDialog","id":"ask","goName":"ConfirmSave","message":"Save?"}]}`))
	original := readTestFile(t, filepath.Join(root, projectSecondSource))
	result, err := GenerateProject(path, true)
	if err != nil || len(result.BindingsPaths) != 2 || !result.MainCreated || !result.EmbedCreated {
		t.Fatalf("create scaffold: %+v, %v", result, err)
	}
	main := filepath.Join(root, "cmd/demo/main.go")
	mainSource := readTestFile(t, main)
	if !bytes.Contains(mainSource, []byte("forms.NewSettings()")) {
		t.Fatalf("starter did not use selected main form:\n%s", mainSource)
	}
	probe := filepath.Join(root, "internal/forms/project_test.go")
	checkGeometry := func(wantX int) {
		t.Helper()
		writeTestFile(t, probe, fmt.Appendf(nil, `package forms
import (
	"github.com/NetMoose/Golphi/ui"
	"testing"
	"project.test/demo/internal/src_forms"
)
func TestConstructors(t *testing.T) {
	home, err := NewHome()
	if err != nil { t.Fatal(err) }
	defer home.Destroy()
	settings, err := NewSettings()
	if err != nil { t.Fatal(err) }
	defer settings.Destroy()
	if home.Open.Parent() != home.Form || settings.Name.Parent() != settings.Form {
		t.Fatal("wrong control bindings")
	}
	if home.ConfirmSave.Owner()!=home.Form {t.Fatal("wrong message dialog owner")}
 home.Open.SetOnClick(func(){_ = home.ConfirmSave.Show(func(ui.DialogResult, error){})})
 if home.Open.Anchors()!=ui.AnchorRight|ui.AnchorBottom {t.Fatal("anchors not applied")}
 if got,_,_,_ := settings.Name.Bounds(); got != %d {
		t.Fatalf("saved X = %%d", got)
	}
	if _, err := src_forms.Files.ReadFile("settings.json"); err == nil {
		t.Fatal("plain JSON must not be embedded")
	}
}
`, wantX))
		if out, err := runProjectFixture(t, root); err != nil {
			t.Fatalf("generated project: %v\n%s", err, out)
		}
	}
	// The importer keeps its original and saves a .form.json copy.
	writeTestFile(t, filepath.Join(root, "internal/src_forms/settings.json"), original)
	checkGeometry(0)
	control := namedControl("Edit", "Name")
	control.X = 87
	createTestForm(t, filepath.Join(root, projectSecondSource), control)
	checkGeometry(87)

	savedMain := append(mainSource, []byte("\n// User handler.\n")...)
	writeTestFile(t, main, savedMain)
	result, err = GenerateProject(path, true)
	if err != nil || result.MainCreated || result.EmbedCreated || !bytes.Equal(readTestFile(t, main), savedMain) {
		t.Fatalf("recreate scaffold: %+v, %v", result, err)
	}
}

func TestGenerateProjectPreflightsAllOutputs(t *testing.T) {
	for _, test := range []struct {
		name, want string
		setUp      func(t *testing.T, root string)
	}{
		{"control in second form", "settings.form.json", func(t *testing.T, root string) {
			control := namedControl("Edit", "Name")
			control.GoName = ""
			createTestForm(t, filepath.Join(root, projectSecondSource), control)
		}},
		{"generated symbols", "NewHome", func(t *testing.T, root string) {
			saveProjectFixture(t, root, "Home", projectFormFixture{projectMainSource, "Home"}, projectFormFixture{projectSecondSource, "NewHome"})
		}},
		{"generated filenames", "tool_box_form_gen.go", func(t *testing.T, root string) {
			saveProjectFixture(t, root, "ToolBox", projectFormFixture{projectMainSource, "ToolBox"}, projectFormFixture{projectSecondSource, "Tool_Box"})
		}},
		{"conventional Form suffix", "home_form_gen.go", func(t *testing.T, root string) {
			saveProjectFixture(t, root, "Home", projectFormFixture{projectMainSource, "Home"}, projectFormFixture{projectSecondSource, "HomeForm"})
		}},
		{"Unicode fold of generated filenames", "same output", func(t *testing.T, root string) {
			saveProjectFixture(t, root, "ΟΣ", projectFormFixture{projectMainSource, "ΟΣ"}, projectFormFixture{projectSecondSource, "Ος"})
		}},
		{"unembeddable project path", "settings.json", func(t *testing.T, root string) {
			saveProjectFixture(t, root, "Home", projectFormFixture{projectMainSource, "Home"}, projectFormFixture{"internal/src_forms/settings.json", "Settings"})
		}},
		{"matched source directory", "stray.form.json", func(t *testing.T, root string) {
			if err := os.Mkdir(filepath.Join(root, "internal/src_forms/stray.form.json"), 0755); err != nil {
				t.Fatal(err)
			}
		}},
		{"case collision in embed pattern", "Settings.form.json", func(t *testing.T, root string) {
			stray := filepath.Join(root, "internal/src_forms/Settings.form.json")
			if _, err := os.Lstat(stray); err == nil {
				t.Skip("filesystem is case-insensitive")
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			createTestForm(t, stray, namedControl("Button", "Other"))
		}},
		{"user declaration", "NewSettings", func(t *testing.T, root string) {
			writeTestFile(t, filepath.Join(root, "internal/forms/custom.go"), []byte("package forms\nvar NewSettings int\n"))
		}},
		{"user method", "Home.Open", func(t *testing.T, root string) {
			writeTestFile(t, filepath.Join(root, "internal/forms/custom.go"), []byte("package forms\nfunc (*Home) Open() {}\n"))
		}},
		{"user file", "settings_form_gen.go", func(t *testing.T, root string) {
			writeTestFile(t, filepath.Join(root, "internal/forms/settings_form_gen.go"), []byte("package forms\n"))
		}},
		{"case-folded user file", "SETTINGS_FORM_GEN.go", func(t *testing.T, root string) {
			other := filepath.Join(root, "internal/forms/SETTINGS_FORM_GEN.go")
			if _, err := os.Lstat(other); err == nil {
				t.Skip("filesystem is case-insensitive")
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			writeTestFile(t, other, []byte("package forms\n"))
		}},
		{"destination symlink", "settings_form_gen.go", func(t *testing.T, root string) {
			target := filepath.Join(root, "internal/forms/settings_form_gen.go")
			if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(root, "cmd/demo/main.go"), target); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
		}},
		{"incompatible embedding", "embed.go", func(t *testing.T, root string) {
			writeTestFile(t, filepath.Join(root, "internal/src_forms/embed.go"), []byte("package src_forms\n"))
		}},
		{"case-folded embedding filename", "Embed.go", func(t *testing.T, root string) {
			original := filepath.Join(root, "internal/src_forms/embed.go")
			conflict := filepath.Join(root, "internal/src_forms/Embed.go")
			if _, err := os.Lstat(conflict); err == nil {
				t.Skip("filesystem is case-insensitive")
			}
			if err := os.Remove(original); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, conflict, []byte("package src_forms\nconst UserCode = true\n"))
		}},
		{"case-folded startup filename", "Main.go", func(t *testing.T, root string) {
			original := filepath.Join(root, "cmd/demo/main.go")
			conflict := filepath.Join(root, "cmd/demo/Main.go")
			if _, err := os.Lstat(conflict); err == nil {
				t.Skip("filesystem is case-insensitive")
			}
			if err := os.Remove(original); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, conflict, []byte("package main\nconst UserCode = true\n"))
		}},
		{"missing embed import", "embed.go", func(t *testing.T, root string) {
			writeTestFile(t, filepath.Join(root, "internal/src_forms/embed.go"), []byte("package src_forms\n//go:embed *.form.json\nvar Files embed.FS\n"))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, path := makeProjectFixture(t)
			if _, err := GenerateProject(path, true); err != nil {
				t.Fatal(err)
			}
			// Earlier binding would change if any publication preceded validation.
			createTestForm(t, filepath.Join(root, projectMainSource), namedControl("Button", "Open"), namedControl("Edit", "Added"))
			test.setUp(t, root)
			before := projectGoFiles(t, root)
			result, err := GenerateProject(path, true)
			if err == nil || !strings.Contains(err.Error(), test.want) ||
				len(result.BindingsPaths) != 0 || result.MainCreated || result.EmbedCreated || len(result.RemovedPaths) != 0 {
				t.Fatalf("want preflight failure mentioning %q, got %+v, %v", test.want, result, err)
			}
			for name, data := range projectGoFiles(t, root) {
				if old, ok := before[name]; !ok || !bytes.Equal(data, old) {
					t.Fatalf("changed or created %s during preflight", name)
				}
				delete(before, name)
			}
			if len(before) != 0 {
				t.Fatalf("removed files during preflight: %v", before)
			}
		})
	}
}

func projectGoFiles(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := make(map[string][]byte)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".go") {
			if entry.Type()&os.ModeSymlink != 0 {
				link, err := os.Readlink(path)
				if err != nil {
					return err
				}
				files[path] = []byte(link)
			} else {
				files[path] = readTestFile(t, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestRefreshProjectRemovesOnlyObsoleteBindings(t *testing.T) {
	root, path := makeProjectFixture(t)
	if _, err := GenerateProject(path, true); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(root, "cmd/demo/main.go")
	main := append(readTestFile(t, mainPath), []byte("\nvar openSettings = forms.NewSettings\n")...)
	writeTestFile(t, mainPath, main)
	embedPath := filepath.Join(root, "internal/src_forms/embed.go")
	embed := append(readTestFile(t, embedPath), []byte("\n// Embedded JSON is available to our handlers.\n")...)
	writeTestFile(t, embedPath, embed)
	jsonPath := filepath.Join(root, projectSecondSource)
	form := readTestFile(t, jsonPath)
	userPath := filepath.Join(root, "internal/forms/custom_form_gen.go")
	user := []byte("package forms\nconst OwnCode = true\n")
	writeTestFile(t, userPath, user)

	oldPath := filepath.Join(root, "internal/forms/settings_form_gen.go")
	newPath := filepath.Join(root, "internal/forms/preferences_form_gen.go")
	saveProjectFixture(t, root, "Preferences", projectFormFixture{projectMainSource, "Home"}, projectFormFixture{projectSecondSource, "Preferences"})
	if err := os.Mkdir(newPath, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateProject(path, false); err == nil {
		t.Fatal("accepted blocked new destination")
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("obsolete binding removed before recovery: %v", err)
	}
	if err := os.Remove(newPath); err != nil {
		t.Fatal(err)
	}

	result, err := GenerateProject(path, false)
	if err != nil || !slices.Equal(result.RemovedPaths, []string{oldPath}) || !slices.Contains(result.BindingsPaths, newPath) || result.MainCreated || result.EmbedCreated {
		t.Fatalf("rename refresh: %+v, %v", result, err)
	}
	if _, err := os.Lstat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("obsolete binding exists: %v", err)
	}
	for path, data := range map[string][]byte{mainPath: main, embedPath: embed, jsonPath: form, userPath: user} {
		if !bytes.Equal(readTestFile(t, path), data) {
			t.Fatalf("refresh changed %s", path)
		}
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		if output, err := runProjectFixture(t, root); err == nil || !bytes.Contains(output, []byte("undefined: forms.NewSettings")) {
			t.Fatalf("expected old constructor compile error: %v\n%s", err, output)
		}
		writeTestFile(t, mainPath, bytes.ReplaceAll(main, []byte("forms.NewSettings"), []byte("forms.NewPreferences")))
		if output, err := runProjectFixture(t, root); err != nil {
			t.Fatalf("updated user main failed: %v\n%s", err, output)
		}
	}

	if err := os.Remove(mainPath); err != nil {
		t.Fatal(err)
	}
	saveProjectFixture(t, root, "Home", projectFormFixture{projectMainSource, "Home"})
	result, err = GenerateProject(path, false)
	if err != nil || !slices.Equal(result.RemovedPaths, []string{newPath}) {
		t.Fatalf("excluded form refresh: %+v, %v", result, err)
	}
	if _, err := os.Lstat(mainPath); !os.IsNotExist(err) {
		t.Fatalf("refresh recreated main.go: %v", err)
	}
	if !bytes.Equal(readTestFile(t, jsonPath), form) {
		t.Fatal("excluding a form changed its source")
	}
	if err := os.Remove(embedPath); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateProject(path, false); err == nil || !strings.Contains(err.Error(), "embed.go") {
		t.Fatalf("refresh without embed.go: %v", err)
	}
	result, err = GenerateProject(path, true)
	if err != nil || !result.EmbedCreated || !result.MainCreated {
		t.Fatalf("recover scaffold: %+v, %v", result, err)
	}
}

func TestGenerateProjectReportsPartialPublicationAndRetries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires directory write permissions")
	}
	root, path := makeProjectFixture(t)
	if _, err := GenerateProject(path, true); err != nil {
		t.Fatal(err)
	}
	starter := filepath.Join(root, "cmd/demo/main.go")
	if err := os.Remove(starter); err != nil {
		t.Fatal(err)
	}
	commandDir := filepath.Dir(starter)
	if err := os.Chmod(commandDir, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(commandDir, 0755) })
	if f, err := os.CreateTemp(commandDir, "permissions-*"); err == nil {
		f.Close()
		os.Remove(f.Name())
		t.Skip("current user can write a read-only directory")
	} else if !os.IsPermission(err) {
		t.Fatal(err)
	}
	saveProjectFixture(t, root, "Home", projectFormFixture{projectMainSource, "Home"}, projectFormFixture{projectSecondSource, "Preferences"})
	oldPath := filepath.Join(root, "internal/forms/settings_form_gen.go")
	newPath := filepath.Join(root, "internal/forms/preferences_form_gen.go")
	result, err := GenerateProject(path, true)
	if err == nil || result.MainCreated || !slices.Contains(result.BindingsPaths, newPath) || len(result.RemovedPaths) != 0 {
		t.Fatalf("want published bindings and failed starter: %+v, %v", result, err)
	}
	for _, binding := range []string{oldPath, newPath} {
		if _, err := os.Lstat(binding); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(commandDir, 0755); err != nil {
		t.Fatal(err)
	}
	result, err = GenerateProject(path, true)
	if err != nil || !result.MainCreated || !slices.Equal(result.RemovedPaths, []string{oldPath}) {
		t.Fatalf("retry after partial publication: %+v, %v", result, err)
	}
}

func TestGenerateProjectKeepsEntryPointInAnotherFile(t *testing.T) {
	root, path := makeProjectFixture(t)
	commandDir := filepath.Join(root, "cmd/demo")
	if err := os.MkdirAll(commandDir, 0755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(commandDir, "entry.go")
	source := []byte("package main\n\nfunc main() { run() }\nfunc run() {}\n")
	writeTestFile(t, entry, source)
	result, err := GenerateProject(path, true)
	if err != nil || len(result.BindingsPaths) != 2 || result.MainCreated || !result.EmbedCreated {
		t.Fatalf("create scaffold with existing entry point: %+v, %v", result, err)
	}
	if !bytes.Equal(readTestFile(t, entry), source) {
		t.Fatal("existing entry point changed")
	}
	if _, err := os.Lstat(filepath.Join(commandDir, "main.go")); !os.IsNotExist(err) {
		t.Fatalf("generator added main.go alongside entry.go: %v", err)
	}
}

func TestGenerateProjectRejectsInvalidExistingEntryPoints(t *testing.T) {
	for _, test := range []struct {
		name, source, want string
	}{
		{"duplicate", "package main\nfunc main() {}\nfunc main() {}\n", "more than one func main"},
		{"wrong signature", "package main\nfunc main() int { return 0 }\n", "incompatible signature"},
		{"not a function", "package main\nvar main int\n", "declares main"},
		{"colliding declaration", "package main\nfunc main() {}\nvar main int\n", "declares main"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, path := makeProjectFixture(t)
			commandDir := filepath.Join(root, "cmd/demo")
			if err := os.MkdirAll(commandDir, 0755); err != nil {
				t.Fatal(err)
			}
			entry := filepath.Join(commandDir, "entry.go")
			writeTestFile(t, entry, []byte(test.source))
			result, err := GenerateProject(path, true)
			if err == nil || !strings.Contains(err.Error(), test.want) || len(result.BindingsPaths) != 0 || result.MainCreated || result.EmbedCreated {
				t.Fatalf("want preflight failure mentioning %q, got %+v, %v", test.want, result, err)
			}
			if files := projectGoFiles(t, root); len(files) != 1 || !bytes.Equal(files[entry], []byte(test.source)) {
				t.Fatalf("Go files changed after failed preflight: %v", files)
			}
		})
	}
}

func TestRefreshProjectReplacesOwnedCaseFoldedOutput(t *testing.T) {
	root, path := makeProjectFixture(t)
	if _, err := GenerateProject(path, true); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "internal/forms/settings_form_gen.go")
	obsolete := filepath.Join(root, "internal/forms/SETTINGS_FORM_GEN.go")
	if _, err := os.Lstat(obsolete); err == nil {
		t.Skip("filesystem is case-insensitive")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Rename(output, obsolete); err != nil {
		t.Fatal(err)
	}
	result, err := GenerateProject(path, false)
	if err != nil || !slices.Contains(result.BindingsPaths, output) || !slices.Equal(result.RemovedPaths, []string{obsolete}) {
		t.Fatalf("want canonical output and stale removal, got %+v, %v", result, err)
	}
	if _, err := os.Lstat(obsolete); !os.IsNotExist(err) {
		t.Fatalf("obsolete output still exists: %v", err)
	}
}
