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
	Context       context.Context
	ShellLang     syntax.LangVariant
	WorkingDir    string
	Interactive   bool
	CaptureStderr bool

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func DefaultRunCmdOptions() RunCmdOptions {
	return RunCmdOptions{
		Context:       GlobalContext,
		ShellLang:     DefaultShellLang,
		WorkingDir:    DefaultWorkingDir,
		Interactive:   false,
		CaptureStderr: true,
		Stdin:         nil,
		Stdout:        io.Discard,
		Stderr:        io.Discard,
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

	stderrBuf := bytes.NewBuffer(nil)
	var stderr io.Writer
	if opt.CaptureStderr {
		stderr = io.MultiWriter(opt.Stderr, stderrBuf)
	} else {
		stderr = opt.Stderr
	}

	runner, err := interp.New(
		interp.Interactive(opt.Interactive),
		interp.StdIO(opt.Stdin, opt.Stdout, stderr),
		interp.Dir(opt.WorkingDir),
	)
	if err != nil {
		return fmt.Errorf("create runner: %w", err)
	}

	if err = runner.Run(opt.Context, parsedCmd); err != nil {
		err = fmt.Errorf("run cmd: %w", err)
		if opt.CaptureStderr {
			return withRunCmdStderr(err, stderrBuf.Bytes())
		}
		return err
	}

	return nil
}

type runCmdError struct {
	err    error
	stderr []byte
}

func (e *runCmdError) Error() string {
	return e.err.Error()
}

func (e *runCmdError) Unwrap() error {
	return e.err
}

func withRunCmdStderr(err error, stderr []byte) error {
	if len(stderr) == 0 {
		return err
	}
	return &runCmdError{err: err, stderr: stderr}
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
		opt.CaptureStderr = false
	}, opts)...)
}

func MustRunCmdWithStdoutStderr(cmd string, opts ...RunCmdOption) {
	Must(RunCmdWithStdoutStderr(cmd, opts...))
}
