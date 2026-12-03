package klee_test

import (
	"errors"
	"fmt"
	"io"
	"testing"

	kleerrors "github.com/doron-cohen/klee/errors"
	"github.com/doron-cohen/klee/kleetest"
	"github.com/stretchr/testify/require"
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

type rendered struct {
	err   error
	debug bool
}

// recordingRenderer writes a marker line to w and records every call.
func recordingRenderer(calls *[]rendered) func(io.Writer, error, bool) {
	return func(w io.Writer, err error, debug bool) {
		*calls = append(*calls, rendered{err: err, debug: debug})
		_, _ = fmt.Fprintf(w, "custom: %v\n", err)
	}
}

func TestWithErrorRendererCoversEveryPath(t *testing.T) {
	tests := []struct {
		name string
		fail error
		args []string
		msg  string
		code int
	}{
		{"action error", &appErr{kind: kleerrors.KindUser, hint: "h"}, []string{"fail"}, "boom", 2},
		{"untyped action error", errors.New("plain"), []string{"fail"}, "plain", 1},
		{"usage error", nil, []string{"fail", "--bogus"}, "flag provided but not defined: -bogus", 2},
		{"unknown command", nil, []string{"nope"}, `unknown command "nope"`, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []rendered
			app := newApp(tt.fail).WithErrorRenderer(recordingRenderer(&calls))
			r := kleetest.Run(t, app, tt.args...)

			r.Stderr.Equals(t, "custom: "+tt.msg+"\n")
			r.ExitCode.Equals(t, tt.code)
			require.Len(t, calls, 1)
			require.EqualError(t, calls[0].err, tt.msg)
		})
	}
}

func TestWithErrorRendererKeepsCustomExitCodes(t *testing.T) {
	var calls []rendered
	app := newApp(&appErr{kind: kindConflict}).
		WithExitCodes(map[kleerrors.Kind]int{kindConflict: 5}).
		WithErrorRenderer(recordingRenderer(&calls))
	kleetest.Run(t, app, "fail").ExitCode.Equals(t, 5)
}

// TestWithErrorRendererSeesTheChainAndDebug checks the renderer gets the error
// as the action returned it, so Kind and Hint stay readable with errors.As.
func TestWithErrorRendererSeesTheChainAndDebug(t *testing.T) {
	inner := &appErr{kind: kleerrors.KindInternal, hint: "h"}
	var calls []rendered
	app := newApp(fmt.Errorf("w: %w", inner)).WithErrorRenderer(recordingRenderer(&calls))
	kleetest.Run(t, app, "--debug", "fail").ExitCode.Equals(t, 3)

	require.Len(t, calls, 1)
	require.True(t, calls[0].debug)
	require.ErrorIs(t, calls[0].err, inner)
}
