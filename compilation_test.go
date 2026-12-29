package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func TestRunResolvesVersionedImports(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GONOSUMDB", "example.com/*")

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

	proxyDir := t.TempDir()
	module := "example.com/kiln-versioned/module"
	writeModuleVersion(t, proxyDir, module, "v1.0.0", `package versioned

func Version() string { return "v1.0.0" }
`)
	writeModuleVersion(t, proxyDir, module, "v1.1.0", `package versioned

func Version() string { return "v1.1.0" }
`)
	t.Setenv("GOPROXY", "file://"+filepath.ToSlash(proxyDir)+",https://proxy.golang.org")

	tests := []struct {
		name       string
		version    string
		wantOutput string
		wantError  string
	}{
		{
			name:       "requested version",
			version:    "v1.0.0",
			wantOutput: "v1.0.0\n",
		},
		{
			name:      "unavailable version",
			version:   "v9.9.9",
			wantError: "go get:",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)

			script := filepath.Join(dir, "script.kl")
			scriptContents := strings.Join([]string{
				"import (",
				"\t\"fmt\"",
				"\tversioned \"" + module + "@" + test.version + "\"",
				")",
				"fmt.Println(versioned.Version())",
				"",
			}, "\n")
			err = os.WriteFile(script, []byte(scriptContents), 0o600)
			require.NoError(t, err)

			var stdout, stderr bytes.Buffer
			cmd := &cobra.Command{}
			cmd.SetContext(t.Context())
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)

			err = run(cmd, []string{script})
			if test.wantError != "" {
				var exitErr *exec.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.ErrorContains(t, err, test.wantError)
				assert.Contains(t, stderr.String(), test.version)
				assert.Empty(t, stdout.String())
				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.wantOutput, stdout.String())
			assert.Empty(t, stderr.String())
		})
	}
}

func writeModuleVersion(t *testing.T, proxyDir, module, version, source string) {
	t.Helper()

	versionDir := filepath.Join(proxyDir, filepath.FromSlash(module), "@v")
	require.NoError(t, os.MkdirAll(versionDir, 0o750))

	moduleFile := []byte("module " + module + "\n\ngo 1.20\n")
	require.NoError(t, os.WriteFile(filepath.Join(versionDir, version+".mod"), moduleFile, 0o600))

	info, err := json.Marshal(struct {
		Version string `json:"Version"`
		Time    string `json:"Time"`
	}{Version: version, Time: "2026-01-01T00:00:00Z"})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(versionDir, version+".info"), info, 0o600))

	zipFile, err := os.CreateTemp(versionDir, version+"-*.zip")
	require.NoError(t, err)
	zipWriter := zip.NewWriter(zipFile)
	file, err := zipWriter.Create(module + "@" + version + "/versioned.go")
	require.NoError(t, err)
	_, err = file.Write([]byte(source))
	require.NoError(t, err)
	require.NoError(t, zipWriter.Close())
	require.NoError(t, zipFile.Close())
	require.NoError(t, os.Rename(zipFile.Name(), filepath.Join(versionDir, version+".zip")))
}
