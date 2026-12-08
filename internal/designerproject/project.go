// Package designerproject reads and writes Golphi project manifests.
package designerproject

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/NetMoose/Golphi/forms"
)

const (
	Filename  = "app.golphi.json"
	SourceDir = "internal/src_forms"
	Version   = 1
)

// Project describes an application's command and its ordered set of forms.
type Project struct {
	Version  int     `json:"version"`
	Command  string  `json:"command"`
	MainForm string  `json:"mainForm"`
	Forms    []Entry `json:"forms"`
}

// Entry assigns an exported Go type name to a project-relative form source.
type Entry struct {
	Path   string `json:"path"`
	GoName string `json:"goName"`
}

// Validate checks a manifest's fields without accessing its files.
func (p *Project) Validate() error {
	if p == nil {
		return errors.New("project is nil")
	}
	if p.Version != Version {
		return fmt.Errorf("version: unsupported project version %d (want %d)", p.Version, Version)
	}
	if !validImportSegment(p.Command) || strings.HasPrefix(p.Command, "-") {
		return fmt.Errorf("command: %q must be a single portable Go package directory name", p.Command)
	}
	paths := make(map[string]int, len(p.Forms))
	names := make(map[string]int, len(p.Forms))
	for i, entry := range p.Forms {
		if !ValidSourcePath(entry.Path) {
			return fmt.Errorf("forms[%d].path: %q must be %s/<name>.form.json", i, entry.Path, SourceDir)
		}
		key := strings.Map(foldRune, entry.Path)
		if previous, ok := paths[key]; ok {
			return fmt.Errorf("forms[%d].path: duplicate %q (already used by forms[%d])", i, entry.Path, previous)
		}
		if !token.IsIdentifier(entry.GoName) || !token.IsExported(entry.GoName) {
			return fmt.Errorf("forms[%d].goName: %q must be an exported Go identifier", i, entry.GoName)
		}
		if previous, ok := names[entry.GoName]; ok {
			return fmt.Errorf("forms[%d].goName: duplicate %q (already used by forms[%d])", i, entry.GoName, previous)
		}
		paths[key] = i
		names[entry.GoName] = i
	}
	if _, ok := names[p.MainForm]; !ok {
		return fmt.Errorf("mainForm: no form with goName %q", p.MainForm)
	}
	return nil
}

// ValidSourcePath reports whether a path names an embeddable form source
// directly in SourceDir. Project paths always use forward slashes.
func ValidSourcePath(path string) bool {
	name, ok := strings.CutPrefix(path, SourceDir+"/")
	if !ok || !strings.HasSuffix(name, ".form.json") || name == ".form.json" || reservedName(name) {
		return false
	}
	// Match the portable filename characters accepted by go:embed.
	for _, r := range name {
		if !unicode.IsLetter(r) && !asciiDigit(r) && !strings.ContainsRune("!#$%&()+,-.=@[]^_{}~ ", r) {
			return false
		}
	}
	return true
}

func foldRune(r rune) rune {
	// SimpleFold visits each member in ascending order, then returns to the
	// smallest member of the equivalence class.
	for {
		next := unicode.SimpleFold(r)
		if next <= r {
			return next
		}
		r = next
	}
}

// Load reads a manifest and checks the module and all referenced sources.
func Load(path string) (*Project, error) {
	root, err := openProjectRoot(path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data, err := readRegular(root, Filename)
	if err != nil {
		return nil, fmt.Errorf("read project %s: %w", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var project Project
	if err := dec.Decode(&project); err != nil {
		return nil, fmt.Errorf("read project %s: %w", path, err)
	}
	if err := dec.Decode(new(json.RawMessage)); err == nil {
		return nil, fmt.Errorf("read project %s: expected a single JSON document", path)
	} else if err != io.EOF {
		return nil, fmt.Errorf("read project %s: %w", path, err)
	}
	if err := project.validateFiles(root); err != nil {
		return nil, fmt.Errorf("read project %s: %w", path, err)
	}
	return &project, nil
}

// Save checks the project and its sources, then publishes a complete manifest.
func Save(path string, project *Project) error {
	return save(path, project, nil)
}

// SaveRevision publishes the manifest only if its current bytes match expected.
func SaveRevision(path string, project *Project, expected []byte) error {
	return save(path, project, &expected)
}

func save(path string, project *Project, expected *[]byte) error {
	root, err := openProjectRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := project.validateFiles(root); err != nil {
		return fmt.Errorf("save project %s: %w", path, err)
	}
	if err := publish(root, project, expected); err != nil {
		return fmt.Errorf("save project %s: %w", path, err)
	}
	return nil
}

func openProjectRoot(path string) (*os.Root, error) {
	if filepath.Base(path) != Filename {
		return nil, fmt.Errorf("project path %q must name %s in the module root", path, Filename)
	}
	return os.OpenRoot(filepath.Dir(path))
}

func (p *Project) validateFiles(root *os.Root) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if _, err := modulePath(root); err != nil {
		return err
	}
	for _, dir := range []string{"internal", filepath.FromSlash(SourceDir)} {
		info, err := root.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s must be an ordinary directory", dir)
		}
	}
	for i, entry := range p.Forms {
		data, err := readRegular(root, filepath.FromSlash(entry.Path))
		if err == nil {
			_, err = forms.Read(bytes.NewReader(data))
		}
		if err != nil {
			return fmt.Errorf("forms[%d].path %q (%s): %w", i, entry.Path, entry.GoName, err)
		}
	}
	return nil
}

func readRegular(root *os.Root, path string) ([]byte, error) {
	previous, err := root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !previous.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be an ordinary file", path)
	}
	file, err := root.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(previous, current) {
		return nil, fmt.Errorf("%s changed while opening it; retry", path)
	}
	return io.ReadAll(file)
}

