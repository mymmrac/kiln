package kiln

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// DefaultShellLang represents default shell language used by the kiln package.
// Warning: Not safe to change concurrently.
var DefaultShellLang = syntax.LangBash

// DefaultWorkingDir represents default working directory where all commands are executed.
// Warning: Not safe to change concurrently.
var DefaultWorkingDir string

// Cd changes default working directory to the given directory.
// Warning: Not safe to change concurrently.
func Cd(dir string) {
	DefaultWorkingDir = dir
}

// TODO: Maybe use gum from charmbraclet?
// TODO: Add confirm helper (read Y/N from stdin)
// TODO: Add input helper (read from stdin)

// SQ returns a shell quoted string representation of the given arguments.
func SQ(args ...any) string {
	return MustValue(syntax.Quote(fmt.Sprint(args...), DefaultShellLang))
}

type RunCmdOption func(opt *RunCmdOptions)

type RunCmdOptions struct {
	Context     context.Context
	ShellLang   syntax.LangVariant
	WorkingDir  string
	Interactive bool

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func DefaultRunCmdOptions() RunCmdOptions {
	return RunCmdOptions{
		Context:     GlobalContext,
		ShellLang:   DefaultShellLang,
		WorkingDir:  DefaultWorkingDir,
		Interactive: false,
		Stdin:       nil,
		Stdout:      io.Discard,
		Stderr:      io.Discard,
	}
}

func RunCmd(cmd string, opts ...RunCmdOption) error {
	opt := DefaultRunCmdOptions()
	for _, optFn := range opts {
		optFn(&opt)
	}

	parser := syntax.NewParser(syntax.Variant(opt.ShellLang))

	parsedCmd, err := parser.Parse(strings.NewReader(cmd), "")
	if err != nil {
		return fmt.Errorf("parse cmd: %w", err)
	}

	runner, err := interp.New(
		interp.Interactive(opt.Interactive),
		interp.StdIO(opt.Stdin, opt.Stdout, opt.Stderr),
		interp.Dir(opt.WorkingDir),
	)
	if err != nil {
		return fmt.Errorf("create runner: %w", err)
	}

	// TODO: Properly report run errors
	if err = runner.Run(opt.Context, parsedCmd); err != nil {
		return fmt.Errorf("run cmd: %w", err)
	}

	return nil
}

func concatOpts(opt RunCmdOption, opts []RunCmdOption) []RunCmdOption {
	return append([]RunCmdOption{opt}, opts...)
}

func RunCmdWithOutput(cmd string, opts ...RunCmdOption) (string, error) {
	out := bytes.NewBuffer(nil)
	err := RunCmd(cmd, concatOpts(func(opt *RunCmdOptions) {
		opt.Stdout = out
		opt.Stderr = out
	}, opts)...)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}

func MustRunCmdWithOutput(cmd string, opts ...RunCmdOption) string {
	return MustValue(RunCmdWithOutput(cmd, opts...))
}

func RunCmdWithStdoutStderr(cmd string, opts ...RunCmdOption) error {
	return RunCmd(cmd, concatOpts(func(opt *RunCmdOptions) {
		opt.Stdout = os.Stdout
		opt.Stderr = os.Stderr
	}, opts)...)
}

func MustRunCmdWithStdoutStderr(cmd string, opts ...RunCmdOption) {
	Must(RunCmdWithStdoutStderr(cmd, opts...))
}
