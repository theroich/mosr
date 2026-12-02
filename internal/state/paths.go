// Package state manages MOSR local configuration and temporary directories.
package state

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	// SchemaVersion is the current on-disk state schema version.
	SchemaVersion = 1
	// DirPerm restricts MOSR directories to the current user.
	DirPerm = 0o700
	// FilePerm restricts MOSR state files to the current user.
	FilePerm = 0o600
)

// HomeDir resolves the MOSR state directory from MOSR_HOME or os.UserConfigDir().
func HomeDir() (string, error) {
	if env := strings.TrimSpace(os.Getenv("MOSR_HOME")); env != "" {
		return RealPath(ExpandHome(env))
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfgDir, "mosr"), nil
}

// ExpandHome expands a leading ~ or ~/ using the current user's home directory.
func ExpandHome(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "~" {
		if h, err := os.UserHomeDir(); err == nil {
			return h
		}
		return trimmed
	}
	if strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, "~\\") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, trimmed[2:])
		}
	}
	return trimmed
}

// ConfigPath returns the path to config.json inside home.
func ConfigPath(home string) string {
	return filepath.Join(home, "config.json")
}

// TmpDir returns the directory holding temporary staging clones.
func TmpDir(home string) string {
	return filepath.Join(home, "tmp")
}

// RealPath returns an absolute path with existing symlinks resolved.
// If the leaf path does not yet exist, it resolves the deepest existing ancestor.
func RealPath(p string) (string, error) {
	abs, err := filepath.Abs(ExpandHome(p))
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	var tail []string
	cur := abs
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Join(parts...), nil
		}
	}
}
