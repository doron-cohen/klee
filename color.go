package klee

import (
	"context"
	"io"

	"github.com/doron-cohen/klee/internal/color"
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
	return color.Enabled(GetRunFlags(ctx).NoColor, w)
}
