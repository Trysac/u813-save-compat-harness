package savecompatharness

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
)

const manifestName = "collection.json"

var versionPattern = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

var shaPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// Entry is one stored save with its expected progress summary.
type Entry struct {
	// ID is the version and the first 12 hex digits of the sha256.
	ID string `json:"id"`

	// Version is the game version that wrote the save.
	Version string `json:"version"`

	// Format is the save format number of that version.
	Format int `json:"format"`

	// File is the path of the stored copy, relative to the collection root.
	File string `json:"file"`

	// SHA256 is the digest of the stored copy.
	SHA256 string `json:"sha256"`

	// Summary holds the expected progress fields.
	Summary map[string]any `json:"summary"`
}

// Collection is the manifest of stored saves.
type Collection struct {
	// Entries lists the stored saves.
	Entries []Entry `json:"entries"`
}

// AddOptions describes a save to store.
type AddOptions struct {
	// SavePath is the save to copy; it is only read.
	SavePath string

	// Version is the game version as MAJOR.MINOR.PATCH.
	Version string

	// Format is the save format number, at least 1.
	Format int

	// Summary is the expected progress summary, a non-empty object.
	Summary map[string]any

	// Apply writes the copy and the manifest; without it nothing is modified.
	Apply bool
}

// ParseSummary decodes an expected summary file.
func ParseSummary(data []byte) (map[string]any, error) {
	if len(data) > MaxConfigBytes {
		return nil, newError(CodeLimit, "summary exceeds %d bytes", MaxConfigBytes)
	}
	if !jsonDepthOK(data, MaxJSONDepth) {
		return nil, newError(CodeUsage, "summary is nested too deeply")
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil || len(m) == 0 {
		return nil, newError(CodeUsage, "summary must be a non-empty JSON object")
	}
	return m, nil
}

func validateEntry(e Entry) error {
	if !versionPattern.MatchString(e.Version) || !shaPattern.MatchString(e.SHA256) || e.Format < 1 || len(e.Summary) == 0 {
		return newError(CodeDamaged, "collection manifest holds an invalid entry")
	}
	wantID := e.Version + "-" + e.SHA256[:12]
	wantFile := "saves/" + wantID + ".sav"
	if e.ID != wantID || e.File != wantFile {
		return newError(CodeDamaged, "collection manifest holds an inconsistent entry")
	}
	return nil
}

// LoadCollection reads the manifest under root; a missing manifest is an empty collection.
func LoadCollection(root string) (Collection, error) {
	path := filepath.Join(root, manifestName)
	data, err := readBounded(path, MaxManifestBytes)
	if CodeOf(err) == CodeMissing {
		return Collection{Entries: []Entry{}}, nil
	}
	if err != nil {
		return Collection{}, err
	}
	var c Collection
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Collection{}, newError(CodeDamaged, "collection manifest is not valid JSON")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Collection{}, newError(CodeDamaged, "collection manifest has data after the JSON document")
	}
	if len(c.Entries) > MaxEntries {
		return Collection{}, newError(CodeLimit, "collection holds more than %d saves", MaxEntries)
	}
	for _, e := range c.Entries {
		if err := validateEntry(e); err != nil {
			return Collection{}, err
		}
	}
	if c.Entries == nil {
		c.Entries = []Entry{}
	}
	return c, nil
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Add stores a copy of a save in the collection under root. It is idempotent for the same
// bytes and version, and it only modifies files when opts.Apply is set.
func Add(root string, opts AddOptions) (Entry, error) {
	if !versionPattern.MatchString(opts.Version) {
		return Entry{}, newError(CodeUsage, "version %q is not MAJOR.MINOR.PATCH", opts.Version)
	}
	if opts.Format < 1 {
		return Entry{}, newError(CodeUsage, "format must be at least 1")
	}
	if len(opts.Summary) == 0 {
		return Entry{}, newError(CodeUsage, "an expected summary is required")
	}
	data, err := readBounded(opts.SavePath, MaxSaveBytes)
	if err != nil {
		return Entry{}, err
	}
	if len(data) == 0 {
		return Entry{}, newError(CodeDamaged, "the save is empty")
	}
	sum := sha256Hex(data)
	id := opts.Version + "-" + sum[:12]
	file := "saves/" + id + ".sav"
	entry := Entry{ID: id, Version: opts.Version, Format: opts.Format, File: file, SHA256: sum, Summary: opts.Summary}
	coll, err := LoadCollection(root)
	if err != nil {
		return Entry{}, err
	}
	for _, e := range coll.Entries {
		if e.ID == id {
			if e.Format != opts.Format || !reflect.DeepEqual(e.Summary, opts.Summary) {
				return Entry{}, newError(CodeUsage, "save %s is already stored with a different format or summary", id)
			}
			return e, nil
		}
	}
	if len(coll.Entries) >= MaxEntries {
		return Entry{}, newError(CodeLimit, "collection already holds %d saves", MaxEntries)
	}
	if !opts.Apply {
		return entry, nil
	}
	dir := filepath.Join(root, "saves")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Entry{}, newError(CodeIO, "cannot create the saves folder")
	}
	copyPath := filepath.Join(root, filepath.FromSlash(file))
	if err := writeFileAtomic(copyPath, data); err != nil {
		return Entry{}, newError(CodeIO, "cannot write the stored copy")
	}
	coll.Entries = append(coll.Entries, entry)
	out, _ := json.MarshalIndent(coll, "", "  ")
	if err := writeFileAtomic(filepath.Join(root, manifestName), out); err != nil {
		return Entry{}, newError(CodeIO, "cannot write the collection manifest")
	}
	return entry, nil
}
