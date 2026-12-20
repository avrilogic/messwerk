package file_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"messwerk/internal/scope"
	"messwerk/internal/scope/file"
)

func TestZeros(t *testing.T) {
	s := file.Store(filepath.Join(t.TempDir(), "scope.json"))
	if z, err := s.Zeros(); err != nil || !reflect.DeepEqual(z, scope.Zeros{}) {
		t.Errorf("at first: %v %v", z, err)
	}
	want := scope.Zeros{1: {1: -1.5, 10: 2}}
	if err := s.SaveZeros(want); err != nil {
		t.Fatal(err)
	}
	if z, err := s.Zeros(); err != nil || !reflect.DeepEqual(z, want) {
		t.Errorf("%v, want %v (%v)", z, want, err)
	}
}
