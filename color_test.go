package klee

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

var colorEnv = []string{"NO_COLOR", "CLICOLOR_FORCE", "TERM"}

// setColorEnv unsets every variable ColorEnabled reads, then sets env, so the
// shell running the tests cannot answer for a rule.
func setColorEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range colorEnv {
		t.Setenv(k, "")
		require.NoError(t, os.Unsetenv(k))
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
}

// charDevice opens the null device for writing: a character device, which is
// the only thing ColorEnabled needs from a terminal.
func charDevice(t *testing.T) io.Writer {
	t.Helper()
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func pipe(t *testing.T) io.Writer {
	t.Helper()
	r, w, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })
	return w
}

func regularFile(t *testing.T) io.Writer {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestColorEnabled(t *testing.T) {
	tests := []struct {
		name    string
		w       func(*testing.T) io.Writer
		noColor bool
		env     map[string]string
		want    bool
	}{
		{"terminal", charDevice, false, nil, true},
		{"buffer is not a terminal", func(*testing.T) io.Writer { return &bytes.Buffer{} }, false, nil, false},
		{"pipe is not a terminal", pipe, false, nil, false},
		{"regular file is not a terminal", regularFile, false, nil, false},

		{"--no-color", charDevice, true, nil, false},
		{"NO_COLOR set", charDevice, false, map[string]string{"NO_COLOR": "1"}, false},
		{"NO_COLOR empty still counts", charDevice, false, map[string]string{"NO_COLOR": ""}, false},
		{"CLICOLOR_FORCE on a buffer", func(*testing.T) io.Writer { return &bytes.Buffer{} }, false, map[string]string{"CLICOLOR_FORCE": "1"}, true},
		{"CLICOLOR_FORCE on a pipe", pipe, false, map[string]string{"CLICOLOR_FORCE": "1"}, true},
		{"CLICOLOR_FORCE empty forces", pipe, false, map[string]string{"CLICOLOR_FORCE": ""}, true},
		{"CLICOLOR_FORCE=0 does not force", pipe, false, map[string]string{"CLICOLOR_FORCE": "0"}, false},
		{"CLICOLOR_FORCE=0 keeps terminal default", charDevice, false, map[string]string{"CLICOLOR_FORCE": "0"}, true},
		{"TERM=dumb", charDevice, false, map[string]string{"TERM": "dumb"}, false},
		{"other TERM", charDevice, false, map[string]string{"TERM": "xterm-256color"}, true},

		{"--no-color beats CLICOLOR_FORCE", charDevice, true, map[string]string{"CLICOLOR_FORCE": "1"}, false},
		{"NO_COLOR beats CLICOLOR_FORCE", charDevice, false, map[string]string{"NO_COLOR": "1", "CLICOLOR_FORCE": "1"}, false},
		{"CLICOLOR_FORCE beats TERM=dumb", pipe, false, map[string]string{"CLICOLOR_FORCE": "1", "TERM": "dumb"}, true},
		{"CLICOLOR_FORCE=0 leaves TERM=dumb", charDevice, false, map[string]string{"CLICOLOR_FORCE": "0", "TERM": "dumb"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setColorEnv(t, tt.env)
			ctx := withRunFlags(context.Background(), RunFlags{NoColor: tt.noColor})
			require.Equal(t, tt.want, ColorEnabled(ctx, tt.w(t)))
		})
	}
}

func TestColorEnabledWithoutRunFlags(t *testing.T) {
	setColorEnv(t, nil)
	require.True(t, ColorEnabled(context.Background(), charDevice(t)))
	require.False(t, ColorEnabled(context.Background(), &bytes.Buffer{}))
}
