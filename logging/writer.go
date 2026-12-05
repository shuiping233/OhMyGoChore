package logging

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultFileNameLayout = "2006-01-02_15-04-05"
	defaultRotateSize     = 5 * 1024 * 1024
	defaultMaxTotal       = 50 * 1024 * 1024
	defaultMaxRotated     = 10
)

var removePath = os.Remove

type fileOptions struct {
	rotateSize int64
	maxTotal   int64
	maxRotated int
	compress   bool
	debug      bool
}

type fileWriter struct {
	mu     sync.Mutex
	dir    string
	layout string
	opts   fileOptions
	file   *os.File
	path   string
	size   int64
}

type cleanupResult struct {
	removed []string
	errs    []error
}

type rotatedGroup struct {
	base    string
	log     string
	logSize int64
	gz      string
	gzSize  int64
	mod     time.Time
}

func (g *rotatedGroup) paths() []string {
	paths := make([]string, 0, 2)
	if g.log != "" {
		paths = append(paths, g.log)
	}
	if g.gz != "" {
		paths = append(paths, g.gz)
	}
	return paths
}

func (g *rotatedGroup) size() int64 {
	return g.logSize + g.gzSize
}

func newFileWriter(dir, layout string, opts fileOptions) (*fileWriter, error) {
	if layout == "" {
		layout = defaultFileNameLayout
	}
	if err := validateLayout(layout); err != nil {
		return nil, err
	}
	if opts.rotateSize <= 0 {
		opts.rotateSize = defaultRotateSize
	}
	if opts.maxTotal <= 0 {
		opts.maxTotal = defaultMaxTotal
	}
	if opts.maxRotated <= 0 {
		opts.maxRotated = defaultMaxRotated
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	w := &fileWriter{dir: dir, layout: layout, opts: opts}
	if err := w.openLocked(); err != nil {
		return nil, err
	}
	return w, nil
}

func validateLayout(layout string) error {
	sample := time.Date(2006, 1, 2, 15, 4, 5, 0, time.Local).Format(layout)
	switch {
	case sample == "":
		return errors.New("logging: empty file name layout")
	case sample == "." || sample == "..":
		return fmt.Errorf("logging: file name layout %q produces %q", layout, sample)
	case sample != filepath.Base(sample), strings.ContainsAny(sample, `/\`):
		return fmt.Errorf("logging: file name layout %q produces %q, which is not a file name", layout, sample)
	case runtime.GOOS == "windows" && strings.ContainsAny(sample, `<>:"|?*`):
		return fmt.Errorf("logging: file name layout %q produces %q, which is not a valid Windows file name", layout, sample)
	case runtime.GOOS == "windows" && strings.TrimRight(sample, " .") != sample:
		return fmt.Errorf("logging: file name layout %q produces %q, which ends with a space or dot", layout, sample)
	}
	return nil
}

func (w *fileWriter) openLocked() error {
	base := time.Now().Format(w.layout)
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s_%d", base, i)
		}
		path := filepath.Join(w.dir, name+".log")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			w.file = file
			w.path = path
			w.size = 0
			return nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
}

func (w *fileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		if err := w.openLocked(); err != nil {
			return 0, err
		}
	}
	if w.opts.rotateSize > 0 && w.size+int64(len(p)) > w.opts.rotateSize {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *fileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *fileWriter) rotateLocked() error {
	if w.file != nil {
		if err := w.file.Close(); err != nil {
			w.warnf("close current log failed file=%s err=%v", filepath.Base(w.path), err)
		}
		w.file = nil
	}
	rotated := w.path
	w.path = ""
	w.size = 0
	if err := w.openLocked(); err != nil {
		w.warnf("open new log failed err=%v", err)
		return err
	}
	if rotated != "" {
		if w.opts.compress {
			if err := compressFile(rotated); err != nil {
				w.warnf("compress rotated log failed file=%s err=%v", filepath.Base(rotated), err)
			}
		}
		w.debugf("log rotate %s", filepath.Base(rotated))
	}
	result := w.cleanupLocked()
	for _, err := range result.errs {
		w.warnf("log cleanup failed err=%v", err)
	}
	return nil
}

func (w *fileWriter) cleanup() cleanupResult {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.cleanupLocked()
}

func (w *fileWriter) cleanupLocked() cleanupResult {
	result := cleanupResult{}
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		result.errs = append(result.errs, err)
		return result
	}
	groups := map[string]*rotatedGroup{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		var base string
		switch {
		case strings.HasSuffix(name, ".log.gz"):
			base = strings.TrimSuffix(name, ".log.gz")
		case strings.HasSuffix(name, ".log"):
			base = strings.TrimSuffix(name, ".log")
		default:
			continue
		}
		if !matchesLayout(w.layout, base) {
			continue
		}
		path := filepath.Join(w.dir, name)
		if path == w.path {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			result.errs = append(result.errs, err)
			continue
		}
		group := groups[base]
		if group == nil {
			group = &rotatedGroup{base: base}
			groups[base] = group
		}
		group.mod = info.ModTime()
		if strings.HasSuffix(name, ".log.gz") {
			group.gz, group.gzSize = path, info.Size()
		} else {
			group.log, group.logSize = path, info.Size()
		}
	}

	for _, group := range groups {
		if group.log == "" || group.gz == "" {
			continue
		}
		if err := removePath(group.log); err != nil {
			result.errs = append(result.errs, fmt.Errorf("remove compressed source %s: %w", filepath.Base(group.log), err))
			continue
		}
		result.removed = append(result.removed, filepath.Base(group.log))
		group.log, group.logSize = "", 0
	}

	rotated := make([]*rotatedGroup, 0, len(groups))
	var total int64
	for _, group := range groups {
		if len(group.paths()) == 0 {
			continue
		}
		rotated = append(rotated, group)
		total += group.size()
	}
	sort.Slice(rotated, func(i, j int) bool { return rotated[i].mod.Before(rotated[j].mod) })
	for len(rotated) > 0 && (total > w.opts.maxTotal || len(rotated) > w.opts.maxRotated) {
		group := rotated[0]
		rotated = rotated[1:]
		for _, path := range group.paths() {
			size := fileSize(path)
			if err := removePath(path); err != nil {
				result.errs = append(result.errs, fmt.Errorf("remove rotated log %s: %w", filepath.Base(path), err))
				continue
			}
			result.removed = append(result.removed, filepath.Base(path))
			total -= size
		}
	}
	return result
}

