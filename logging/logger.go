package logging

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// Logger writes with a component name and optional attributes.
type Logger struct {
	component string
	attrs     []any
}

// Component returns a logger tagged with name.
func Component(name string) *Logger {
	return &Logger{component: name}
}

// With returns a logger with additional key/value attributes.
func (l *Logger) With(args ...any) *Logger {
	next := &Logger{component: l.component}
	next.attrs = append(append([]any{}, l.attrs...), args...)
	return next
}

func (l *Logger) log(level slog.Level, message string) {
	ctx := context.Background()
	if !rootLogger.Enabled(ctx, level) {
		return
	}
	args := make([]any, 0, len(l.attrs)+2)
	args = append(args, "component", l.component)
	args = append(args, l.attrs...)
	rootLogger.Log(ctx, level, message, args...)
}

func (l *Logger) Debug(args ...any)   { l.log(slog.LevelDebug, fmt.Sprint(args...)) }
func (l *Logger) Debugln(args ...any) { l.log(slog.LevelDebug, trimNewline(fmt.Sprintln(args...))) }
func (l *Logger) Debugf(format string, args ...any) {
	l.log(slog.LevelDebug, fmt.Sprintf(format, args...))
}
func (l *Logger) DebugFln(format string, args ...any) {
	l.log(slog.LevelDebug, trimNewline(fmt.Sprintf(format, args...))+"\n")
}

func (l *Logger) Info(args ...any)   { l.log(slog.LevelInfo, fmt.Sprint(args...)) }
func (l *Logger) Infoln(args ...any) { l.log(slog.LevelInfo, trimNewline(fmt.Sprintln(args...))) }
func (l *Logger) Infof(format string, args ...any) {
	l.log(slog.LevelInfo, fmt.Sprintf(format, args...))
}
func (l *Logger) InfoFln(format string, args ...any) {
	l.log(slog.LevelInfo, trimNewline(fmt.Sprintf(format, args...))+"\n")
}

func (l *Logger) Warn(args ...any)   { l.log(slog.LevelWarn, fmt.Sprint(args...)) }
func (l *Logger) Warnln(args ...any) { l.log(slog.LevelWarn, trimNewline(fmt.Sprintln(args...))) }
func (l *Logger) Warnf(format string, args ...any) {
	l.log(slog.LevelWarn, fmt.Sprintf(format, args...))
}
func (l *Logger) WarnFln(format string, args ...any) {
	l.log(slog.LevelWarn, trimNewline(fmt.Sprintf(format, args...))+"\n")
}

func (l *Logger) Error(args ...any)   { l.log(slog.LevelError, fmt.Sprint(args...)) }
func (l *Logger) Errorln(args ...any) { l.log(slog.LevelError, trimNewline(fmt.Sprintln(args...))) }
func (l *Logger) Errorf(format string, args ...any) {
	l.log(slog.LevelError, fmt.Sprintf(format, args...))
}
func (l *Logger) ErrorFln(format string, args ...any) {
	l.log(slog.LevelError, trimNewline(fmt.Sprintf(format, args...))+"\n")
}

var App = Component("app")

func Debug(args ...any)   { App.Debug(args...) }
func Debugln(args ...any) { App.Debugln(args...) }
func Debugf(format string, args ...any) {
	App.Debugf(format, args...)
}
func DebugFln(format string, args ...any) {
	App.DebugFln(format, args...)
}

func Info(args ...any)   { App.Info(args...) }
func Infoln(args ...any) { App.Infoln(args...) }
func Infof(format string, args ...any) {
	App.Infof(format, args...)
}
func InfoFln(format string, args ...any) {
	App.InfoFln(format, args...)
}

func Warn(args ...any)   { App.Warn(args...) }
func Warnln(args ...any) { App.Warnln(args...) }
func Warnf(format string, args ...any) {
	App.Warnf(format, args...)
}
func WarnFln(format string, args ...any) {
	App.WarnFln(format, args...)
}

func Error(args ...any)   { App.Error(args...) }
func Errorln(args ...any) { App.Errorln(args...) }
func Errorf(format string, args ...any) {
	App.Errorf(format, args...)
}
func ErrorFln(format string, args ...any) {
	App.ErrorFln(format, args...)
}

func trimNewline(s string) string {
	return strings.TrimRight(s, "\n")
}
