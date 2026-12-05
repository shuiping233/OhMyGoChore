package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

type handler struct {
	level *slog.LevelVar
	w     io.Writer
	attrs []slog.Attr
}

func (h *handler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}

func (h *handler) Handle(_ context.Context, record slog.Record) error {
	component := "app"
	attrs := make([]slog.Attr, 0, len(h.attrs)+record.NumAttrs())
	attrs = append(attrs, h.attrs...)
	record.Attrs(func(attr slog.Attr) bool {
		attrs = append(attrs, attr)
		return true
	})

	var b strings.Builder
	b.WriteByte('[')
	b.WriteString(formatTime(record.Time))
	b.WriteString("][")
	b.WriteString(levelName(record.Level))
	b.WriteString("][")
	for i := range attrs {
		if attrs[i].Key == "component" {
			component = attrs[i].Value.String()
			attrs = append(attrs[:i], attrs[i+1:]...)
			break
		}
	}
	b.WriteString(component)
	b.WriteString("] ")
	b.WriteString(strings.TrimRight(record.Message, "\n"))
	for _, attr := range attrs {
		b.WriteByte(' ')
		b.WriteString(attr.Key)
		b.WriteByte('=')
		b.WriteString(formatValue(attr.Value))
	}
	b.WriteByte('\n')

	_, err := io.WriteString(h.w, b.String())
	return err
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *h
	next.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	return &next
}

func (h *handler) WithGroup(string) slog.Handler {
	return h
}

func formatValue(value slog.Value) string {
	value = value.Resolve()
	switch value.Kind() {
	case slog.KindString:
		text := value.String()
		if strings.ContainsAny(text, " \t\n\"") {
			return fmt.Sprintf("%q", text)
		}
		return text
	default:
		return fmt.Sprint(value.Any())
	}
}
