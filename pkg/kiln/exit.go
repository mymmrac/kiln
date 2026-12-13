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

	exitStatus, ok := errors.AsType[interp.ExitStatus](err)
	if !ok {
		_, _ = fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
		return
	}

	os.Exit(int(exitStatus))
	return
}
