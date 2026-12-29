package kiln

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// ShellLang represents the shell language used by the kiln package.
// Warning: Not safe to change concurrently.
var ShellLang = syntax.LangBash

// WorkingDir represents working directory where all commands are executed.
// Warning: Not safe to change concurrently.
var WorkingDir string

// Cd changes the working directory to the given directory.
// Warning: Not safe to change concurrently.
func Cd(dir string) {
	WorkingDir = dir
}

// TODO: Maybe use gum from charmbraclet?
// TODO: Add confirm helper (read Y/N from stdin)
// TODO: Add input helper (read from stdin)

// SQ returns a shell quoted string representation of the given arguments.
func SQ(args ...any) string {
	return MustValue(syntax.Quote(fmt.Sprint(args...), ShellLang))
}

func RunCmd(cmd string) (string, error) {
	parser := syntax.NewParser(syntax.Variant(ShellLang))

	parsedCmd, err := parser.Parse(strings.NewReader(cmd), "")
	if err != nil {
		return "", fmt.Errorf("parse cmd: %w", err)
	}

	out := bytes.NewBuffer(nil)

	runner, err := interp.New(
		interp.Interactive(false),
		interp.StdIO(nil, out, out),
		interp.Dir(WorkingDir),
	)
	if err != nil {
		return "", fmt.Errorf("create runner: %w", err)
	}

	// TODO: Properly report run errors
	if err = runner.Run(GlobalContext, parsedCmd); err != nil {
		return "", fmt.Errorf("run: %w", err)
	}

	return strings.TrimSuffix(out.String(), "\n"), nil
}

func MustRunCmd(cmd string) string {
	return MustValue(RunCmd(cmd))
}

func RunCmdOutput(cmd string) error {
	parser := syntax.NewParser(syntax.Variant(ShellLang))

	parsedCmd, err := parser.Parse(strings.NewReader(cmd), "")
	if err != nil {
		return fmt.Errorf("parse cmd: %w", err)
	}

	runner, err := interp.New(
		interp.Interactive(false),
		interp.StdIO(nil, os.Stdout, os.Stderr),
		interp.Dir(WorkingDir),
	)
	if err != nil {
		return fmt.Errorf("create runner: %w", err)
	}

	// TODO: Properly report run errors
	if err = runner.Run(GlobalContext, parsedCmd); err != nil {
		return fmt.Errorf("run: %w", err)
	}

	return nil
}

func MustRunCmdOutput(cmd string) {
	Must(RunCmdOutput(cmd))
}

// TODO: Add interactive run
