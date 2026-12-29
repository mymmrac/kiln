package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransformOpsMultipleInterpolations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "multiple expressions with intervening text",
			input: `>@ echo {{ one }} {{ two }}`,
			want:  `kiln.MustRunCmdWithStdoutStderr(" echo " + fmt.Sprint( one ) + " " + fmt.Sprint( two ))`,
		},
		{
			name:  "adjacent expressions with inline terminator and Go suffix",
			input: `result := >_ printf {{ one }}{{ two }} _<; next := 1`,
			want:  `result := kiln.MustRunCmdWithOutput(" printf " + fmt.Sprint( one ) + fmt.Sprint( two ) + " "); next := 1`,
		},
		{
			name:  "escaped delimiters beside interpolation",
			input: `>@ echo \{{literal\}} {{ value }}`,
			want:  `kiln.MustRunCmdWithStdoutStderr(" echo {{literal}} " + fmt.Sprint( value ))`,
		},
		{
			name:  "escaped delimiters inside expression",
			input: `>@ echo {{ "\{{\}}" }}`,
			want:  `kiln.MustRunCmdWithStdoutStderr(" echo " + fmt.Sprint( "{{}}" ))`,
		},
		{
			name:  "unmatched expression marker with escaped delimiter",
			input: `>@ echo {{ unmatched \}}`,
			want:  `kiln.MustRunCmdWithStdoutStderr(" echo {{ unmatched }}")`,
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
