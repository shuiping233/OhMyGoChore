package logging

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const testLayout = "20060102-150405.000000000"

func TestFileWriterRotates(t *testing.T) {
	dir := t.TempDir()
	writer, err := newFileWriter(dir, testLayout, fileOptions{
		rotateSize: 64,
		maxTotal:   4 * 1024,
		compress:   true,
	})
	if err != nil {
		t.Fatalf("newFileWriter: %v", err)
	}
	for range 32 {
		if _, err := writer.Write([]byte("0123456789\n")); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.log*"))
	if err != nil {
		t.Fatal(err)
	}
	var current, compressed int
	for _, path := range files {
		switch {
		case strings.HasSuffix(path, ".log.gz"):
			compressed++
		case strings.HasSuffix(path, ".log"):
			current++
		}
	}
	if current != 1 {
		t.Fatalf("current log files = %d, want 1 (%v)", current, files)
	}
	if compressed == 0 {
		t.Fatal("no compressed log")
	}
}

func TestSinkReplacesWriterClosesOld(t *testing.T) {
	dir := t.TempDir()
	opts := fileOptions{rotateSize: 64, maxTotal: 1024 * 1024, maxRotated: 10, compress: true}
	oldWriter, err := newFileWriter(dir, testLayout, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oldWriter.Write([]byte("old log line\n")); err != nil {
		t.Fatal(err)
	}
	sink := &sink{}
	sink.setFile(oldWriter)
	newWriter, err := newFileWriter(dir, testLayout, opts)
	if err != nil {
		t.Fatal(err)
	}
	sink.setFile(newWriter)

	oldWriter.mu.Lock()
	oldClosed := oldWriter.file == nil
	oldWriter.mu.Unlock()
	if !oldClosed {
		t.Fatal("old writer was not closed")
	}

	for i := 0; i < 20; i++ {
		if _, err := newWriter.Write([]byte("new log line\n")); err != nil {
			t.Fatal(err)
		}
	}
	sink.setFile(nil)

	files, err := filepath.Glob(filepath.Join(dir, "*.log.gz"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no compressed log")
	}
}

func TestConcurrentRotation(t *testing.T) {
	dir := t.TempDir()
	writer, err := newFileWriter(dir, testLayout, fileOptions{
		rotateSize: 128,
		maxTotal:   1024 * 1024,
		maxRotated: 50,
		compress:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if _, err := writer.Write([]byte("concurrent log line\n")); err != nil {
					t.Errorf("Write: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.log.gz"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no compressed logs")
	}
}

func TestRotateWarnsWhenSourceRemovalFails(t *testing.T) {
	oldRemove := removePath
	var writer *fileWriter
	removePath = func(path string) error {
		if strings.HasSuffix(path, ".log") && (writer == nil || path != writer.path) {
			return errors.New("file is locked")
		}
		return os.Remove(path)
	}
	defer func() { removePath = oldRemove }()

	dir := t.TempDir()
	var err error
	writer, err = newFileWriter(dir, testLayout, fileOptions{
		rotateSize: 32,
		maxTotal:   1024 * 1024,
		maxRotated: 10,
		compress:   true,
		debug:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if _, err := writer.Write([]byte("line\n")); err != nil {
			t.Fatal(err)
		}
	}
	active := writer.path
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(active)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "[DEBUG][logging] log rotate ") {
		t.Fatalf("rotation debug not written: %q", text)
	}
	if !strings.Contains(text, "[WARN][logging]") || !strings.Contains(text, "remove source log") {
		t.Fatalf("removal warning not written: %q", text)
	}
}

func TestCleanupRemovesOrphanedSourceAndExcess(t *testing.T) {
	dir := t.TempDir()
	writer, err := newFileWriter(dir, "20060102-150405", fileOptions{
		maxTotal:   1024 * 1024,
		maxRotated: 3,
		compress:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	orphan := filepath.Join(dir, "20000101-000000.log")
	if err := os.WriteFile(orphan, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(orphan+".gz", []byte("compressed"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := 0; i < 5; i++ {
		name := filepath.Join(dir, fmt.Sprintf("20000102-00000%d.log.gz", i))
		if err := os.WriteFile(name, []byte("compressed"), 0o644); err != nil {
			t.Fatal(err)
		}
		mod := now.Add(-time.Duration(i) * time.Hour)
		if err := os.Chtimes(name, mod, mod); err != nil {
			t.Fatal(err)
		}
	}

	result := writer.cleanup()
	if len(result.errs) != 0 {
		t.Fatalf("cleanup errors = %v", result.errs)
	}
	if len(result.removed) == 0 {
		t.Fatal("cleanup removed nothing")
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan source still exists: %v", err)
	}
	if _, err := os.Stat(orphan + ".gz"); err != nil {
		t.Fatalf("compressed orphan missing: %v", err)
	}
	if _, err := os.Stat(writer.path); err != nil {
		t.Fatalf("current log missing: %v", err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.log.gz"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) > 3 {
		t.Fatalf("compressed files = %d, want <= 3 (%v)", len(files), files)
	}
}

func TestHandlerFormat(t *testing.T) {
	var b strings.Builder
	level := new(slog.LevelVar)
	level.Set(slog.LevelInfo)
	logger := slog.New(&handler{level: level, w: &b}).With("component", "engine")
	logger.Info("hello", "count", 3)

	out := b.String()
	if !strings.Contains(out, "[INFO][engine] hello count=3") {
		t.Fatalf("output = %q", out)
	}
	if !strings.HasPrefix(out, "[") || !strings.HasSuffix(out, "\n") {
		t.Fatalf("output = %q", out)
	}
}

func TestLayoutValidation(t *testing.T) {
	if err := validateLayout("2006-01-02_15-04-05"); err != nil {
		t.Fatalf("default layout: %v", err)
	}
	if err := validateLayout("2006/01/02"); err == nil {
		t.Fatal("path layout accepted")
	}
	if runtime.GOOS == "windows" {
		if err := validateLayout("2006:01:02"); err == nil {
			t.Fatal("colon layout accepted")
		}
	}
}

func TestTimeLayout(t *testing.T) {
	old := timeLayout.Load().(string)
	defer timeLayout.Store(old)

	setTimeLayout("2006")
	got := formatTime(time.Date(2026, 12, 5, 14, 30, 0, 0, time.Local))
	if got != "2026" {
		t.Fatalf("formatTime = %q", got)
	}
	setTimeLayout("")
	if timeLayout.Load().(string) != defaultTimeLayout {
		t.Fatalf("default layout not restored: %q", timeLayout.Load())
	}
}
