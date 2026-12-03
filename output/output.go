package output

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/doron-cohen/klee"
	"github.com/doron-cohen/klee/internal/color"
)

// SGR foreground codes. Grey is bright black (90), not the dim attribute (2):
// it reads as secondary text on terminals that ignore dim.
const (
	sgrGreen  = "32"
	sgrYellow = "33"
	sgrRed    = "31"
	sgrGrey   = "90"
)

// Output writes styled messages to a writer (typically stderr).
type Output struct {
	w     io.Writer
	color bool
	json  bool
	quiet bool
}

// New creates an Output with explicit writer and flags. Colour follows
// klee.ColorEnabled for w, with flags.NoColor standing for --no-color.
func New(w io.Writer, flags klee.RunFlags) *Output {
	return &Output{
		w:     w,
		color: color.Enabled(flags.NoColor, w),
		json:  flags.JSON,
		quiet: flags.Quiet,
	}
}

// FromCtx derives an Output from RunFlags already in ctx, writing to
// os.Stderr. Colour follows klee.ColorEnabled(ctx, os.Stderr). Zero cost — no
// setup step required.
func FromCtx(ctx context.Context) *Output {
	flags := klee.GetRunFlags(ctx)
	return &Output{
		w:     os.Stderr,
		color: klee.ColorEnabled(ctx, os.Stderr),
		json:  flags.JSON,
		quiet: flags.Quiet,
	}
}

// Success prints a success message. Suppressed in --json mode.
func (o *Output) Success(format string, args ...any) {
	if o.json {
		return
	}
	o.print(sgrGreen, format, args...)
}

// Warn prints a warning message. Suppressed in --quiet and --json modes.
func (o *Output) Warn(format string, args ...any) {
	if o.quiet || o.json {
		return
	}
	o.print(sgrYellow, format, args...)
}

// Error prints an error message. Suppressed in --json mode only.
func (o *Output) Error(format string, args ...any) {
	if o.json {
		return
	}
	o.print(sgrRed, format, args...)
}

// Hint prints a hint message. Suppressed in --quiet and --json modes.
func (o *Output) Hint(format string, args ...any) {
	if o.quiet || o.json {
		return
	}
	o.print(sgrGrey, format, args...)
}

func (o *Output) print(sgr, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !o.color {
		_, _ = fmt.Fprintln(o.w, msg)
		return
	}
	_, _ = fmt.Fprintln(o.w, paint(sgr, msg))
}

// paint wraps each line on its own, so a reset never has to cross a newline.
func paint(sgr, msg string) string {
	lines := strings.Split(msg, "\n")
	for i, l := range lines {
		lines[i] = "\x1b[" + sgr + "m" + l + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}
