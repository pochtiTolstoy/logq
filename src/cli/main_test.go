package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunReportsCommandErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "missing.tar.gz")

	for _, test := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"missing command", nil, 2, "--help"},
		{"missing overview input", []string{"--overview", "--all"}, 2, "requires INPUT"},
		{"missing archive", []string{"--overview", input}, 1, "no such file"},
		{"missing grep archive", []string{"--grep", "ERROR", input}, 1, "no such file"},
		{"unknown diagnose option", []string{"--diagnose", "--unknown"}, 2, "flag provided but not defined"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, test.code, run(append([]string{"logq"}, test.args...), &stdout, &stderr))
			if test.code == 0 {
				require.Empty(t, stderr.String())
				require.Contains(t, stdout.String(), test.want)
				return
			}
			require.Empty(t, stdout.String())
			require.Contains(t, stderr.String(), test.want)
		})
	}
}
