// Package file keeps the password and the sessions in one JSON file.
package file

import (
	"messwerk/internal/access"
	"messwerk/internal/platform/files"
)

// Store implements access.Store; it is the path of the file.
type Store string

var _ access.Store = Store("")

// Load implements access.Store.
func (s Store) Load() (st access.State, err error) {
	_, err = files.Read(string(s), &st)
	return st, err
}

// Save implements access.Store.
func (s Store) Save(st access.State) error { return files.Write(string(s), st) }
