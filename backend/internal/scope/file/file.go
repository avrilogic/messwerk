// Package file keeps the oscilloscope's offsets in one JSON file.
package file

import (
	"messwerk/internal/platform/files"
	"messwerk/internal/scope"
)

// Store implements scope.Store; it is the path of the file.
type Store string

var _ scope.Store = Store("")

type content struct{ Zeros scope.Zeros }

// Zeros implements scope.Store.
func (s Store) Zeros() (scope.Zeros, error) {
	var c content
	_, err := files.Read(string(s), &c)
	return c.Zeros, err
}

// SaveZeros implements scope.Store.
func (s Store) SaveZeros(z scope.Zeros) error { return files.Write(string(s), content{z}) }
