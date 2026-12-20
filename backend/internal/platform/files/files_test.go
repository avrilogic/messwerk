package files_test

import (
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"messwerk/internal/platform/files"
)

func TestWriteAndRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "thing.json")
	v := "untouched"
	if ok, err := files.Read(path, &v); ok || err != nil || v != "untouched" {
		t.Errorf("a missing file: %v %v %q", ok, err, v)
	}
	for _, want := range []string{"one", "two"} {
		if err := files.Write(path, want); err != nil {
			t.Fatal(err)
		}
		if ok, err := files.Read(path, &v); !ok || err != nil || v != want {
			t.Errorf("read %q, want %q (%v %v)", v, want, ok, err)
		}
	}
	// Nothing is left beside it.
	if list, _ := os.ReadDir(filepath.Dir(path)); len(list) != 1 {
		t.Errorf("the folder has %d files", len(list))
	}
	if err := os.WriteFile(path, []byte(`"tw`), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := files.Read(path, &v); ok || err == nil {
		t.Error("a broken file must be an error, not an empty one")
	}
}

func TestFolder(t *testing.T) {
	f := files.Folder(filepath.Join(t.TempDir(), "things"))
	if ids, err := f.IDs(uuid.Nil()); err != nil || len(ids) != 0 {
		t.Errorf("a missing folder: %v %v", ids, err)
	}
	a, b, c := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	for _, id := range []uuid.UUID{b, a, c} {
		if err := f.Write(id, id.String()); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(f.Path(a, ".csv"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(f), "notes.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if ids, err := f.IDs(uuid.Nil()); err != nil || len(ids) != 3 || ids[0] != c || ids[2] != a {
		t.Errorf("newest first: %v %v", ids, err)
	}
	if ids, err := f.IDs(c); err != nil || len(ids) != 2 || ids[0] != b {
		t.Errorf("before the newest: %v %v", ids, err)
	}
	if err := f.Remove(a, ".csv", ".mp4"); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(f.Path(a, ".csv")); err == nil {
		t.Error("the points are still there")
	}
}
