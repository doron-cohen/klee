package klee

import (
	"context"
	"io"
	"os"
)

// ColorEnabled reports whether output written to w should carry colour. klee's
// output package decides with it; call it from your own rendering to make the
// same decision. The first rule that applies wins:
//
//	--no-color                    off
//	NO_COLOR set, even empty      off
//	CLICOLOR_FORCE set, not "0"   on
//	TERM=dumb                     off
//	otherwise                     on only if w is a terminal (*os.File, char device)
//
// The --no-color value is read from the RunFlags in ctx; a ctx without them
// counts as the flag not given.
func ColorEnabled(ctx context.Context, w io.Writer) bool {
	if GetRunFlags(ctx).NoColor {
		return false
	}
	if _, set := os.LookupEnv("NO_COLOR"); set {
		return false
	}
	if v, set := os.LookupEnv("CLICOLOR_FORCE"); set && v != "0" {
		return true
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	return isTerminal(w)
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
