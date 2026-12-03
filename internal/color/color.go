// Package color holds the one colour rule klee.ColorEnabled documents, for the
// packages that sit below klee and cannot import it.
package color

import (
	"io"
	"os"
)

// Enabled applies klee.ColorEnabled's rules, with noColor standing for --no-color.
func Enabled(noColor bool, w io.Writer) bool {
	if noColor {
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
