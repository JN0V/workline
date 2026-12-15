package jsonfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Given a JSON file, When it is read, Then its value is decoded; a file
// missing is an error that says so.
func TestRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.json")
	if err := os.WriteFile(p, []byte(`{"n": 2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var v struct{ N int }
	if err := Read(p, &v); err != nil || v.N != 2 {
		t.Fatalf("Read = %v, %+v", err, v)
	}
	if err := Read(p+".gone", &v); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a missing file: %v", err)
	}
}
