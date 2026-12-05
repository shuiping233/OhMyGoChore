package config

import (
	"io/fs"
	"os"
	"path/filepath"
)

// Backend reads, stats and atomically writes config files.
type Backend interface {
	ReadFile(name string) ([]byte, error)
	Stat(name string) (fs.FileInfo, error)
	WriteFileAtomic(name string, data []byte, perm fs.FileMode) error
}

type osBackend struct{}

func (osBackend) ReadFile(name string) ([]byte, error) {
	return os.ReadFile(name)
}

func (osBackend) Stat(name string) (fs.FileInfo, error) {
	return os.Stat(name)
}

func (osBackend) WriteFileAtomic(name string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if perm != 0 {
		if err := tmp.Chmod(perm); err != nil {
			tmp.Close()
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, name)
}
