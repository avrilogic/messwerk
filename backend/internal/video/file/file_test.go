package file_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"uuid"

	"messwerk/internal/kernel"
	"messwerk/internal/video"
	"messwerk/internal/video/file"
)

var start = time.Date(2026, 1, 2, 3, 4, 5, 678000, time.UTC)

func store(t *testing.T) (*file.Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := file.NewStore(filepath.Join(dir, "videos"), filepath.Join(dir, "video.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func TestLifeOfAVideo(t *testing.T) {
	s, dir := store(t)
	set := video.Setup{Mode: video.Mode{Standard: "PAL", Format: "YUYV", Width: 720, Height: 576, Rate: 25}, Shape: "4:3", Interlaced: true, Card: "Stick"}
	r, err := video.NewRecording(uuid.NewV7(), "tape", "Grabber", set, start)
	if err == nil {
		err = s.Insert(r)
	}
	if err != nil {
		t.Fatal(err)
	}
	id := r.Data().ID
	written := start.Add(time.Hour)
	if err := os.WriteFile(s.File(id), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(s.File(id), written, written); err != nil {
		t.Fatal(err)
	}

	left, err := s.Unfinished()
	if err != nil || len(left) != 1 || left[0].Recording.Data() != r.Data() || !left[0].Last.Equal(written) {
		t.Errorf("unfinished: %+v %v", left, err)
	}
	stale, err := s.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.End(video.StillFor, written); err != nil {
		t.Fatal(err)
	}
	if r, err = s.Save(r); err != nil || r.Data().Version != 2 {
		t.Fatalf("save: %v", err)
	}
	if list, err := s.List(uuid.Nil(), 5); err != nil || len(list) != 1 || list[0].Size != 5 || list[0].Data != r.Data() {
		t.Errorf("list: %+v %v", list, err)
	}
	if left, err := s.Unfinished(); err != nil || len(left) != 0 {
		t.Errorf("unfinished after the end: %+v %v", left, err)
	}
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
	if list, _ := os.ReadDir(filepath.Join(dir, "videos")); len(list) != 0 {
		t.Errorf("%d files are left", len(list))
	}
}

func TestConfigs(t *testing.T) {
	s, _ := store(t)
	if all, err := s.Configs(); err != nil || len(all) != 0 {
		t.Errorf("at first: %v %v", all, err)
	}
	want := map[string]video.Config{
		"a": {Setup: &video.Setup{Shape: "16:9"}, Controls: map[uint32]int64{0x00980900: -5}},
		"b": {Rule: &video.Rule{Still: time.Minute, Changes: video.LargeChanges}},
	}
	if err := s.SaveConfigs(want); err != nil {
		t.Fatal(err)
	}
	if all, err := s.Configs(); err != nil || !reflect.DeepEqual(all, want) {
		t.Errorf("%+v, want %+v (%v)", all, want, err)
	}
}

func TestFree(t *testing.T) {
	s, _ := store(t)
	if n, err := s.Free(); err != nil || n < 1<<20 {
		t.Errorf("%d bytes free, %v", n, err)
	}
}
