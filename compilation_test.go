package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunReportsGoToolErrorsWithoutVerbose(t *testing.T) {
	t.Setenv("GOWORK", "off")

	source, err := os.Getwd()
	require.NoError(t, err)
	viper.Set("dev", source)
	viper.Set("verbose", false)
	viper.Set("debug", false)
	t.Cleanup(func() {
		viper.Set("dev", nil)
		viper.Set("verbose", nil)
		viper.Set("debug", nil)
	})

	tests := []struct {
		name           string
		script         string
		verbose        bool
		wantError      string
		wantDiagnostic string
		wantStdout     string
	}{
		{
			name:           "compilation error",
			script:         "missingFunction()\n",
			wantError:      "go build:",
			wantDiagnostic: "undefined: missingFunction",
		},
		{
			name:           "verbose compilation error",
			script:         "missingFunction()\n",
			verbose:        true,
			wantError:      "go build:",
			wantDiagnostic: "undefined: missingFunction",
		},
		{
			name:           "syntax error before build",
			script:         "value :=\n",
			wantError:      "go fmt:",
			wantDiagnostic: "expected operand",
		},
		{
			name:       "quiet successful execution",
			script:     "import \"fmt\"\nfmt.Println(\"success\")\n",
			wantStdout: "success\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)

			script := filepath.Join(dir, "script.kl")
			err = os.WriteFile(script, []byte(test.script), 0o600)
			require.NoError(t, err)

			var stdout, stderr bytes.Buffer
			cmd := &cobra.Command{}
			cmd.SetContext(t.Context())
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			viper.Set("verbose", test.verbose)

			err = run(cmd, []string{script})
			if test.wantError != "" {
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.ErrorContains(t, err, test.wantError)
				assert.Equal(t, 1, bytes.Count(stderr.Bytes(), []byte(test.wantDiagnostic)))
				assert.Empty(t, stdout.String())
				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.wantStdout, stdout.String())
			assert.Empty(t, stderr.String())
		})
	}
}
