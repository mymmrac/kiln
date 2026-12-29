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
			want:  `result := kiln.MustRunCmd(" printf hi "); next := 1`,
		},
		{
			name:  "run command",
			input: `result := >_! printf hi _<; next := 1`,
			want:  `result := kiln.RunCmd(" printf hi "); next := 1`,
		},
		{
			name:  "must run command output",
			input: `>@ printf hi _<; next := 1`,
			want:  `kiln.MustRunCmdOutput(" printf hi "); next := 1`,
		},
		{
			name:  "run command output",
			input: `>@! printf hi _<; next := 1`,
			want:  `kiln.RunCmdOutput(" printf hi "); next := 1`,
		},
		{
			name:  "multiple inline operands",
			input: `first := >_ one _<; >@ two _<; last := 3`,
			want:  `first := kiln.MustRunCmd(" one "); kiln.MustRunCmdOutput(" two "); last := 3`,
		},
		{
			name:  "interpolation",
			input: `result := >_ printf {{ value }} _<; next := 1`,
			want:  `result := kiln.MustRunCmd(" printf " + fmt.Sprint( value ) + " "); next := 1`,
		},
		{
			name:  "newline fallback",
			input: "result := >_ printf hi\nnext := 1",
			want:  "result := kiln.MustRunCmd(\" printf hi\")\nnext := 1",
		},
		{
			name:  "delimiter on a later line",
			input: "result := >_ first\nnext := >_ second _<; done()",
			want:  `result := kiln.MustRunCmd(" first")` + "\n" + `next := kiln.MustRunCmd(" second "); done()`,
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

	generated, err := transformKilnToGo([]byte(`result := >_ printf hi _<`))
	require.NoError(t, err)

	assert.True(t, strings.HasSuffix(string(generated), "\n}\n"),
		"generated Go should put the closing brace on a new line:\n%s", generated)

	if _, err = parser.ParseFile(token.NewFileSet(), "generated.go", generated, parser.AllErrors); err != nil {
		require.NoError(t, err, "generated Go does not parse:\n%s", generated)
	}
}
