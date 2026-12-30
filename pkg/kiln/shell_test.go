package kiln

import (
	"bytes"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	runCmdFailureScenarioEnv = "KILN_TEST_RUN_CMD_FAILURE_SCENARIO"
	runCmdFailureExpectedErr = "err"
)

func TestRunCmdFailureStderr(t *testing.T) {
	t.Parallel()

	if scenario := os.Getenv(runCmdFailureScenarioEnv); scenario != "" {
		runCmdFailureScenario(t, scenario)
		return
	}

	tests := []struct {
		name     string
		scenario string
		stdout   string
		stderr   string
		exitCode int
	}{
		{
			name:     "discarded stderr is reported on exit",
			scenario: "discard",
			stderr:   runCmdFailureExpectedErr,
			exitCode: 7,
		},
		{
			name:     "captured command stderr is reported on exit",
			scenario: "captured",
			stderr:   runCmdFailureExpectedErr,
			exitCode: 7,
		},
		{
			name:     "streamed stderr is not duplicated",
			scenario: "streamed",
			stdout:   "out",
			stderr:   runCmdFailureExpectedErr,
			exitCode: 7,
		},
		{
			name:     "handled error stays silent",
			scenario: "handled",
			stdout:   "PASS\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// #nosec G204,G702 -- The test runs its own binary with a fixed test selection.
			command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRunCmdFailureStderr$")
			command.Env = append(os.Environ(), runCmdFailureScenarioEnv+"="+test.scenario)

			var stdout bytes.Buffer
			var stderr bytes.Buffer
			command.Stdout = &stdout
			command.Stderr = &stderr

			err := command.Run()
			var exitErr *exec.ExitError
			if test.exitCode == 0 {
				require.NoError(t, err)
			} else {
				require.ErrorAs(t, err, &exitErr)
				assert.Equal(t, test.exitCode, exitErr.ExitCode())
			}

			assert.Equal(t, test.stdout, stdout.String())
			assert.Equal(t, test.stderr, stderr.String())
		})
	}
}

func runCmdFailureScenario(t *testing.T, scenario string) {
	t.Helper()

	defer HandleExit()

	const command = `printf out; printf err >&2; exit 7`

	switch scenario {
	case "discard":
		Must(RunCmd(command))
	case "captured":
		_, err := RunCmdWithOutput(command)
		Must(err)
	case "streamed":
		Must(RunCmdWithStdoutStderr(command))
	case "handled":
		_, err := RunCmdWithOutput(command)
		if err == nil {
			t.Fatal("RunCmdWithOutput returned no error")
		}
	default:
		t.Fatalf("unknown test scenario %q", scenario)
	}
}
