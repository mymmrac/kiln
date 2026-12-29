package main

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransformOpsInlineOperandEnd(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "must run command",
			input: `result := >_ printf hi _<; next := 1`,
			want:  `result := kiln.MustRunCmdWithOutput(" printf hi "); next := 1`,
		},
		{
			name:  "run command",
			input: `result := >_! printf hi _<; next := 1`,
			want:  `result := kiln.RunCmdWithOutput(" printf hi "); next := 1`,
		},
		{
			name:  "must run command output",
			input: `>@ printf hi _<; next := 1`,
			want:  `kiln.MustRunCmdWithStdoutStderr(" printf hi "); next := 1`,
		},
		{
			name:  "run command output",
			input: `>@! printf hi _<; next := 1`,
			want:  `kiln.RunCmdWithStdoutStderr(" printf hi "); next := 1`,
		},
		{
			name:  "multiple inline operands",
			input: `first := >_ one _<; >@ two _<; last := 3`,
			want:  `first := kiln.MustRunCmdWithOutput(" one "); kiln.MustRunCmdWithStdoutStderr(" two "); last := 3`,
		},
		{
			name:  "interpolation",
			input: `result := >_ printf {{ value }} _<; next := 1`,
			want:  `result := kiln.MustRunCmdWithOutput(" printf " + fmt.Sprint( value ) + " "); next := 1`,
		},
		{
			name:  "newline fallback",
			input: "result := >_ printf hi\nnext := 1",
			want:  "result := kiln.MustRunCmdWithOutput(\" printf hi\")\nnext := 1",
		},
		{
			name:  "delimiter on a later line",
			input: "result := >_ first\nnext := >_ second _<; done()",
			want:  `result := kiln.MustRunCmdWithOutput(" first")` + "\n" + `next := kiln.MustRunCmdWithOutput(" second "); done()`,
		},
		{
			name:  "LF continuation with interpolation and inline suffix",
			input: "result := >_ printf first \\\nsecond {{ value }} _<; next := 1",
			want:  `result := kiln.MustRunCmdWithOutput(" printf first second " + fmt.Sprint( value ) + " "); next := 1`,
		},
		{
			name:  "CRLF continuation",
			input: "result := >@ printf first \\\r\nsecond _<; next := 1",
			want:  `result := kiln.MustRunCmdWithStdoutStderr(" printf first second "); next := 1`,
		},
		{
			name:  "continued operand at EOF",
			input: ">_ printf hi \\\n",
			want:  `kiln.MustRunCmdWithOutput(" printf hi ")`,
		},
		{
			name:  "literal trailing backslash at EOF",
			input: ">@ printf hi " + "\\",
			want:  `kiln.MustRunCmdWithStdoutStderr(" printf hi ` + `\\")`,
		},
		{
			name:  "escaped trailing backslashes before newline",
			input: ">_ printf hi \\\\\nnext := 1",
			want:  `kiln.MustRunCmdWithOutput(" printf hi ` + `\\\\")` + "\nnext := 1",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := transformOps([]byte(test.input))
			require.NoError(t, err)
			assert.Equal(t, test.want, string(got))
		})
	}
}

func TestTransformKilnToGoInlineOperandAtEOF(t *testing.T) {
	t.Parallel()

	generated, _, err := transformKilnToGo([]byte(`result := >_ printf hi _<`))
	require.NoError(t, err)

	assert.True(t, strings.HasSuffix(string(generated), "\n}\n"),
		"generated Go should put the closing brace on a new line:\n%s", generated)

	if _, err = parser.ParseFile(token.NewFileSet(), "generated.go", generated, parser.AllErrors); err != nil {
		require.NoError(t, err, "generated Go does not parse:\n%s", generated)
	}
}

func TestTransformKilnToGoVersionedImports(t *testing.T) {
	t.Parallel()

	generated, packageVersions, err := transformKilnToGo([]byte(`import (
	alias "example.com/versioned@v1.0.0"
	alias "example.com/versioned@v1.0.0"
	alias "example.com/versioned@v1.1.0"
	_ "example.com/blank@v1.0.0" // "example.com/comment@v9.9.9"
	. "example.com/dot@v1.0.0"
)
// import "example.com/comment@v9.9.9"
`))
	require.NoError(t, err)

	generatedString := string(generated)
	importBlock, _, _ := strings.Cut(generatedString, "var _")
	assert.Contains(t, importBlock, `alias "example.com/versioned"`)
	assert.Contains(t, importBlock, `_ "example.com/blank"`)
	assert.Contains(t, importBlock, `. "example.com/dot"`)
	assert.NotContains(t, importBlock, `example.com/comment`)
	assert.NotContains(t, importBlock, `@`)
	assert.Equal(t, 1, strings.Count(importBlock, `alias "example.com/versioned"`))
	assert.Equal(t, []string{
		"example.com/blank@v1.0.0",
		"example.com/dot@v1.0.0",
		"example.com/versioned@v1.0.0",
		"example.com/versioned@v1.1.0",
	}, packageVersions)
}

func TestTransformKilnToGoVersionedSingleImport(t *testing.T) {
	t.Parallel()

	input := strings.Join([]string{
		`import versioned "example.com/versioned@v1.0.0" // "example.com/comment@v9.9.9"`,
		"fmt.Println(versioned.Version())",
		"",
	}, "\n")
	generated, packageVersions, err := transformKilnToGo([]byte(input))
	require.NoError(t, err)

	importBlock, _, _ := strings.Cut(string(generated), "var _")
	assert.Contains(t, importBlock, `versioned "example.com/versioned"`)
	assert.NotContains(t, importBlock, `example.com/comment`)
	assert.Equal(t, []string{"example.com/versioned@v1.0.0"}, packageVersions)
}
