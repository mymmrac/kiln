package kiln

import (
	"errors"
	"fmt"
	"os"

	"mvdan.cc/sh/v3/interp"
)

type ExitError struct {
	error
}

func (e *ExitError) Unwrap() error {
	return e.error
}

func Exit(err error) {
	panic(&ExitError{err})
}

func Must(err error) {
	if err != nil {
		Exit(err)
	}
}

func MustValue[T any](value T, err error) T {
	if err != nil {
		Exit(err)
	}
	return value
}

func HandleExit() {
	recovered := recover()
	if recovered == nil {
		return
	}

	err, ok := recovered.(error)
	if !ok {
		panic(recovered)
		return
	}

	if _, ok = errors.AsType[*ExitError](err); !ok {
		panic(recovered)
		return
	}

	if runErr, hasRunErr := errors.AsType[*runCmdError](err); hasRunErr {
		_, _ = os.Stderr.Write(runErr.stderr)
	}

	exitStatus, ok := errors.AsType[interp.ExitStatus](err)
	if !ok {
		_, _ = fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
		return
	}

	os.Exit(int(exitStatus))
	return
}
