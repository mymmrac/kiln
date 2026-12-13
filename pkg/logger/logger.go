package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
)

const (
	reset  = "\033[0m"
	cyan   = "\033[36m"
	gray   = "\033[90m"
	blue   = "\033[34m"
	yellow = "\033[33m"
	red    = "\033[31m"
)

type Handler struct {
	mu     *sync.Mutex
	out    io.Writer
	level  slog.Leveler
	attrs  []slog.Attr
	groups []string
}

func NewHandler(out io.Writer, level slog.Leveler) *Handler {
	return &Handler{
		mu:    &sync.Mutex{},
		out:   out,
		level: level,
	}
}

func (h *Handler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}

func (h *Handler) Handle(_ context.Context, r slog.Record) error {
	var line strings.Builder

	levelColor := gray
	switch {
	case r.Level >= slog.LevelError:
		levelColor = red
	case r.Level >= slog.LevelWarn:
		levelColor = yellow
	case r.Level >= slog.LevelInfo:
		levelColor = blue
	}

	_, _ = fmt.Fprintf(
		&line,
		"%s[Kiln]%s %s%s%s %s",
		cyan, reset,
		levelColor, levelChar(r.Level), reset,
		r.Message,
	)

	var attrs strings.Builder

	for _, a := range h.attrs {
		appendAttr(&attrs, a, h.groups)
	}

	r.Attrs(func(a slog.Attr) bool {
		appendAttr(&attrs, a, h.groups)
		return true
	})

	line.WriteString(attrs.String())

	h.mu.Lock()
	defer h.mu.Unlock()

	_, err := fmt.Fprintln(h.out, line.String())
	return err
}

func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := *h
	clone.attrs = append(append([]slog.Attr(nil), h.attrs...), attrs...)
	return &clone
}

func (h *Handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	clone := *h
	clone.groups = append(append([]string(nil), h.groups...), name)
	return &clone
}

func levelChar(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "E"
	case level >= slog.LevelWarn:
		return "W"
	case level >= slog.LevelInfo:
		return "I"
	default:
		return "D"
	}
}

func appendAttr(
	out *strings.Builder,
	attr slog.Attr,
	groups []string,
) {
	attr.Value = attr.Value.Resolve()

	if attr.Equal(slog.Attr{}) {
		return
	}

	if attr.Value.Kind() == slog.KindGroup {
		nested := append(append([]string(nil), groups...), attr.Key)
		for _, a := range attr.Value.Group() {
			appendAttr(out, a, nested)
		}
		return
	}

	key := strings.Join(append(append([]string(nil), groups...), attr.Key), ".")

	_, _ = fmt.Fprintf(
		out,
		" %s%s%s=%v",
		gray, key, reset,
		attr.Value.Any(),
	)
}
