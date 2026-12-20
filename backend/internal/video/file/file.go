// Package file keeps videos in a folder, each with a JSON file that says
// what it is, and the settings of the devices in one more.
package file

import (
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"
	"uuid"

	"messwerk/internal/kernel"
	"messwerk/internal/platform/files"
	"messwerk/internal/video"
)

const ending = ".mp4"

// Store implements video.Store. The service is the only one that writes
// into the folder, so a mutex is enough.
type Store struct {
	dir     files.Folder
	configs string
	mu      sync.Mutex
}

var _ video.Store = (*Store)(nil)

// NewStore returns a store with the videos in dir, which it makes, and the
// settings in the file configs.
func NewStore(dir, configs string) (*Store, error) {
	return &Store{dir: files.Folder(dir), configs: configs}, os.MkdirAll(dir, 0o750)
}

func (s *Store) read(id uuid.UUID) (d video.Data, err error) {
	ok, err := s.dir.Read(id, &d)
	if err == nil && !ok {
		err = kernel.Fail(kernel.NotFound, "there is no such video")
	}
	return d, err
}

// Insert implements video.Store.
func (s *Store) Insert(r *video.Recording) error {
	d := r.Data()
	return s.dir.Write(d.ID, d)
}

// Get implements video.Store.
func (s *Store) Get(id uuid.UUID) (*video.Recording, error) {
	d, err := s.read(id)
	if err != nil {
		return nil, err
	}
	return video.Restore(d), nil
}

// same refuses a recording that was changed since it was read (s.mu held).
func (s *Store) same(d video.Data) error {
	stored, err := s.read(d.ID)
	if err == nil && stored.Version != d.Version {
		err = kernel.Fail(kernel.Conflict, "the recording was changed in the meantime; reload it")
	}
	return err
}

// Save implements video.Store.
func (s *Store) Save(r *video.Recording) (*video.Recording, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := r.Data()
	if err := s.same(d); err != nil {
		return nil, err
	}
	d.Version++
	if err := s.dir.Write(d.ID, d); err != nil {
		return nil, err
	}
	return video.Restore(d), nil
}

// Delete implements video.Store.
func (s *Store) Delete(r *video.Recording) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := r.Data()
	if err := s.same(d); err != nil {
		return err
	}
	return s.dir.Remove(d.ID, ending)
}

// List implements video.Store.
func (s *Store) List(before uuid.UUID, limit int) ([]video.Summary, error) {
	ids, err := s.dir.IDs(before)
	if err != nil {
		return nil, err
	}
	list := make([]video.Summary, 0, min(limit, len(ids)))
	for _, id := range ids[:min(limit, len(ids))] {
		d, err := s.read(id)
		if kernel.Is(err, kernel.NotFound) {
			continue // deleted just now
		}
		if err != nil {
			return nil, err
		}
		list = append(list, video.Summary{Data: d, Size: s.Size(id)})
	}
	return list, nil
}

// File implements video.Store.
func (s *Store) File(id uuid.UUID) string { return s.dir.Path(id, ending) }

// Size implements video.Store.
func (s *Store) Size(id uuid.UUID) int64 {
	if i, err := os.Stat(s.File(id)); err == nil {
		return i.Size()
	}
	return 0
}

// Unfinished implements video.Store.
func (s *Store) Unfinished() ([]video.Unfinished, error) {
	ids, err := s.dir.IDs(uuid.Nil())
	if err != nil {
		return nil, err
	}
	var list []video.Unfinished
	for _, id := range ids {
		d, err := s.read(id)
		if err != nil {
			return nil, err
		}
		if d.State != video.Running {
			continue
		}
		u := video.Unfinished{Recording: video.Restore(d), Last: d.StartedAt}
		i, err := os.Stat(s.File(id))
		switch {
		case err == nil:
			u.Last = i.ModTime().UTC().Truncate(time.Microsecond)
		case !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
		list = append(list, u)
	}
	return list, nil
}

// Free implements video.Store.
func (s *Store) Free() (int64, error) { return free(string(s.dir)) }

// Configs implements video.Store.
func (s *Store) Configs() (all map[string]video.Config, err error) {
	_, err = files.Read(s.configs, &all)
	return all, err
}

// SaveConfigs implements video.Store.
func (s *Store) SaveConfigs(all map[string]video.Config) error { return files.Write(s.configs, all) }