func matchesLayout(layout, base string) bool {
	if _, err := time.ParseInLocation(layout, base, time.Local); err == nil {
		return true
	}
	if i := strings.LastIndex(base, "_"); i > 0 {
		if _, err := time.ParseInLocation(layout, base[:i], time.Local); err == nil {
			return true
		}
	}
	return false
}

func (w *fileWriter) debugf(format string, args ...any) {
	if !w.opts.debug {
		return
	}
	w.writeDiagnostic(slog.LevelDebug, fmt.Sprintf(format, args...))
}

func (w *fileWriter) warnf(format string, args ...any) {
	w.writeDiagnostic(slog.LevelWarn, fmt.Sprintf(format, args...))
}

func (w *fileWriter) writeDiagnostic(level slog.Level, message string) {
	line := fmt.Sprintf("[%s][%s][logging] %s\n", formatTime(time.Now()), levelName(level), message)
	_, _ = os.Stderr.WriteString(line)
	if w.file != nil {
		n, _ := w.file.WriteString(line)
		w.size += int64(n)
	}
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func compressFile(path string) error {
	in, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open source log: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".log-gzip-*")
	if err != nil {
		_ = in.Close()
		return fmt.Errorf("create gzip: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = removePath(tmpName)
		}
	}()
	writer := gzip.NewWriter(tmp)
	if _, err := io.Copy(writer, in); err != nil {
		_ = in.Close()
		writer.Close()
		tmp.Close()
		return fmt.Errorf("gzip source log: %w", err)
	}
	if err := in.Close(); err != nil {
		writer.Close()
		tmp.Close()
		return fmt.Errorf("close source log: %w", err)
	}
	if err := writer.Close(); err != nil {
		tmp.Close()
		return fmt.Errorf("finish gzip: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close gzip: %w", err)
	}
	if err := os.Rename(tmpName, path+".gz"); err != nil {
		return fmt.Errorf("rename gzip: %w", err)
	}
	cleanup = false
	if err := removePath(path); err != nil {
		return fmt.Errorf("remove source log: %w", err)
	}
	return nil
}
