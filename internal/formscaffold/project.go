package formscaffold

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/internal/designerproject"
)

// ProjectResult records the ready bindings and the files created or removed
// before GenerateProject returned, including after a partial I/O failure.
type ProjectResult struct {
	BindingsPaths []string
	RemovedPaths  []string
	MainCreated   bool
	EmbedCreated  bool
}

type projectOutput struct {
	path     string
	source   []byte
	previous *regularFile
}

const projectHeader = generatedHeader + "// Golphi project: " + designerproject.Filename + "\n// Golphi form: "

// GenerateProject refreshes bindings from a saved project. Scaffold creation
// also adds a missing embed.go and main.go. Preflight validates every output
// before publishing, and obsolete bindings are removed only after publication.
func GenerateProject(projectPath string, createMain bool) (ProjectResult, error) {
	var result ProjectResult
	projectPath, err := filepath.Abs(projectPath)
	if err != nil {
		return result, err
	}
	project, err := designerproject.Load(projectPath)
	if err != nil {
		return result, err
	}
	root := filepath.Dir(projectPath)
	module, err := designerproject.ModulePath(root)
	if err != nil {
		return result, err
	}
	bindingsDir := filepath.Join(root, "internal", "forms")
	sourceDir := filepath.Join(root, designerproject.SourceDir)
	commandDir := filepath.Join(root, "cmd", project.Command)
	for _, dir := range []string{filepath.Join(root, "internal"), bindingsDir, sourceDir} {
		if err := checkOutputDir(dir); err != nil {
			return result, err
		}
	}
	if createMain {
		for _, dir := range []string{filepath.Join(root, "cmd"), commandDir} {
			if err := checkOutputDir(dir); err != nil {
				return result, err
			}
		}
	}

	wanted := make(map[string]designerproject.Entry, len(project.Forms))
	declarations := make(map[string]designerproject.Entry)
	fields := make(map[string]map[string]string)
	var bindings []projectOutput
	for _, entry := range project.Forms {
		name := projectBindingName(entry.GoName)
		key := projectPathKey(name)
		if other, ok := wanted[key]; ok {
			return result, fmt.Errorf("forms %q and %q generate the same output %s", other.Path, entry.Path, name)
		}
		wanted[key] = entry
		path := filepath.Join(bindingsDir, name)
		previous, err := optionalFile(path)
		if err != nil {
			return result, fmt.Errorf("form %q: %w", entry.Path, err)
		}
		if previous != nil && !ownsProjectBinding(previous.data) {
			return result, fmt.Errorf("form %q: %s is not a bindings file owned by %s", entry.Path, path, designerproject.Filename)
		}
		doc, err := readProjectForm(root, entry.Path)
		if err != nil {
			return result, fmt.Errorf("form %q: %w", entry.Path, err)
		}
		symbols := []string{entry.GoName, "New" + entry.GoName}
		if len(doc.Controls) != 0 {
			symbols = append(symbols, "golphiBind"+entry.GoName)
		}
		for _, symbol := range symbols {
			if other, ok := declarations[symbol]; ok {
				return result, fmt.Errorf("forms %q and %q both declare %s", other.Path, entry.Path, symbol)
			}
			declarations[symbol] = entry
		}
		fields[entry.GoName] = make(map[string]string, len(doc.Controls))
		for _, control := range doc.Controls {
			fields[entry.GoName][control.GoName] = control.ID
		}
		source, err := renderProjectBinding(doc, entry, module)
		if err != nil {
			return result, fmt.Errorf("form %q: format Go bindings: %w", entry.Path, err)
		}
		bindings = append(bindings, projectOutput{path, source, previous})
	}

	// Other files may refer to a removed constructor. Their declarations
	// are preflighted, while references remain for the user to update.
	ignore := make(map[string]bool)
	for _, binding := range bindings {
		ignore[filepath.Base(binding.path)] = true
	}
	obsolete, err := obsoleteProjectBindings(bindingsDir, ignore, wanted)
	if err != nil {
		return result, err
	}
	if err := checkProjectPackage(bindingsDir, "forms", ignore, declarations, fields, []string{"fmt", "forms", "ui", "src_forms"}); err != nil {
		return result, err
	}

	embedPath := filepath.Join(sourceDir, "embed.go")
	embed, err := optionalFile(embedPath)
	if err != nil {
		return result, err
	}
	if embed == nil && !createMain {
		return result, fmt.Errorf("%s is missing; create the project scaffold first", embedPath)
	}
	if embed == nil {
		if err := checkNewProjectFilename(embedPath); err != nil {
			return result, err
		}
	}
	if embed != nil {
		if err := checkProjectEmbed(embedPath, embed.data); err != nil {
			return result, err
		}
	}
	if err := checkEmbedSources(sourceDir); err != nil {
		return result, err
	}
	if err := checkProjectPackage(sourceDir, "src_forms", map[string]bool{"embed.go": true},
		map[string]designerproject.Entry{"Files": {}}, nil, []string{"embed"}); err != nil {
		return result, err
	}

	mainPath := filepath.Join(commandDir, "main.go")
	var starter []byte
	if createMain {
		main, err := optionalFile(mainPath)
		if err != nil {
			return result, err
		}
		if main == nil {
			needed, err := needsProjectStarter(commandDir)
			if err != nil {
				return result, err
			}
			if needed {
				if err := checkNewProjectFilename(mainPath); err != nil {
					return result, err
				}
				starter, err = renderProjectStarter(module, project.MainForm)
				if err != nil {
					return result, fmt.Errorf("format main.go: %w", err)
				}
			}
		}
	}

	if embed == nil {
		if err := publish(embedPath, []byte(projectEmbedSource), nil); err != nil {
			return result, fmt.Errorf("create %s: %w", embedPath, err)
		}
		result.EmbedCreated = true
	}
	if err := os.MkdirAll(bindingsDir, 0755); err != nil {
		return result, err
	}
	for _, binding := range bindings {
		if binding.previous == nil || !bytes.Equal(binding.previous.data, binding.source) {
			if err := publish(binding.path, binding.source, binding.previous); err != nil {
				return result, fmt.Errorf("write project bindings %s: %w", binding.path, err)
			}
		}
		result.BindingsPaths = append(result.BindingsPaths, binding.path)
	}
	if starter != nil {
		if err := os.MkdirAll(commandDir, 0755); err != nil {
			return result, err
		}
		if err := publish(mainPath, starter, nil); err != nil {
			return result, fmt.Errorf("create %s: %w", mainPath, err)
		}
		result.MainCreated = true
	}
	for _, binding := range obsolete {
		current, err := readRegular(binding.path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return result, err
		}
		if !bytes.Equal(current.data, binding.previous.data) {
			return result, fmt.Errorf("%s changed during generation; retry", binding.path)
		}
		if err := os.Remove(binding.path); err != nil {
			return result, fmt.Errorf("remove obsolete bindings: %w", err)
		}
		result.RemovedPaths = append(result.RemovedPaths, binding.path)
	}
	return result, nil
}

