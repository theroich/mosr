package state

import (
	"fmt"
	"os"
	"path/filepath"
)

// EnsureDir creates dir (and parents) with user-only permissions.
func EnsureDir(dir string, perm os.FileMode) error {
	return os.MkdirAll(dir, perm)
}

// EnsureHomeLayout initializes the standard directories under home.
func EnsureHomeLayout(home string) error {
	dirs := []string{
		home,
		TmpDir(home),
	}
	for _, d := range dirs {
		if err := EnsureDir(d, DirPerm); err != nil {
			return fmt.Errorf("create mosr directory %s: %w", d, err)
		}
	}
	return nil
}

// WriteFileAtomic writes data to a temporary file in the target directory, syncs, and renames it into place.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, DirPerm); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".mosr-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
