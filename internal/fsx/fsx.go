// Package fsx holds the few file operations that must be safe while Claude is running.
package fsx

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
)

var bom = []byte{0xEF, 0xBB, 0xBF}

// Read reads a file that another program may be replacing at the same time.
func Read(path string) ([]byte, error) {
	f, err := openShared(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	return bytes.TrimPrefix(b, bom), err
}

// WriteAtomic never leaves a half-written file behind.
func WriteAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// Copy duplicates one file.
func Copy(src, dst string) error {
	b, err := Read(src)
	if err != nil {
		return err
	}
	return WriteAtomic(dst, b)
}

// Exists reports whether the path is there, whatever it is.
func Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
