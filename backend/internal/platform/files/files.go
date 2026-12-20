// Package files keeps things as JSON files. A file is always the old or the
// new version, never half of one, also if the machine stops while it is
// written.
package files

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"uuid"
)

// Write stores v under path and makes its folder if needed.
func Write(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone already if everything went well
	_, err = f.Write(append(b, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Read fills v from path. It reports false, and leaves v alone, if there is
// no such file.
func Read(path string, v any) (bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, nil
}

// Folder holds one JSON file per id, and what belongs to it beside it. The
// ids ascend with time.
type Folder string

// Path is the file of id with this ending, e.g. ".csv".
func (f Folder) Path(id uuid.UUID, ending string) string {
	return filepath.Join(string(f), id.String()+ending)
}

// Write stores v as the JSON file of id.
func (f Folder) Write(id uuid.UUID, v any) error { return Write(f.Path(id, ".json"), v) }

// Read fills v from the JSON file of id and reports whether there is one.
func (f Folder) Read(id uuid.UUID, v any) (bool, error) { return Read(f.Path(id, ".json"), v) }

// Remove deletes the JSON file first, so id is gone at once, and then what
// belongs to it.
func (f Folder) Remove(id uuid.UUID, endings ...string) error {
	if err := os.Remove(f.Path(id, ".json")); err != nil {
		return err
	}
	for _, e := range endings {
		if err := os.Remove(f.Path(id, e)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// IDs returns the ids, newest first: all of them, or only those before one.
func (f Folder) IDs(before uuid.UUID) ([]uuid.UUID, error) {
	entries, err := os.ReadDir(string(f))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, e := range entries { // sorted by name
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		id, err := uuid.Parse(name)
		if err != nil || before != uuid.Nil() && name >= before.String() {
			continue
		}
		ids = append(ids, id)
	}
	slices.Reverse(ids)
	return ids, nil
}
