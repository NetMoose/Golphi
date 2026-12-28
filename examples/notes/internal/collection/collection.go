// Package collection stores the notes editor's complete document in one JSON file.
package collection

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type Note struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type Notes []Note

func Load(path string) (Notes, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// encoding/json would silently replace invalid UTF-8.
	if !utf8.Valid(data) {
		return nil, errors.New("invalid UTF-8 in notes file")
	}
	// Both editable fields may be empty, but must be present.
	var rows []struct {
		ID    string  `json:"id"`
		Title *string `json:"title"`
		Text  *string `json:"text"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rows); err != nil {
		return nil, err
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return nil, errors.New("unexpected data after notes")
	}
	notes := make(Notes, len(rows))
	for i, r := range rows {
		if r.Title == nil || r.Text == nil {
			return nil, fmt.Errorf("note %d requires title and text", i+1)
		}
		notes[i] = Note{ID: r.ID, Title: *r.Title, Text: *r.Text}
	}
	if err := notes.validate(); err != nil {
		return nil, err
	}
	return notes, nil
}

func (n Notes) validate() error {
	if len(n) == 0 {
		return errors.New("empty notes collection")
	}
	seen := make(map[string]bool, len(n))
	for i, note := range n {
		if strings.TrimSpace(note.ID) == "" || seen[note.ID] {
			return fmt.Errorf("note %d requires a unique, nonempty ID", i+1)
		}
		seen[note.ID] = true
		for _, s := range []string{note.ID, note.Title, note.Text} {
			if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
				return fmt.Errorf("note %d contains invalid UTF-8 or NUL", i+1)
			}
		}
		// GtkEntryBuffer truncates longer UTF-8 titles on display.
		if len(note.Title) > 65534 {
			return fmt.Errorf("note %d title exceeds 65534 bytes", i+1)
		}
		if strings.ContainsAny(note.Title, "\r\n\u0085\u2028\u2029") {
			return fmt.Errorf("note %d requires a single-line title", i+1)
		}
	}
	return nil
}

// Save replaces path only after the entire collection has been written and closed.
func (n Notes) Save(path string) error {
	if err := n.validate(); err != nil {
		return err
	}
	// Renaming over a symlink would replace the link itself.
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s: not a regular file", path)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".notes-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(n)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

// Find returns an editable note in the full collection, including hidden notes.
func (n Notes) Find(id string) *Note {
	for i := range n {
		if n[i].ID == id {
			return &n[i]
		}
	}
	return nil
}

// Filter returns the visible rows and the active row's new index, or -1 if hidden.
func (n Notes) Filter(query, activeID string) (ids, titles []string, index int) {
	query = strings.ToLower(query)
	index = -1
	for _, note := range n {
		if query != "" && !strings.Contains(strings.ToLower(note.Title), query) && !strings.Contains(strings.ToLower(note.Text), query) {
			continue
		}
		if note.ID == activeID {
			index = len(ids)
		}
		ids = append(ids, note.ID)
		titles = append(titles, note.Title)
	}
	return
}
