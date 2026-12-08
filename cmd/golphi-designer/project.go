package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/NetMoose/Golphi/forms"
	"github.com/NetMoose/Golphi/internal/designerproject"
	"github.com/NetMoose/Golphi/internal/formscaffold"
)

type projectSession struct {
	path          string
	manifest      *designerproject.Project
	savedManifest []byte
	drafts        []formDraft
	active        int
	changed       bool
}

type formDraft struct {
	doc       *forms.Document
	saved     []byte
	savedDisk []byte
}

type editDecision int

const (
	cancelEdits editDecision = iota
	saveEdits
	discardEdits
)

func openedDraft(doc *forms.Document) (formDraft, error) {
	saved, err := json.Marshal(doc)
	if err != nil {
		return formDraft{}, err
	}
	// Legacy names are a pending change until the user saves them.
	doc.AssignGoNames()
	return formDraft{doc: doc, saved: saved}, nil
}

func newProjectDraft() (formDraft, error) {
	doc := newDocument()
	disk, err := encodeForm(doc)
	if err != nil {
		return formDraft{}, err
	}
	draft, err := openedDraft(doc)
	draft.savedDisk = disk
	return draft, err
}

func encodeForm(doc *forms.Document) ([]byte, error) {
	var data bytes.Buffer
	err := doc.Write(&data)
	return data.Bytes(), err
}

func (d formDraft) dirty() bool {
	saved := d.saved
	if saved == nil {
		saved, _ = json.Marshal(newDocument())
	}
	current, err := json.Marshal(d.doc)
	return err != nil || !bytes.Equal(saved, current)
}

func (e *editor) activeDraft() formDraft {
	draft := formDraft{doc: e.doc, saved: e.savedForm}
	if p := e.project; p != nil {
		draft.savedDisk = p.drafts[p.active].savedDisk
	}
	return draft
}

func (e *editor) dirty() bool {
	if e.activeDraft().dirty() {
		return true
	}
	if p := e.project; p != nil {
		if p.changed {
			return true
		}
		for i, draft := range p.drafts {
			if i != p.active && draft.dirty() {
				return true
			}
		}
	}
	return false
}

func (p *projectSession) formPath(i int) string {
	return filepath.Join(filepath.Dir(p.path), filepath.FromSlash(p.manifest.Forms[i].Path))
}

func (e *editor) openProject(path string) error {
	saved, err := readManifest(path)
	if err != nil {
		return err
	}
	manifest, err := designerproject.Load(path)
	if err != nil {
		return err
	}
	project := &projectSession{path: path, manifest: manifest, savedManifest: saved}
	source, err := project.openSourceDir(false)
	if err != nil {
		return err
	}
	defer source.Close()
	mainIndex := 0
	for i, entry := range manifest.Forms {
		name := filepath.Base(entry.Path)
		data, err := readProjectFile(source, name)
		if err != nil {
			return err
		}
		doc, err := forms.Read(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("%s: %w", entry.Path, err)
		}
		draft, err := openedDraft(doc)
		if err != nil {
			return err
		}
		draft.savedDisk = data
		project.drafts = append(project.drafts, draft)
		if entry.GoName == manifest.MainForm {
			mainIndex = i
		}
	}
	if err := project.checkManifestRevision(); err != nil {
		return err
	}
	e.project = project
	e.activateProjectForm(mainIndex)
	return nil
}

func (e *editor) activateProjectForm(i int) {
	p := e.project
	p.active = i
	draft := p.drafts[i]
	e.setDocument(draft.doc)
	e.savedPath, e.savedForm = p.formPath(i), draft.saved
}

func (e *editor) selectProjectForm(i int) {
	p := e.project
	if i >= 0 && i < len(p.drafts) && i != p.active {
		p.drafts[p.active] = e.activeDraft()
		e.activateProjectForm(i)
	}
}