func checkOutputDir(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s must be a directory without a symlink", path)
	}
	return nil
}

func checkNewProjectFilename(path string) error {
	dir, name := filepath.Dir(path), filepath.Base(path)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.EqualFold(name, entry.Name()) {
			return fmt.Errorf("%s conflicts with existing %s", path, filepath.Join(dir, entry.Name()))
		}
	}
	return nil
}

func readProjectForm(root, path string) (*forms.Document, error) {
	input, err := readRegular(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return nil, err
	}
	doc, err := forms.Read(bytes.NewReader(input.data))
	if err != nil {
		return nil, err
	}
	return doc, doc.ValidateGoNames()
}

func projectBindingName(goName string) string {
	name := []rune(goName)
	var stem strings.Builder
	for i, r := range name {
		if i > 0 && unicode.IsUpper(r) {
			previous := name[i-1]
			if unicode.IsLower(previous) || unicode.IsDigit(previous) ||
				(unicode.IsUpper(previous) && i+1 < len(name) && unicode.IsLower(name[i+1])) {
				stem.WriteByte('_')
			}
		}
		stem.WriteRune(unicode.ToLower(r))
	}
	return strings.TrimSuffix(stem.String(), "_form") + "_form_gen.go"
}

// Go treats paths in the same Unicode case-folding class as collisions.
func projectPathKey(path string) string {
	return strings.Map(func(r rune) rune {
		for {
			next := unicode.SimpleFold(r)
			if next <= r {
				return next
			}
			r = next
		}
	}, path)
}

func ownsProjectBinding(data []byte) bool {
	rest, found := bytes.CutPrefix(data, []byte(projectHeader))
	if !found {
		return false
	}
	line, _, found := bytes.Cut(rest, []byte("\n"))
	if !found {
		return false
	}
	path, err := strconv.Unquote(string(line))
	return err == nil && designerproject.ValidSourcePath(path)
}

