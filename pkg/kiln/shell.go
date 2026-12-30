package kiln

import (
	"bufio"
	"bytes"
	"context"
	"errors"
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

//nolint:gochecknoglobals // A shared reader retains input buffered beyond a line.
var inputReader = bufio.NewReader(os.Stdin)

// Cd changes default working directory to the given directory.
// Warning: Not safe to change concurrently.
func Cd(dir string) {
	DefaultWorkingDir = dir
}

// SQ returns a shell quoted string representation of the given arguments.
func SQ(args ...any) string {
	return MustValue(syntax.Quote(fmt.Sprint(args...), DefaultShellLang))
}

// Confirm asks the user a yes/no question.
func Confirm(prompt string, optionalDefaultValue ...bool) bool { //revive:disable-next-line:flag-parameter
	defaultValue := len(optionalDefaultValue) > 0 && optionalDefaultValue[0]

	hint := "[y/N]"
	if defaultValue {
		hint = "[Y/n]"
	}

	for {
		_, _ = fmt.Fprintf(os.Stderr, "%s %s ", prompt, hint)
		answer, err := readInputLine()
		if errors.Is(err, io.EOF) {
			return defaultValue
		}
		Must(err)

		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "y", "yes":
			return true
		case "n", "no":
			return false
		case "":
			return defaultValue
		}
	}
}

// Input asks the user for a string input (one line).
func Input(prompt string, optionalDefaultValue ...string) string {
	var defaultValue string
	if len(optionalDefaultValue) > 0 {
		defaultValue = optionalDefaultValue[0]
	}

	if defaultValue == "" {
		_, _ = fmt.Fprintf(os.Stderr, "%s ", prompt)
	} else {
		_, _ = fmt.Fprintf(os.Stderr, "%s [%s] ", prompt, defaultValue)
	}

	input, err := readInputLine()
	if err != nil && !errors.Is(err, io.EOF) {
		Must(fmt.Errorf("read input: %w", err))
	}
	if input == "" {
		return defaultValue
	}

	return input
}

func readInputLine() (string, error) {
	line, err := inputReader.ReadString('\n')
	if withoutNewline, found := strings.CutSuffix(line, "\n"); found {
		line, _ = strings.CutSuffix(withoutNewline, "\r")
	}
	return line, err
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

// DefaultRunCmdOptions returns the default options for running shell commands.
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

// RunCmd parses and runs a shell command with the provided options.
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

// Error returns the wrapped command error message.
func (e *runCmdError) Error() string {
	return e.err.Error()
}

// Unwrap returns the wrapped command error.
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

// RunCmdWithOutput runs a shell command and returns its combined output.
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

// MustRunCmdWithOutput runs a shell command and exits on error, returning its combined output.
func MustRunCmdWithOutput(cmd string, opts ...RunCmdOption) string {
	return MustValue(RunCmdWithOutput(cmd, opts...))
}

// RunCmdWithStdoutStderr runs a shell command and streams its output to standard streams.
func RunCmdWithStdoutStderr(cmd string, opts ...RunCmdOption) error {
	return RunCmd(cmd, concatOpts(func(opt *RunCmdOptions) {
		opt.Stdout = os.Stdout
		opt.Stderr = os.Stderr
		opt.CaptureStderr = false
	}, opts)...)
}

// MustRunCmdWithStdoutStderr runs a shell command, streams its output, and exits on error.
func MustRunCmdWithStdoutStderr(cmd string, opts ...RunCmdOption) {
	Must(RunCmdWithStdoutStderr(cmd, opts...))
}
