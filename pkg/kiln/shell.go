package kiln

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"

	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

func RunCmd(cmd string) (string, error) {
	parser := syntax.NewParser()

	parsedCmd, err := parser.Parse(strings.NewReader(cmd), "")
	if err != nil {
		return "", fmt.Errorf("parse cmd: %w", err)
	}

	out := bytes.NewBuffer(nil)

	runner, err := interp.New(
		interp.Interactive(false),
		interp.StdIO(nil, out, out),
	)
	if err != nil {
		return "", fmt.Errorf("create runner: %w", err)
	}

	if err = runner.Run(context.TODO(), parsedCmd); err != nil {
		return "", fmt.Errorf("run: %w", err)
	}

	return strings.TrimSuffix(out.String(), "\n"), nil
}

func MustRunCmd(cmd string) string {
	output, err := RunCmd(cmd)
	if err != nil {
		panic(err)
	}
	return output
}

func RunCmdOutput(cmd string) error {
	parser := syntax.NewParser()

	parsedCmd, err := parser.Parse(strings.NewReader(cmd), "")
	if err != nil {
		return fmt.Errorf("parse cmd: %w", err)
	}

	runner, err := interp.New(
		interp.Interactive(false),
		interp.StdIO(nil, os.Stdout, os.Stderr),
	)
	if err != nil {
		return fmt.Errorf("create runner: %w", err)
	}

	if err = runner.Run(context.TODO(), parsedCmd); err != nil {
		return fmt.Errorf("run: %w", err)
	}

	return nil
}

func MustRunCmdOutput(cmd string) {
	err := RunCmdOutput(cmd)
	if err != nil {
		panic(err)
	}
}