func obsoleteProjectBindings(dir string, ignore map[string]bool, wanted map[string]designerproject.Entry) ([]projectOutput, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var obsolete []projectOutput
	for _, file := range files {
		name := file.Name()
		if ignore[name] || !strings.HasSuffix(name, ".go") {
			continue
		}
		path := filepath.Join(dir, name)
		entry, conflicts := wanted[projectPathKey(name)]
		if !conflicts && !strings.HasSuffix(name, "_form_gen.go") {
			continue
		}
		// Different casings can share a destination on Windows. The
		// current generated name always wins, even after a case-only rename.
		var conflictErr error
		if conflicts {
			canonical := projectBindingName(entry.GoName)
			conflictErr = fmt.Errorf("form %q: %s conflicts with output %s", entry.Path, path, canonical)
			target, err := os.Lstat(filepath.Join(dir, canonical))
			if err == nil && !slices.ContainsFunc(files, func(file os.DirEntry) bool { return file.Name() == canonical }) {
				current, err := os.Lstat(path)
				if err != nil {
					return nil, err
				}
				if os.SameFile(current, target) {
					ignore[name] = true
					continue
				}
			}
		}
		if !file.Type().IsRegular() {
			if conflicts {
				return nil, conflictErr
			}
			continue
		}
		source, err := readRegular(path)
		if err != nil {
			return nil, err
		}
		if ownsProjectBinding(source.data) {
			ignore[name] = true
			obsolete = append(obsolete, projectOutput{path: path, previous: source})
		} else if conflicts {
			return nil, conflictErr
		}
	}
	return obsolete, nil
}

func renderProjectBinding(doc *forms.Document, entry designerproject.Entry, module string) ([]byte, error) {
	var src strings.Builder
	fmt.Fprintf(&src, "%s%q\n", projectHeader, entry.Path)
	fmt.Fprintf(&src, `
package forms

import (
	"fmt"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/ui"
	%q
)
`, module+"/internal/src_forms")
	readDocument := fmt.Sprintf(`source, err := src_forms.Files.Open(%q)
	if err != nil {
		return nil, fmt.Errorf("open embedded Golphi form: %%w", err)
	}
	defer source.Close()
	doc, err := forms.Read(source)`, filepath.Base(entry.Path))
	return renderTypedBinding(&src, doc, entry.GoName, "golphiBind"+entry.GoName, readDocument)
}

const projectEmbedSource = generatedHeader + `
package src_forms

import "embed"

// Files contains the saved form sources for this project.
//
//go:embed *.form.json
var Files embed.FS
`

func renderProjectStarter(module, goName string) ([]byte, error) {
	return format.Source(fmt.Appendf(nil, `package main

import (
	"fmt"
	"os"

	"github.com/NetMoose/Golphi/ui"
	%q
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	f, err := forms.New%s()
	if err != nil {
		return err
	}

	app := ui.NewApplication()
	app.SetMainForm(f.Form)
	// Connect your event handlers here. Use app.Show to open modeless forms.
	return app.Run()
}
`, module+"/internal/forms", goName))
}

func checkProjectEmbed(path string, source []byte) error {
	file, err := parser.ParseFile(token.NewFileSet(), path, source, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	bad := fmt.Errorf("%s must define package src_forms and embed *.form.json in Files of type embed.FS", path)
	if file.Name.Name != "src_forms" {
		return bad
	}
	pkg := ""
	for _, imp := range file.Imports {
		if imp.Path.Value == `"embed"` || imp.Path.Value == "`embed`" {
			pkg = "embed"
			if imp.Name != nil {
				pkg = imp.Name.Name
			}
		}
	}
	if pkg == "" {
		return bad
	}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if comment.Pos() < file.Package && (strings.HasPrefix(comment.Text, "//go:build ") ||
				strings.HasPrefix(comment.Text, "// +build ")) {
				return fmt.Errorf("%s must be available in every build", path)
			}
		}
	}
	for _, decl := range file.Decls {
		d, ok := decl.(*ast.GenDecl)
		if !ok || d.Tok != token.VAR {
			continue
		}
		for _, spec := range d.Specs {
			v := spec.(*ast.ValueSpec)
			fs, ok := v.Type.(*ast.SelectorExpr)
			if !ok || fs.Sel.Name != "FS" || len(v.Names) != 1 || v.Names[0].Name != "Files" || len(v.Values) != 0 {
				continue
			}
			qualifier, ok := fs.X.(*ast.Ident)
			if !ok || qualifier.Name != pkg {
				continue
			}
			doc := v.Doc
			if doc == nil && len(d.Specs) == 1 {
				doc = d.Doc
			}
			if doc == nil {
				continue
			}
			var patterns []string
			for _, comment := range doc.List {
				if args, ok := strings.CutPrefix(comment.Text, "//go:embed "); ok {
					patterns = append(patterns, strings.Fields(args)...)
				}
			}
			if len(patterns) == 1 && (patterns[0] == "*.form.json" || patterns[0] == `"*.form.json"`) {
				return nil
			}
		}
	}
	return bad
}

