package output_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/doron-cohen/klee"
	"github.com/doron-cohen/klee/kleetest"
	"github.com/doron-cohen/klee/output"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

// setColorEnv unsets every variable klee.ColorEnabled reads, then sets env.
func setColorEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range []string{"NO_COLOR", "CLICOLOR_FORCE", "TERM"} {
		t.Setenv(k, "")
		require.NoError(t, os.Unsetenv(k))
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
}

func newOutput(t *testing.T, buf *bytes.Buffer, flags klee.RunFlags) *output.Output {
	t.Helper()
	return output.New(buf, flags)
}

func TestSuccess(t *testing.T) {
	var buf bytes.Buffer
	out := newOutput(t, &buf, klee.RunFlags{NoColor: true})
	out.Success("everything worked")
	require.Contains(t, buf.String(), "everything worked")
}

func TestWarn(t *testing.T) {
	var buf bytes.Buffer
	out := newOutput(t, &buf, klee.RunFlags{NoColor: true})
	out.Warn("something is off")
	require.Contains(t, buf.String(), "something is off")
}

func TestError(t *testing.T) {
	var buf bytes.Buffer
	out := newOutput(t, &buf, klee.RunFlags{NoColor: true})
	out.Error("something failed")
	require.Contains(t, buf.String(), "something failed")
}

func TestHint(t *testing.T) {
	var buf bytes.Buffer
	out := newOutput(t, &buf, klee.RunFlags{NoColor: true})
	out.Hint("try this instead")
	require.Contains(t, buf.String(), "try this instead")
}

func TestQuietSuppressesWarnAndHint(t *testing.T) {
	tests := []struct {
		name   string
		write  func(*output.Output)
		silent bool
	}{
		{"warn suppressed", func(o *output.Output) { o.Warn("warning") }, true},
		{"hint suppressed", func(o *output.Output) { o.Hint("hint") }, true},
		{"success shown", func(o *output.Output) { o.Success("ok") }, false},
		{"error shown", func(o *output.Output) { o.Error("err") }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			out := newOutput(t, &buf, klee.RunFlags{NoColor: true, Quiet: true})
			tt.write(out)
			if tt.silent {
				require.Empty(t, buf.String())
			} else {
				require.NotEmpty(t, buf.String())
			}
		})
	}
}

func TestJSONSuppressesAll(t *testing.T) {
	for _, name := range []string{"success", "warn", "error", "hint"} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			out := newOutput(t, &buf, klee.RunFlags{NoColor: true, JSON: true})
			switch name {
			case "success":
				out.Success("msg")
			case "warn":
				out.Warn("msg")
			case "error":
				out.Error("msg")
			case "hint":
				out.Hint("msg")
			}
			require.Empty(t, buf.String())
		})
	}
}

func TestNoColorSkipsANSI(t *testing.T) {
	var buf bytes.Buffer
	out := newOutput(t, &buf, klee.RunFlags{NoColor: true})
	out.Success("plain text")
	require.NotContains(t, buf.String(), "\x1b[")
}

func TestFromCtxEmptyContext(t *testing.T) {
	// Should not panic on empty context — returns usable Output
	out := output.FromCtx(context.Background())
	require.NotNil(t, out)
	// Writing should not panic (goes to os.Stderr which is discarded in tests)
	out.Success("test") // no assertion, just checking no panic
}

func TestColorWritesSGR(t *testing.T) {
	tests := []struct {
		name  string
		write func(*output.Output)
		want  string
	}{
		{"success green", func(o *output.Output) { o.Success("ok") }, "\x1b[32mok\x1b[0m\n"},
		{"warn yellow", func(o *output.Output) { o.Warn("careful") }, "\x1b[33mcareful\x1b[0m\n"},
		{"error red", func(o *output.Output) { o.Error("failed") }, "\x1b[31mfailed\x1b[0m\n"},
		{"hint grey", func(o *output.Output) { o.Hint("try") }, "\x1b[90mtry\x1b[0m\n"},
		{"each line styled", func(o *output.Output) { o.Success("a\nb") }, "\x1b[32ma\x1b[0m\n\x1b[32mb\x1b[0m\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setColorEnv(t, map[string]string{"CLICOLOR_FORCE": "1"})
			var buf bytes.Buffer
			tt.write(newOutput(t, &buf, klee.RunFlags{}))
			require.Equal(t, tt.want, buf.String())
		})
	}
}

func TestNoColorWritesNoEscapeByte(t *testing.T) {
	var buf bytes.Buffer
	out := newOutput(t, &buf, klee.RunFlags{NoColor: true})
	out.Success("a")
	out.Warn("b")
	out.Error("c")
	out.Hint("d")
	require.Equal(t, "a\nb\nc\nd\n", buf.String())
}

func TestNewDecidesColourWithColorEnabled(t *testing.T) {
	tests := []struct {
		name  string
		flags klee.RunFlags
		env   map[string]string
		want  string
	}{
		{"buffer is not a terminal", klee.RunFlags{}, nil, "ok\n"},
		{"forced", klee.RunFlags{}, map[string]string{"CLICOLOR_FORCE": "1"}, "\x1b[32mok\x1b[0m\n"},
		{"--no-color beats forced", klee.RunFlags{NoColor: true}, map[string]string{"CLICOLOR_FORCE": "1"}, "ok\n"},
		{"NO_COLOR beats forced", klee.RunFlags{}, map[string]string{"NO_COLOR": "", "CLICOLOR_FORCE": "1"}, "ok\n"},
		{"forced beats TERM=dumb", klee.RunFlags{}, map[string]string{"CLICOLOR_FORCE": "1", "TERM": "dumb"}, "\x1b[32mok\x1b[0m\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setColorEnv(t, tt.env)
			var buf bytes.Buffer
			output.New(&buf, tt.flags).Success("ok")
			require.Equal(t, tt.want, buf.String())
		})
	}
}

type empty struct{}

// TestFromCtxDecidesColourWithColorEnabled runs FromCtx inside a command, so
// --no-color reaches it through ctx; kleetest captures stderr through a pipe.
func TestFromCtxDecidesColourWithColorEnabled(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"pipe is not a terminal", []string{"say"}, nil, "ok\n"},
		{"forced", []string{"say"}, map[string]string{"CLICOLOR_FORCE": "1"}, "\x1b[32mok\x1b[0m\n"},
		{"--no-color beats forced", []string{"--no-color", "say"}, map[string]string{"CLICOLOR_FORCE": "1"}, "ok\n"},
		{"NO_COLOR beats forced", []string{"say"}, map[string]string{"NO_COLOR": "1", "CLICOLOR_FORCE": "1"}, "ok\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setColorEnv(t, tt.env)
			app := klee.New[empty]("app", []*cli.Command{{
				Name: "say",
				Action: func(ctx context.Context, _ *cli.Command) error {
					output.FromCtx(ctx).Success("ok")
					return nil
				},
			}})
			r := kleetest.Run(t, app, tt.args...)
			r.ExitCode.Equals(t, 0)
			r.Stderr.Equals(t, tt.want)
		})
	}
}
