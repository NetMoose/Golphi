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
	"strings"
	"unicode"

	"github.com/NetMoose/Golphi/forms"
)

// Result records each output successfully published by Generate.
type Result struct {
	BindingsPath string
	MainCreated  bool
}

// Generate creates or updates the bindings for a saved form. When createMain
// is true, it also creates main.go if missing. It never rewrites the form or
// application code. If a later I/O operation fails, the result records the
// output already published.
func Generate(formPath string, createMain bool) (Result, error) {
	var result Result
	path, err := filepath.Abs(formPath)
	if err != nil {
		return result, err
	}
	dir, base := filepath.Dir(path), filepath.Base(path)
	bindingName, err := bindingsFileName(base)
	if err != nil {
		return result, err
	}
	input, err := readRegular(path)
	if err != nil {
		return result, fmt.Errorf("read saved form: %w", err)
	}
	doc, err := forms.Read(bytes.NewReader(input.data))
	if err != nil {
		return result, err
	}
	if err := doc.ValidateGoNames(); err != nil {
		return result, err
	}

	bindingPath, mainPath := filepath.Join(dir, bindingName), filepath.Join(dir, "main.go")
	bindings, err := optionalFile(bindingPath)
	if err != nil {
		return result, err
	}
	if bindings != nil && !bytes.HasPrefix(bindings.data, []byte(ownerHeader(base))) {
		return result, fmt.Errorf("%s is not a Golphi bindings file for %q", bindingPath, base)
	}
	main, err := optionalFile(mainPath)
	if err != nil {
		return result, err
	}
	writeMain := createMain && main == nil
	if err := checkPackage(dir, bindingName, writeMain, createMain && main != nil, doc.Controls); err != nil {
		return result, err
	}
	bindingSource, err := renderBindings(doc, base)
	if err != nil {
		return result, fmt.Errorf("format Go bindings: %w", err)
	}
	var starter []byte
	if writeMain {
		starter, err = format.Source([]byte(starterSource))
		if err != nil {
			return result, fmt.Errorf("format main.go: %w", err)
		}
	}

	if bindings == nil || !bytes.Equal(bindings.data, bindingSource) {
		if err := publish(bindingPath, bindingSource, bindings); err != nil {
			return result, fmt.Errorf("write Go bindings: %w", err)
		}
	}
	result.BindingsPath = bindingPath
	if writeMain {
		if err := publish(mainPath, starter, nil); err != nil {
			return result, fmt.Errorf("bindings written, create main.go: %w", err)
		}
		result.MainCreated = true
	}
	return result, nil
}

func bindingsFileName(base string) (string, error) {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if strings.HasSuffix(strings.ToLower(stem), ".form") {
		stem = stem[:len(stem)-len(".form")]
	}
	invalid := func() (string, error) {
		return "", fmt.Errorf("form filename %q must end in .json and start with a letter or digit; use letters, digits, spaces, dots, underscores or hyphens", base)
	}
	if !strings.EqualFold(ext, ".json") || stem == "" {
		return invalid()
	}
	for i, r := range stem {
		if unicode.IsLetter(r) || (r >= '0' && r <= '9') {
			continue
		}
		if i == 0 || !strings.ContainsRune(" ._-", r) {
			return invalid()
		}
	}
	leading, _, _ := strings.Cut(base, ".")
	device := strings.ToUpper(leading)
	// The Go embed loader rejects module paths with reserved device names on
	// every host, even if Linux can open the input file.
	if device == "CON" || device == "PRN" || device == "AUX" || device == "NUL" ||
		(len(device) == 4 && (strings.HasPrefix(device, "COM") || strings.HasPrefix(device, "LPT")) &&
			device[3] >= '1' && device[3] <= '9') {
		return "", fmt.Errorf("form filename %q uses a device name reserved by Go; rename the form", base)
	}
	return strings.NewReplacer(" ", "_", "-", "_", ".", "_").Replace(stem) + "_form_gen.go", nil
}

type regularFile struct {
	data []byte
	mode os.FileMode
}

func readRegular(path string) (*regularFile, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular file, not a symlink or directory", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &regularFile{data: data, mode: info.Mode().Perm()}, nil
}