func checkEmbedSources(dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	names := make(map[string]string)
	for _, file := range files {
		name := file.Name()
		if !strings.HasSuffix(name, ".form.json") {
			continue
		}
		if !file.Type().IsRegular() || !designerproject.ValidSourcePath(designerproject.SourceDir+"/"+name) {
			return fmt.Errorf("%s matches the project embed pattern but is not a portable regular form source", filepath.Join(dir, name))
		}
		key := projectPathKey(name)
		if other, ok := names[key]; ok {
			return fmt.Errorf("%s: embedded form sources %q and %q differ only by case", dir, other, name)
		}
		names[key] = name
	}
	return nil
}

func needsProjectStarter(dir string) (bool, error) {
	files, err := readProjectPackage(dir, "main", nil)
	if err != nil {
		return false, err
	}
	var entryPoint *ast.FuncDecl
	for _, file := range files {
		for _, decl := range file.syntax.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok || f.Recv != nil || f.Name.Name != "main" {
				continue
			}
			if f.Type.Params.NumFields() != 0 || f.Type.Results.NumFields() != 0 || f.Type.TypeParams.NumFields() != 0 {
				return false, fmt.Errorf("%s has a main function with an incompatible signature", file.path)
			}
			if entryPoint != nil {
				return false, fmt.Errorf("%s contains more than one func main()", dir)
			}
			entryPoint = f
		}
	}
	if entryPoint != nil {
		return false, checkProjectDeclarations(files, map[string]designerproject.Entry{"main": {}}, nil, nil, entryPoint)
	}
	return true, checkProjectDeclarations(files, map[string]designerproject.Entry{"main": {}, "run": {}},
		nil, []string{"fmt", "os", "forms", "ui"}, nil)
}

func checkProjectPackage(dir, packageName string, ignore map[string]bool, declarations map[string]designerproject.Entry, fields map[string]map[string]string, imports []string) error {
	files, err := readProjectPackage(dir, packageName, ignore)
	if err != nil {
		return err
	}
	return checkProjectDeclarations(files, declarations, fields, imports, nil)
}

type projectGoFile struct {
	path   string
	syntax *ast.File
}

func readProjectPackage(dir, packageName string, ignore map[string]bool) ([]projectGoFile, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []projectGoFile
	for _, file := range files {
		name := file.Name()
		if ignore[name] || file.IsDir() || !strings.HasSuffix(name, ".go") ||
			strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		source, err := readRegular(path)
		if err != nil {
			return nil, err
		}
		syntax, err := parser.ParseFile(token.NewFileSet(), path, source.data, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		if syntax.Name.Name != packageName {
			return nil, fmt.Errorf("%s uses package %s; the scaffold requires package %s", path, syntax.Name.Name, packageName)
		}
		result = append(result, projectGoFile{path, syntax})
	}
	return result, nil
}

func checkProjectDeclarations(files []projectGoFile, declarations map[string]designerproject.Entry, fields map[string]map[string]string, imports []string, entryPoint *ast.FuncDecl) error {
	for _, file := range files {
		path, syntax := file.path, file.syntax
		conflict := func(name string) error {
			if entry, ok := declarations[name]; ok {
				if entry.Path != "" {
					return fmt.Errorf("%s declares %s, which conflicts with bindings for %q", path, name, entry.Path)
				}
				return fmt.Errorf("%s declares %s, which conflicts with the generated scaffold", path, name)
			}
			return nil
		}
		for _, imp := range syntax.Imports {
			importPath, _ := strconv.Unquote(imp.Path.Value)
			name := filepath.Base(importPath)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if err := conflict(name); err != nil {
				return err
			}
		}
		for _, declaration := range syntax.Decls {
			var names []*ast.Ident
			switch d := declaration.(type) {
			case *ast.FuncDecl:
				if d == entryPoint {
					continue
				}
				if d.Recv != nil {
					receiver := receiverType(d)
					if id, ok := fields[receiver][d.Name.Name]; ok {
						return fmt.Errorf("%s defines %s.%s, which conflicts with control %q in %q", path, receiver, d.Name.Name, id, declarations[receiver].Path)
					}
					continue
				}
				names = append(names, d.Name)
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						names = append(names, s.Name)
					case *ast.ValueSpec:
						names = append(names, s.Names...)
					}
				}
			}
			for _, ident := range names {
				if err := conflict(ident.Name); err != nil {
					return err
				}
				if slices.Contains(imports, ident.Name) {
					return fmt.Errorf("%s declares %s, which conflicts with an import of the generated scaffold", path, ident.Name)
				}
			}
		}
	}
	return nil
}
