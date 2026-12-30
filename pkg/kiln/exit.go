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

// Unwrap returns the error passed to Exit.
func (e *ExitError) Unwrap() error {
	return e.error
}

// Exit panics with an ExitError that HandleExit can process.
func Exit(err error) {
	panic(&ExitError{err})
}

// Must calls Exit when err is non-nil.
func Must(err error) {
	if err != nil {
		Exit(err)
	}
}

// MustValue calls Exit when err is non-nil and otherwise returns value.
func MustValue[T any](value T, err error) T {
	if err != nil {
		Exit(err)
	}
	return value
}

// HandleExit handles an Exit panic; defer it from main to exit with its status.
// Note: Automatically added by Kiln when script is created.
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
