package klee_test

import (
	"testing"

	kleerrors "github.com/doron-cohen/klee/errors"
	"github.com/doron-cohen/klee/kleetest"
)

// TestDefaultRenderingThroughRun pins the exact bytes klee writes to stderr
// for each path that ends a run with an error.
func TestDefaultRenderingThroughRun(t *testing.T) {
	tests := []struct {
		name   string
		app    func() kleetest.Runner
		args   []string
		stderr string
		code   int
	}{
		{
			name:   "action error with hint",
			app:    func() kleetest.Runner { return newApp(&appErr{kind: kleerrors.KindUser, hint: "h"}) },
			args:   []string{"fail"},
			stderr: "Error: boom\nHint: h\n",
			code:   2,
		},
		{
			name:   "internal error",
			app:    func() kleetest.Runner { return newApp(&appErr{kind: kleerrors.KindInternal}) },
			args:   []string{"fail"},
			stderr: "Error: boom\nRun with --debug for more details.\n",
			code:   3,
		},
		{
			name:   "internal error under --debug",
			app:    func() kleetest.Runner { return newApp(&appErr{kind: kleerrors.KindInternal}) },
			args:   []string{"--debug", "fail"},
			stderr: "Error: boom\n",
			code:   3,
		},
		{
			name:   "usage error",
			app:    func() kleetest.Runner { return newApp(nil) },
			args:   []string{"fail", "--bogus"},
			stderr: "Error: flag provided but not defined: -bogus\n",
			code:   2,
		},
		{
			name:   "unknown command",
			app:    func() kleetest.Runner { return newApp(nil) },
			args:   []string{"nope"},
			stderr: "Error: unknown command \"nope\"\n",
			code:   2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := kleetest.Run(t, tt.app(), tt.args...)
			r.Stderr.Equals(t, tt.stderr)
			r.ExitCode.Equals(t, tt.code)
		})
	}
}