func publish(root *os.Root, project *Project, expected *[]byte) error {
	previous, err := root.Lstat(Filename)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	mode := os.FileMode(0644)
	if previous != nil {
		if !previous.Mode().IsRegular() {
			return fmt.Errorf("%s must be an ordinary file", Filename)
		}
		mode = previous.Mode().Perm()
	}
	tmp, err := os.CreateTemp(root.Name(), ".golphi-project-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	writeErr := enc.Encode(project)
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	name := filepath.Base(tmp.Name())
	if expected != nil {
		data, err := readRegular(root, Filename)
		if errors.Is(err, os.ErrNotExist) {
			return revisionChanged()
		}
		if err != nil {
			return err
		}
		if previous == nil || !bytes.Equal(data, *expected) {
			return revisionChanged()
		}
	}
	if previous == nil {
		return root.Link(name, Filename)
	}
	current, err := root.Lstat(Filename)
	if err != nil {
		return err
	}
	if !os.SameFile(previous, current) || current.Size() != previous.Size() || !current.ModTime().Equal(previous.ModTime()) {
		return fmt.Errorf("%s changed while saving it; retry", Filename)
	}
	return root.Rename(name, Filename)
}

func revisionChanged() error {
	return fmt.Errorf("%s changed on disk; reopen the project", Filename)
}

// ModulePath returns the declared module path of the existing go.mod in root.
func ModulePath(root string) (string, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	return modulePath(dir)
}

func modulePath(root *os.Root) (string, error) {
	data, err := readRegular(root, "go.mod")
	if err != nil {
		return "", fmt.Errorf("read go.mod: %w", err)
	}
	var module string
	var block string
	for line := range strings.SplitSeq(string(data), "\n") {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if block != "" && fields[0] == ")" {
			block = ""
			continue
		}
		if block == "" && len(fields) == 2 && fields[1] == "(" {
			block = fields[0]
			continue
		}
		if block != "module" {
			if block != "" || fields[0] != "module" {
				continue
			}
			fields = fields[1:]
		}
		if module != "" {
			return "", errors.New("go.mod: duplicate module directive")
		}
		if len(fields) != 1 {
			return "", errors.New("go.mod: expected 'module <path>'")
		}
		module = fields[0]
		if strings.HasPrefix(module, `"`) {
			module, err = strconv.Unquote(module)
			if err != nil {
				return "", fmt.Errorf("go.mod: invalid quoted module path: %w", err)
			}
		}
		if module == "" || strings.HasPrefix(module, "-") {
			return "", fmt.Errorf("go.mod: invalid module path %q", module)
		}
		for segment := range strings.SplitSeq(module, "/") {
			if !validImportSegment(segment) {
				return "", fmt.Errorf("go.mod: invalid module path %q", module)
			}
		}
	}
	if module == "" {
		return "", errors.New("go.mod: missing module directive")
	}
	return module, nil
}

func validImportSegment(name string) bool {
	if name == "" || strings.HasSuffix(name, ".") || reservedName(name) {
		return false
	}
	base, _, _ := strings.Cut(name, ".")
	if tail := strings.LastIndexByte(base, '~'); tail >= 0 && tail < len(base)-1 &&
		strings.TrimLeft(base[tail+1:], "0123456789") == "" {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') &&
			!asciiDigit(r) && !strings.ContainsRune("-._~+", r) {
			return false
		}
	}
	return true
}

func reservedName(name string) bool {
	base, _, _ := strings.Cut(name, ".")
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) &&
		base[3] >= '1' && base[3] <= '9'
}

func asciiDigit(r rune) bool {
	return r >= '0' && r <= '9'
}
