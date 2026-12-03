package klee

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/doron-cohen/klee/commands"
	"github.com/doron-cohen/klee/config"
	kleerrors "github.com/doron-cohen/klee/errors"
	kleelog "github.com/doron-cohen/klee/log"
	"github.com/doron-cohen/klee/version"
	"github.com/urfave/cli/v3"
)

// ConfigOptions controls config loading.
type ConfigOptions[T any] struct {
	// FlagArgs is typically os.Args — scanned for --config before full parse.
	FlagArgs []string
	// AfterLoad is called after config is loaded, with typed config and full CLI flag access.
	AfterLoad func(cfg *T, cmd *cli.Command) error
	// DotEnvFiles are .env files to load KEY=VALUE pairs from.
	// Real environment variables take precedence over values in these files.
	DotEnvFiles []string
	// SecretStore is used for Secret field resolution during config loading.
	// If nil, the store set via WithSecretStore is used instead.
	SecretStore config.SecretStore
}

// App is a klee application with typed config T.
type App[T any] struct {
	name        string
	usage       string
	version     string
	commands    []*cli.Command
	cfg         *T
	afterLoad   func(cmd *cli.Command) error
	flags       RunFlags
	secretStore config.SecretStore
	sources     []config.Source

	exitCodes    map[kleerrors.Kind]int
	exitMatchers []func(error) (int, bool)
	renderErr    ErrorRenderer
}

// New creates a new App. Version defaults to version.String(), which
// picks up values injected via ldflags (version.Version, version.Commit,
// version.BuildDate). Use WithVersion to override.
func New[T any](name string, commands []*cli.Command) *App[T] {
	return &App[T]{
		name:      name,
		version:   version.String(),
		commands:  commands,
		cfg:       new(T),
		renderErr: defaultRenderer,
	}
}

// WithVersion overrides the version string shown by the built-in version command.
func (a *App[T]) WithVersion(ver string) *App[T] {
	a.version = ver
	return a
}

// WithUsage sets the one-line description shown in --help output. Without
// it, urfave/cli falls back to its own generic placeholder text.
func (a *App[T]) WithUsage(usage string) *App[T] {
	a.usage = usage
	return a
}

// WithSecretStore sets the SecretStore used by the secrets CLI command and
// Secret config fields. If the store also implements WritableSecretStore,
// the secrets set subcommand is enabled.
func (a *App[T]) WithSecretStore(s config.SecretStore) *App[T] {
	a.secretStore = s
	return a
}

// WithExitCodes maps error kinds to exit codes, overriding the defaults for
// those kinds (including the built-in ones). Kinds not listed keep their
// default code. Repeated calls merge, later entries win.
func (a *App[T]) WithExitCodes(codes map[kleerrors.Kind]int) *App[T] {
	if a.exitCodes == nil {
		a.exitCodes = make(map[kleerrors.Kind]int, len(codes))
	}
	for k, c := range codes {
		a.exitCodes[k] = c
	}
	return a
}

// WithExitMatcher registers a function consulted before the kind map and the
// defaults. It receives the full (possibly wrapped) error; return ok=false to
// defer. Matchers run in registration order and the first match wins.
func (a *App[T]) WithExitMatcher(m func(err error) (code int, ok bool)) *App[T] {
	a.exitMatchers = append(a.exitMatchers, m)
	return a
}

// ErrorRenderer writes the error that ends a run to w. ctx carries the run's
// RunFlags, so GetRunFlags(ctx).Debug and ColorEnabled(ctx, w) answer as they
// do in an action. err is as returned: read its Kind and Hint with errors.As.
type ErrorRenderer func(ctx context.Context, w io.Writer, err error)

// WithErrorRenderer replaces how klee writes the error that ends a run: action
// errors, usage errors and unknown commands alike. r is handed os.Stderr; it
// only writes, and the exit code is unaffected. Without one, klee prints
// "Error: <msg>" followed by the hint.
func (a *App[T]) WithErrorRenderer(r ErrorRenderer) *App[T] {
	a.renderErr = r
	return a
}

