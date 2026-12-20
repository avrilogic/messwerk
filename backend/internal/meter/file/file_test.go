package file_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"uuid"

	"messwerk/internal/kernel"
	"messwerk/internal/meter"
	"messwerk/internal/meter/file"
)

var start = time.Date(2026, 1, 2, 3, 4, 5, 678000, time.UTC)

func begin(t *testing.T, s *file.Store, name string) *meter.Recording {
	t.Helper()
	r, err := meter.NewRecording(uuid.NewV7(), name, meter.VoltDC, 10*time.Second, start)
	if err == nil {
		err = s.Insert(r)
	}
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func finish(t *testing.T, s *file.Store, r *meter.Recording) *meter.Recording {
	t.Helper()
	err := r.Stop(start.Add(time.Minute))
	if err == nil {
		r, err = s.Save(r)
	}
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLifeOfARecording(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "recordings")
	s := file.NewStore(dir)
	r := begin(t, s, "one")
	id := r.Data().ID

	// One multimeter, one running recording.
	second, err := meter.NewRecording(uuid.NewV7(), "two", meter.Ohm, 0, start)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Insert(second); !kernel.Is(err, kernel.Precondition) {
		t.Errorf("a second running recording: %v", err)
	}

	want := []meter.Point{{At: start.Add(time.Second), Value: -0.0518}, {At: start.Add(2 * time.Second), Overload: true}}
	for _, p := range want {
		if err := s.Append(id, p); err != nil {
			t.Fatal(err)
		}
	}
	// The machine stopped in the middle of a line.
	f, err := os.OpenFile(filepath.Join(dir, id.String()+".csv"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("2026-01-02T03:04:08Z,1"); err != nil {
		t.Fatal(err)
	}
	f.Close()

	left, err := s.Unfinished()
	if err != nil || len(left) != 1 || left[0].Recording.Data().ID != id || !left[0].Last.Equal(want[1].At) {
		t.Errorf("unfinished: %+v %v", left, err)
	}
	stale, err := s.Get(id)
	if err != nil || stale.Data() != r.Data() {
		t.Fatalf("read back %+v, want %+v (%v)", stale, r, err)
	}
	r = finish(t, s, r)
	if d := r.Data(); d.Version != 2 || d.State != meter.Finished || d.Interval != 10*time.Second || !d.EndedAt.Equal(start.Add(time.Minute)) {
		t.Errorf("saved %+v", d)
	}
	if got, err := s.Points(id); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("points %v, want %v (%v)", got, want, err)
	}

	// Whoever still holds version 1 can neither save nor delete.
	if _, err := s.Save(stale); !kernel.Is(err, kernel.Conflict) {
		t.Errorf("save of a stale recording: %v", err)
	}
	if err := s.Delete(stale); !kernel.Is(err, kernel.Conflict) {
		t.Errorf("delete of a stale recording: %v", err)
	}
	if err := s.Delete(r); err != nil {
		t.Error(err)
	}
	if _, err := s.Get(id); !kernel.Is(err, kernel.NotFound) {
		t.Errorf("after delete: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("%d files are left", len(left))
	}
}

func TestList(t *testing.T) {
	s := file.NewStore(filepath.Join(t.TempDir(), "recordings"))
	if rows, err := s.List(uuid.Nil(), 2); err != nil || len(rows) != 0 {
		t.Errorf("without a folder: %v %v", rows, err)
	}
	for _, name := range []string{"1", "2", "3"} {
		r := begin(t, s, name)
		if err := s.Append(r.Data().ID, meter.Point{At: start}); err != nil {
			t.Fatal(err)
		}
		finish(t, s, r)
	}
	page := func(before uuid.UUID) (names string, last uuid.UUID) {
		rows, err := s.List(before, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			names, last = names+r.Name, r.ID
			if r.Points != 1 {
				t.Errorf("%s has %d points", r.Name, r.Points)
			}
		}
		return names, last
	}
	first, last := page(uuid.Nil())
	second, _ := page(last)
	if first != "32" || second != "1" {
		t.Errorf("pages %q, %q", first, second)
	}
}

func TestSettings(t *testing.T) {
	s := file.Settings(filepath.Join(t.TempDir(), "meter.json"))
	if d, err := s.Interval(); d != 0 || err != nil {
		t.Errorf("before the first one: %v %v", d, err)
	}
	if err := s.SaveInterval(5 * time.Minute); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Interval(); d != 5*time.Minute || err != nil {
		t.Errorf("%v %v", d, err)
	}
}
