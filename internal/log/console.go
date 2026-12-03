package log

import (
	"io"
	"log/slog"

	"github.com/doron-cohen/klee/internal/color"
	"github.com/lmittmann/tint"
)

// NewConsoleHandler returns a slog.Handler for the console sink.
// format: "pretty" or "json". Colour follows klee.ColorEnabled, with noColor
// standing for --no-color.
func NewConsoleHandler(w io.Writer, level slog.Level, format string, noColor bool) slog.Handler {
	switch format {
	case "json":
		return slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	default: // "pretty"
		return tint.NewHandler(w, &tint.Options{
			Level:   level,
			NoColor: !color.Enabled(noColor, w),
		})
	}
}