func defaultRenderer(ctx context.Context, w io.Writer, err error) {
	_, _ = fmt.Fprintln(w, renderError(err, GetRunFlags(ctx).Debug))
}

// LoadConfig loads configuration from files and environment variables.
func (a *App[T]) LoadConfig(opts ConfigOptions[T]) error {
	projectPath := scanConfigFlag(opts.FlagArgs)

	if opts.AfterLoad != nil {
		a.afterLoad = func(cmd *cli.Command) error {
			return opts.AfterLoad(a.cfg, cmd)
		}
	}

	store := opts.SecretStore
	if store == nil {
		store = a.secretStore
	}

	var err error
	a.sources, err = config.Load(a.cfg, config.Options{
		AppName:     a.name,
		ProjectPath: projectPath,
		DotEnvFiles: opts.DotEnvFiles,
		SecretStore: store,
	})
	return err
}

// Run starts the application.
func (a *App[T]) Run(ctx context.Context, args []string) int {
	ctx, cancel := withSignalCancel(ctx)
	defer cancel()
	a.flags = scanRunFlags(args)

	cmds := a.commands
	if a.secretStore != nil {
		cmds = append([]*cli.Command{commands.SecretsCommand(a.secretStore)}, cmds...)
	}
	cmds = append(cmds, commands.VersionCommand(a.version))
	cmds = append(cmds, commands.ConfigCommand(func(ctx context.Context) any {
		return Config[T](ctx)
	}, a.sources))

	app := &cli.Command{
		Name:     a.name,
		Usage:    a.usage,
		Flags:    globalFlags,
		Before:   a.before,
		Commands: cmds,
	}

	var unknown string
	classifyUsage(app, func(name string) { unknown = name })

	if err := app.Run(ctx, args); err != nil {
		return a.report(ctx, err)
	}

	// CommandNotFound cannot return an error, so a wrong name surfaces here
	// rather than above.
	if unknown != "" {
		return a.report(ctx, unknownCommand(unknown))
	}

	return 0
}

func (a *App[T]) report(ctx context.Context, err error) int {
	a.renderErr(withRunFlags(ctx, a.flags), os.Stderr, err)
	return a.exitCode(err)
}

func (a *App[T]) before(ctx context.Context, cmd *cli.Command) (context.Context, error) {
	a.flags = RunFlags{
		Debug:   cmd.Bool("debug"),
		Quiet:   cmd.Bool("quiet"),
		JSON:    cmd.Bool("json"),
		NoColor: cmd.Bool("no-color"),
	}
	ctx = withRunFlags(ctx, a.flags)
	ctx = withConfig(ctx, a.cfg)

	if provider, ok := any(a.cfg).(kleelog.Provider); ok {
		logCfg := provider.LogConfig()
		if level := cmd.String("log-level"); level != "" {
			logCfg.Console.Level = level
			logCfg.File.Level = level
		}
		if format := cmd.String("log-format"); format != "" {
			logCfg.Console.Format = format
		}
		var err error
		ctx, _, err = kleelog.Setup(ctx, logCfg, kleelog.SetupOptions{
			AppName: a.name,
			NoColor: cmd.Bool("no-color"),
		})
		if err != nil {
			return ctx, err
		}
	}

	if a.afterLoad != nil {
		return ctx, a.afterLoad(cmd)
	}
	return ctx, nil
}

// scanRunFlags reads the global bool flags from raw args, for an error that
// ends the run before they are parsed (a usage error, say). A bare flag sets
// it; parsing, when it gets that far, has the last word.
func scanRunFlags(args []string) RunFlags {
	var f RunFlags
	for _, arg := range args {
		switch arg {
		case "--":
			return f
		case "--debug", "-debug":
			f.Debug = true
		case "--quiet", "-quiet":
			f.Quiet = true
		case "--json", "-json":
			f.JSON = true
		case "--no-color", "-no-color":
			f.NoColor = true
		}
	}
	return f
}

// scanConfigFlag does a simple scan of args for --config <path>.
func scanConfigFlag(args []string) string {
	for i, arg := range args {
		if arg == "--config" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}
