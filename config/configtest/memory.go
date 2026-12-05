// Package configtest provides an in-memory config backend for tests.
package configtest

import (
	"io/fs"
	"path/filepath"
	"sync"
	"time"
)

type entry struct {
	data []byte
	mod  time.Time
}

// Memory is an in-memory config backend.
type Memory struct {
	mu    sync.RWMutex
	files map[string]entry
}

// New returns an empty memory backend.
func New() *Memory {
	return &Memory{files: map[string]entry{}}
}

// Seed sets a file without going through WriteFileAtomic.
func (m *Memory) Seed(name string, data []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = entry{data: append([]byte(nil), data...), mod: time.Now()}
}

// Files returns a copy of all files.
func (m *Memory) Files() map[string][]byte {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string][]byte, len(m.files))
	for name, entry := range m.files {
		out[name] = append([]byte(nil), entry.data...)
	}
	return out
}

// ReadFile returns a copy of one file.
func (m *Memory) ReadFile(name string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	entry, ok := m.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return append([]byte(nil), entry.data...), nil
}

// Stat reports one file.
func (m *Memory) Stat(name string) (fs.FileInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	entry, ok := m.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return fileInfo{name: filepath.Base(name), size: int64(len(entry.data)), mod: entry.mod}, nil
}

// WriteFileAtomic replaces one file.
func (m *Memory) WriteFileAtomic(name string, data []byte, perm fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = entry{data: append([]byte(nil), data...), mod: time.Now()}
	return nil
}

type fileInfo struct {
	name string
	size int64
	mod  time.Time
}

func (f fileInfo) Name() string       { return f.name }
func (f fileInfo) Size() int64        { return f.size }
func (f fileInfo) Mode() fs.FileMode  { return 0o600 }
func (f fileInfo) ModTime() time.Time { return f.mod }
func (f fileInfo) IsDir() bool        { return false }
func (f fileInfo) Sys() any           { return nil }
