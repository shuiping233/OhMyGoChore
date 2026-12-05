package logging

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shuiping233/ohmygochore/crash"
)

const defaultTimeLayout = "2006-01-02 15:04:05 -07:00"

type Options struct {
	Level           string
	SaveLogFile     bool
	LogDir          string
	RotateSizeMB    int
	MaxTotalSizeMB  int
	MaxRotatedFiles int
	Compress        bool

	// FileNameLayout is the Go time layout of each log file's name.
	// Empty means 2006-01-02_15-04-05.
	FileNameLayout string
	// TimeLayout is the Go time layout of the timestamp in each log line.
	// Empty means 2006-01-02 15:04:05 -07:00.
	TimeLayout string
}

type sink struct {
	mu   sync.Mutex
	file *fileWriter
}

func (s *sink) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, _ = os.Stderr.Write(p)
	if s.file != nil {
		_, _ = s.file.Write(p)
	}
	return len(p), nil
}

func (s *sink) setFile(file *fileWriter) {
	s.mu.Lock()
	old := s.file
	s.file = file
	s.mu.Unlock()
	if old != nil && old != file {
		_ = old.Close()
	}
}

var (
	rootLevel  = new(slog.LevelVar)
	rootSink   = &sink{}
	rootLogger *slog.Logger
	rootMu     sync.Mutex
	rootDir    string

	timeLayout atomic.Value
)

func init() {
	rootLevel.Set(slog.LevelInfo)
	rootLogger = slog.New(&handler{level: rootLevel, w: rootSink})
	timeLayout.Store(defaultTimeLayout)
}

func SetLevel(level string) {
	rootLevel.Set(parseLevel(level))
}

func SetLogDir(dir string) {
	rootMu.Lock()
	rootDir = dir
	rootMu.Unlock()
}

func Apply(opts Options) {
	SetLevel(opts.Level)
	setTimeLayout(opts.TimeLayout)

	rootMu.Lock()
	dir := opts.LogDir
	if dir == "" {
		dir = rootDir
	}
	rootMu.Unlock()

	if !opts.SaveLogFile || dir == "" {
		rootSink.setFile(nil)
		return
	}

	layout := opts.FileNameLayout
	if layout == "" {
		layout = defaultFileNameLayout
	}

	writer, err := newFileWriter(dir, layout, fileOptions{
		rotateSize: int64(opts.RotateSizeMB) * 1024 * 1024,
		maxTotal:   int64(opts.MaxTotalSizeMB) * 1024 * 1024,
		maxRotated: opts.MaxRotatedFiles,
		compress:   opts.Compress,
		debug:      parseLevel(opts.Level) <= slog.LevelDebug,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "logging: open file writer: %v\n", err)
		rootSink.setFile(nil)
		return
	}
	rootSink.setFile(writer)
}

func Close() {
	rootSink.setFile(nil)
}

func Cleanup() {
	rootSink.mu.Lock()
	writer := rootSink.file
	rootSink.mu.Unlock()
	if writer == nil {
		return
	}
	crash.Go("logging.cleanup", func() {
		result := writer.cleanup()
		for _, err := range result.errs {
			WarnFln("log cleanup failed err=%v", err)
		}
		if len(result.removed) > 0 {
			InfoFln("log cleanup removed=%d files=%v", len(result.removed), result.removed)
		}
	})
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func levelName(level slog.Level) string {
	switch {
	case level < slog.LevelInfo:
		return "DEBUG"
	case level < slog.LevelWarn:
		return "INFO"
	case level < slog.LevelError:
		return "WARN"
	default:
		return "ERROR"
	}
}

func setTimeLayout(layout string) {
	if layout == "" {
		layout = defaultTimeLayout
	}
	timeLayout.Store(layout)
}

func formatTime(t time.Time) string {
	return t.Format(timeLayout.Load().(string))
}