func optionalFile(path string) (*regularFile, error) {
	file, err := readRegular(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return file, err
}

func checkPackage(dir, output string, writeMain, requireMain bool, controls []forms.Control) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	fields := make(map[string]string, len(controls))
	for _, control := range controls {
		fields[control.GoName] = control.ID
	}
	var mains int
	for _, entry := range entries {
		name := entry.Name()
		if name == output || entry.IsDir() || !strings.HasSuffix(name, ".go") ||
			strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		source, err := readRegular(path)
		if err != nil {
			return err
		}
		if bytes.HasPrefix(source.data, []byte(generatedHeader+"// Golphi form: ")) {
			return fmt.Errorf("%s already contains bindings for another Golphi form; use one form per package", dir)
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, source.data, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		if file.Name.Name != "main" {
			return fmt.Errorf("%s uses package %s; the scaffold requires package main", path, file.Name.Name)
		}
		for _, imp := range file.Imports {
			// Different files can share import aliases, but a file-level
			// alias cannot match a package-level generated declaration.
			if imp.Name == nil {
				continue
			}
			name := imp.Name.Name
			if bindingDeclaration(name) || (writeMain && (name == "run" || name == "main")) {
				return fmt.Errorf("%s imports a package as %s, which conflicts with the generated scaffold", path, name)
			}
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil {
					if id, ok := fields[d.Name.Name]; ok && receiverType(d) == "MainForm" {
						return fmt.Errorf("%s already defines MainForm.%s; choose a different Go name for control %q", path, d.Name.Name, id)
					}
					continue
				}
				if d.Name.Name == "main" {
					mains++
					if d.Type.Params.NumFields() != 0 || d.Type.Results.NumFields() != 0 || d.Type.TypeParams.NumFields() != 0 {
						return fmt.Errorf("%s has a main function with an incompatible signature", path)
					}
					continue
				}
				if err := checkDeclaration(path, d.Name.Name, writeMain); err != nil {
					return err
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if err := checkDeclaration(path, s.Name.Name, writeMain); err != nil {
							return err
						}
					case *ast.ValueSpec:
						for _, name := range s.Names {
							if err := checkDeclaration(path, name.Name, writeMain); err != nil {
								return err
							}
						}
					}
				}
			}
		}
	}
	if writeMain && mains != 0 {
		return fmt.Errorf("%s already has an entry point in another Go file", dir)
	}
	if mains > 1 || (requireMain && mains != 1) {
		return fmt.Errorf("%s must have exactly one func main()", dir)
	}
	return nil
}

func receiverType(decl *ast.FuncDecl) string {
	if decl.Recv.NumFields() != 1 {
		return ""
	}
	receiver := ast.Unparen(decl.Recv.List[0].Type)
	if pointer, ok := receiver.(*ast.StarExpr); ok {
		receiver = ast.Unparen(pointer.X)
	}
	name, ok := receiver.(*ast.Ident)
	if !ok {
		return ""
	}
	return name.Name
}

func bindingDeclaration(name string) bool {
	switch name {
	case "MainForm", "NewMainForm", "golphiFormJSON", "golphiBind":
		return true
	default:
		return false
	}
}

func checkDeclaration(path, name string, writeMain bool) error {
	if bindingDeclaration(name) {
		return fmt.Errorf("%s already declares %s; use a separate package for the Golphi scaffold", path, name)
	}
	switch name {
	case "bytes", "fmt", "forms", "ui":
		return fmt.Errorf("%s declares %s, which conflicts with an import of the generated bindings", path, name)
	case "main":
		return fmt.Errorf("%s declares main outside a function", path)
	case "os":
		if writeMain {
			return fmt.Errorf("%s declares %s, which conflicts with an import of the starter main.go", path, name)
		}
	case "run":
		if writeMain {
			return fmt.Errorf("%s already declares %s; use a separate package for the Golphi scaffold", path, name)
		}
	}
	return nil
}

// publish writes a complete temporary file first. A hard link only creates a
// new destination when the name is still free. Replacement requires the same
// owned file we validated during preflight.
func publish(path string, data []byte, previous *regularFile) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".golphi-scaffold-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	mode := os.FileMode(0644)
	if previous != nil {
		mode = previous.mode
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if previous == nil {
		return os.Link(tmp.Name(), path)
	}
	current, err := readRegular(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current.data, previous.data) {
		return fmt.Errorf("%s changed during generation; retry", path)
	}
	return os.Rename(tmp.Name(), path)
}