func (e *editor) createProject(root, command string) error {
	root, err := absoluteFormPath(root)
	if err != nil {
		return err
	}
	if _, err := designerproject.ModulePath(root); err != nil {
		return err
	}
	p := &projectSession{
		path: filepath.Join(root, designerproject.Filename),
		manifest: &designerproject.Project{
			Version: designerproject.Version, Command: command, MainForm: "MainForm",
			Forms: []designerproject.Entry{{Path: designerproject.SourceDir + "/main.form.json", GoName: "MainForm"}},
		},
	}
	if err := p.manifest.Validate(); err != nil {
		return err
	}
	if _, err := os.Lstat(p.path); err == nil {
		return fmt.Errorf("проект %s уже существует", p.path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	source, err := p.openSourceDir(true)
	if err != nil {
		return err
	}
	defer source.Close()
	draft, err := newProjectDraft()
	if err != nil {
		return err
	}
	mainName := filepath.Base(p.formPath(0))
	if err := writeNewForm(source, mainName, draft.savedDisk); err != nil {
		return err
	}
	if err := designerproject.Save(p.path, p.manifest); err != nil {
		return errors.Join(err, source.Remove(mainName))
	}
	if err := p.rememberManifest(); err != nil {
		return err
	}
	p.drafts = []formDraft{draft}
	e.project = p
	e.activateProjectForm(0)
	return nil
}

func (p *projectSession) openSourceDir(create bool) (*os.Root, error) {
	root, err := os.OpenRoot(filepath.Dir(p.path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir := filepath.FromSlash(designerproject.SourceDir)
	for _, path := range []string{filepath.Dir(dir), dir} {
		if create {
			if err := root.Mkdir(path, 0755); err != nil && !errors.Is(err, os.ErrExist) {
				return nil, err
			}
		}
		info, err := root.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s должен быть обычным каталогом", filepath.Join(root.Name(), path))
		}
	}
	return root.OpenRoot(dir)
}

func (e *editor) renameProjectForm(name string) error {
	p := e.project
	previous := p.manifest.Forms[p.active].GoName
	if name == previous {
		return nil
	}
	next := *p.manifest
	next.Forms = slices.Clone(next.Forms)
	next.Forms[p.active].GoName = name
	if next.MainForm == previous {
		next.MainForm = name
	}
	if err := next.Validate(); err != nil {
		return err
	}
	p.manifest, p.changed = &next, true
	return nil
}

func (e *editor) makeProjectFormMain() {
	p := e.project
	name := p.manifest.Forms[p.active].GoName
	if p.manifest.MainForm != name {
		p.manifest.MainForm, p.changed = name, true
	}
}

func (e *editor) saveProject() error {
	p := e.project
	if err := p.checkManifestRevision(); err != nil {
		return err
	}
	source, err := p.openSourceDir(false)
	if err != nil {
		return err
	}
	defer source.Close()

	p.drafts[p.active] = e.activeDraft()
	for i, draft := range p.drafts {
		if err := checkRevision(source, filepath.Base(p.formPath(i)), draft.savedDisk); err != nil {
			return err
		}
	}
	for i, draft := range p.drafts {
		if !draft.dirty() {
			continue
		}
		saved, err := json.Marshal(draft.doc)
		if err != nil {
			return err
		}
		path := p.formPath(i)
		disk, err := replaceSource(source, filepath.Base(path), draft)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		p.drafts[i].saved, p.drafts[i].savedDisk = saved, disk
		if i == p.active {
			e.savedForm = saved
		}
	}
	if p.changed {
		if err := designerproject.SaveRevision(p.path, p.manifest, p.savedManifest); err != nil {
			return err
		}
		if err := p.rememberManifest(); err != nil {
			return err
		}
		p.changed = false
	}
	return nil
}

func readManifest(path string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readProjectFile(root, filepath.Base(path))
}

func (p *projectSession) rememberManifest() error {
	saved, err := readManifest(p.path)
	if err != nil {
		return err
	}
	var disk designerproject.Project
	if err := json.Unmarshal(saved, &disk); err != nil ||
		disk.Version != p.manifest.Version || disk.Command != p.manifest.Command ||
		disk.MainForm != p.manifest.MainForm || !slices.Equal(disk.Forms, p.manifest.Forms) {
		return revisionError(p.path)
	}
	p.savedManifest = saved
	return nil
}

func (p *projectSession) checkManifestRevision() error {
	disk, err := readManifest(p.path)
	if err != nil {
		return err
	}
	if !bytes.Equal(disk, p.savedManifest) {
		return revisionError(p.path)
	}
	return nil
}

func checkRevision(source *os.Root, name string, saved []byte) error {
	disk, err := readProjectFile(source, name)
	if err != nil {
		return err
	}
	if !bytes.Equal(disk, saved) {
		return revisionError(filepath.Join(source.Name(), name))
	}
	return nil
}

func revisionError(path string) error {
	return fmt.Errorf("%s изменился на диске: откройте проект заново", path)
}

func readProjectFile(source *os.Root, name string) ([]byte, error) {
	info, err := source.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s должен быть обычным файлом", filepath.Join(source.Name(), name))
	}
	return source.ReadFile(name)
}

func (e *editor) canExcludeProjectForm() error {
	p := e.project
	if p.manifest.Forms[p.active].GoName == p.manifest.MainForm {
		return errors.New("сначала назначьте главной другую форму")
	}
	return nil
}

func (e *editor) excludeProjectForm(decision editDecision) error {
	if decision == cancelEdits {
		return nil
	}
	if err := e.canExcludeProjectForm(); err != nil {
		return err
	}
	p := e.project
	if decision == saveEdits && e.activeDraft().dirty() {
		if err := p.checkManifestRevision(); err != nil {
			return err
		}
		source, err := p.openSourceDir(false)
		if err != nil {
			return err
		}
		defer source.Close()
		if _, err := replaceSource(source, filepath.Base(e.savedPath), e.activeDraft()); err != nil {
			return fmt.Errorf("%s: %w", e.savedPath, err)
		}
	}
	i := p.active
	p.manifest.Forms = slices.Delete(p.manifest.Forms, i, i+1)
	p.drafts = slices.Delete(p.drafts, i, i+1)
	p.changed = true
	e.activateProjectForm(min(i, len(p.drafts)-1))
	return nil
}

func (e *editor) appendProjectForm(entry designerproject.Entry, draft formDraft, write func(string) error) error {
	p := e.project
	next := *p.manifest
	next.Forms = append(slices.Clone(next.Forms), entry)
	if err := next.Validate(); err != nil {
		return err
	}
	if write != nil {
		if err := write(filepath.Base(entry.Path)); err != nil {
			return err
		}
	}
	p.drafts[p.active] = e.activeDraft()
	p.drafts = append(p.drafts, draft)
	p.manifest, p.changed = &next, true
	e.activateProjectForm(len(p.drafts) - 1)
	return nil
}

func (e *editor) createProjectForm(stem, name string) error {
	source, err := e.project.openSourceDir(false)
	if err != nil {
		return err
	}
	defer source.Close()
	draft, err := newProjectDraft()
	if err != nil {
		return err
	}
	entry := designerproject.Entry{Path: designerproject.SourceDir + "/" + stem + ".form.json", GoName: name}
	return e.appendProjectForm(entry, draft, func(name string) error {
		return writeNewForm(source, name, draft.savedDisk)
	})
}

type importConflict struct{ stem string }

func (e *importConflict) Error() string {
	return fmt.Sprintf("%s.form.json уже существует. Выберите другое имя.", e.stem)
}

func (e *editor) importProjectForm(source, stem string) error {
	p := e.project
	destination, err := p.openSourceDir(false)
	if err != nil {
		return err
	}
	defer destination.Close()
	source, err = absoluteFormPath(source)
	if err != nil {
		return err
	}
	if !strings.HasSuffix(strings.ToLower(source), ".json") {
		return errors.New("имя исходного файла должно заканчиваться на .json")
	}
	root := filepath.Dir(p.path)
	relative, err := filepath.Rel(root, source)
	if err != nil {
		return err
	}
	relative = filepath.ToSlash(relative)
	useOriginal := designerproject.ValidSourcePath(relative)
	var data []byte
	if useOriginal {
		data, err = readProjectFile(destination, filepath.Base(relative))
	} else {
		info, err := os.Stat(source)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s должен быть обычным файлом", source)
		}
		data, err = os.ReadFile(source)
		if err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	doc, err := forms.Read(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	draft, err := openedDraft(doc)
	if err != nil {
		return err
	}

	draft.savedDisk = data
	var write func(string) error
	if !useOriginal {
		if stem == "" {
			base := filepath.Base(source)
			stem = base[:len(base)-len(".json")]
			if strings.HasSuffix(strings.ToLower(stem), ".form") {
				stem = stem[:len(stem)-len(".form")]
			}
		}
		relative = designerproject.SourceDir + "/" + stem + ".form.json"
		if !designerproject.ValidSourcePath(relative) {
			return fmt.Errorf("недопустимое имя файла %q", stem)
		}
		for _, form := range p.manifest.Forms {
			if strings.EqualFold(form.Path, relative) {
				return &importConflict{stem: stem}
			}
		}
		taken, err := sourceNameTaken(destination, filepath.Base(relative))
		if err != nil {
			return err
		}
		if taken {
			return &importConflict{stem: stem}
		}
		write = func(name string) error {
			err := writeNewSource(destination, name, data)
			if errors.Is(err, os.ErrExist) {
				return &importConflict{stem: stem}
			}
			return err
		}
	}
	name := strings.TrimSuffix(filepath.Base(relative), ".form.json")
	entry := designerproject.Entry{Path: relative, GoName: p.availableGoName(name)}
	return e.appendProjectForm(entry, draft, write)
}

func (p *projectSession) availableGoName(stem string) string {
	var name strings.Builder
	upper := true
	for _, r := range stem {
		switch {
		case 'A' <= r && r <= 'Z':
			name.WriteRune(r)
			upper = false
		case 'a' <= r && r <= 'z':
			if upper {
				r -= 'a' - 'A'
			}
			name.WriteRune(r)
			upper = false
		case '0' <= r && r <= '9':
			if name.Len() > 0 {
				name.WriteRune(r)
			}
		default:
			upper = true
		}
	}
	base := name.String()
	if base == "" {
		base = "Imported"
	}
	if !strings.HasSuffix(base, "Form") {
		base += "Form"
	}
	candidate := base
	for i := 2; slices.ContainsFunc(p.manifest.Forms, func(form designerproject.Entry) bool {
		return form.GoName == candidate
	}); i++ {
		candidate = fmt.Sprintf("%s%d", base, i)
	}
	return candidate
}

func sourceNameTaken(source *os.Root, name string) (bool, error) {
	entries, err := fs.ReadDir(source.FS(), ".")
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(entries, func(entry fs.DirEntry) bool {
		return strings.EqualFold(entry.Name(), name)
	}), nil
}

func writeNewForm(source *os.Root, name string, data []byte) error {
	taken, err := sourceNameTaken(source, name)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("%s уже существует", name)
	}
	return writeNewSource(source, name, data)
}

func replaceSource(source *os.Root, name string, draft formDraft) ([]byte, error) {
	data, err := encodeForm(draft.doc)
	if err != nil {
		return nil, err
	}
	temporary := ".golphi-form-" + rand.Text()
	if err := writeNewSource(source, temporary, data); err != nil {
		return nil, err
	}
	defer source.Remove(temporary)
	if err := checkRevision(source, name, draft.savedDisk); err != nil {
		return nil, err
	}
	return data, source.Rename(temporary, name)
}

func writeNewSource(source *os.Root, name string, data []byte) error {
	file, err := source.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, source.Remove(name))
	}
	return nil
}

func (e *editor) generateProject(createMain bool, decision editDecision) (formscaffold.ProjectResult, error) {
	if decision == cancelEdits {
		return formscaffold.ProjectResult{}, nil
	}
	if e.dirty() && decision != saveEdits {
		return formscaffold.ProjectResult{}, errors.New("перед генерацией сохраните проект")
	}
	if err := e.saveProject(); err != nil {
		return formscaffold.ProjectResult{}, err
	}
	return formscaffold.GenerateProject(e.project.path, createMain)
}
