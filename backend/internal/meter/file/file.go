// Package file keeps the multimeter's recordings in a folder: what a
// recording is as JSON, and its points beside it as CSV, one line each.
package file

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"messwerk/internal/kernel"
	"messwerk/internal/meter"
	"messwerk/internal/platform/files"
)

const (
	points   = ".csv"
	overload = "OL"
)

// Settings implements meter.Settings; it is the path of the file.
type Settings string

var _ meter.Settings = Settings("")

// content is the file: the interval in seconds, so that a person can read it.
type content struct{ IntervalSeconds int }

// Interval implements meter.Settings.
func (s Settings) Interval() (time.Duration, error) {
	var c content
	_, err := files.Read(string(s), &c)
	return time.Duration(c.IntervalSeconds) * time.Second, err
}

// SaveInterval implements meter.Settings.
func (s Settings) SaveInterval(d time.Duration) error {
	return files.Write(string(s), content{int(d / time.Second)})
}

// Store implements meter.Store. The service is the only one that writes into
// the folder, so a mutex is enough.
type Store struct {
	dir files.Folder
	mu  sync.Mutex
}

var _ meter.Store = (*Store)(nil)

// NewStore returns a store on the folder; it need not exist yet.
func NewStore(dir string) *Store { return &Store{dir: files.Folder(dir)} }

func (s *Store) read(id uuid.UUID) (d meter.Data, err error) {
	ok, err := s.dir.Read(id, &d)
	if err == nil && !ok {
		err = kernel.Fail(kernel.NotFound, "there is no such recording")
	}
	return d, err
}

// Insert implements meter.Store.
func (s *Store) Insert(r *meter.Recording) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	running, err := s.unfinished()
	if err != nil {
		return err
	}
	if len(running) > 0 {
		return kernel.Fail(kernel.Precondition, "a recording is running already")
	}
	d := r.Data()
	if err := s.dir.Write(d.ID, d); err != nil {
		return err
	}
	return os.WriteFile(s.dir.Path(d.ID, points), nil, 0o640)
}

// Get implements meter.Store.
func (s *Store) Get(id uuid.UUID) (*meter.Recording, error) {
	d, err := s.read(id)
	if err != nil {
		return nil, err
	}
	return meter.Restore(d), nil
}

// same refuses a recording that was changed since it was read (s.mu held).
func (s *Store) same(d meter.Data) error {
	stored, err := s.read(d.ID)
	if err == nil && stored.Version != d.Version {
		err = kernel.Fail(kernel.Conflict, "the recording was changed in the meantime; reload it")
	}
	return err
}

// Save implements meter.Store.
func (s *Store) Save(r *meter.Recording) (*meter.Recording, error) {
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
	return meter.Restore(d), nil
}

// Delete implements meter.Store.
func (s *Store) Delete(r *meter.Recording) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := r.Data()
	if err := s.same(d); err != nil {
		return err
	}
	return s.dir.Remove(d.ID, points)
}

// List implements meter.Store.
func (s *Store) List(before uuid.UUID, limit int) ([]meter.Summary, error) {
	ids, err := s.dir.IDs(before)
	if err != nil {
		return nil, err
	}
	list := make([]meter.Summary, 0, min(limit, len(ids)))
	for _, id := range ids[:min(limit, len(ids))] {
		d, err := s.read(id)
		if kernel.Is(err, kernel.NotFound) {
			continue // deleted just now
		}
		if err != nil {
			return nil, err
		}
		b, err := os.ReadFile(s.dir.Path(id, points))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		list = append(list, meter.Summary{Data: d, Points: int64(bytes.Count(b, []byte("\n")))})
	}
	return list, nil
}

// Points implements meter.Store. A last line that a crash cut off is left
// out.
func (s *Store) Points(id uuid.UUID) ([]meter.Point, error) {
	f, err := os.Open(s.dir.Path(id, points))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var list []meter.Point
	for r := bufio.NewReader(f); ; {
		line, err := r.ReadString('\n')
		if errors.Is(err, io.EOF) {
			return list, nil
		}
		if err != nil {
			return nil, err
		}
		if p, ok := parse(strings.TrimSpace(line)); ok {
			list = append(list, p)
		}
	}
}

func line(p meter.Point) string {
	v := overload
	if !p.Overload {
		v = strconv.FormatFloat(p.Value, 'g', -1, 64)
	}
	return p.At.UTC().Format(time.RFC3339Nano) + "," + v + "\n"
}

func parse(s string) (p meter.Point, ok bool) {
	at, value, _ := strings.Cut(s, ",")
	var err error
	if p.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
		return p, false
	}
	if value == overload {
		p.Overload = true
		return p, true
	}
	p.Value, err = strconv.ParseFloat(value, 64)
	return p, err == nil
}

// Append implements meter.Store.
func (s *Store) Append(id uuid.UUID, p meter.Point) error {
	f, err := os.OpenFile(s.dir.Path(id, points), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line(p))
	return errors.Join(err, f.Close())
}

// Unfinished implements meter.Store.
func (s *Store) Unfinished() ([]meter.Unfinished, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unfinished()
}

func (s *Store) unfinished() ([]meter.Unfinished, error) {
	ids, err := s.dir.IDs(uuid.Nil())
	if err != nil {
		return nil, err
	}
	var list []meter.Unfinished
	for _, id := range ids {
		d, err := s.read(id)
		if err != nil {
			return nil, err
		}
		if d.State != meter.Running {
			continue
		}
		u := meter.Unfinished{Recording: meter.Restore(d), Last: d.StartedAt}
		p, err := s.Points(id)
		if err != nil {
			return nil, err
		}
		if len(p) > 0 {
			u.Last = p[len(p)-1].At
		}
		list = append(list, u)
	}
	return list, nil
}
