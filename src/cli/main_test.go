package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunReportsCommandErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "missing.tar.gz")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "job.log"), []byte("--sample\n"), 0600))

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
		{"unknown grep option", []string{"--grep", "--unknown", dir}, 2, "Unexpected option"},
		{"unknown diagnose option", []string{"--diagnose", "--unknown"}, 2, "flag provided but not defined"},
		{"grep literal after separator", []string{"--grep", "-c", "--", "--sample", dir}, 0, "1 line matches"},
		{"overview worker count", []string{"--overview", dir, "--workers=4"}, 0, "(4 threads requested)"},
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

func TestRunRetainsReportsWhenAFileFails(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "readable.log"), []byte("ERROR visible\n"), 0600))
	blocked := filepath.Join(dir, "unreadable.log")
	require.NoError(t, os.WriteFile(blocked, []byte("ERROR hidden\n"), 0000))
	if file, err := os.Open(blocked); err == nil {
		file.Close()
		t.Skip("the current user can read files regardless of their mode")
	}

	for _, args := range [][]string{
		{"logq", "--overview", dir, "--all"},
		{"logq", "--grep", "-c", "ERROR", dir},
	} {
		t.Run(strings.TrimPrefix(args[1], "--"), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, 1, run(args, &stdout, &stderr))
			require.Contains(t, stdout.String(), "readable.log")
			require.Contains(t, stdout.String(), "OPEN_ERROR")
			require.Contains(t, stderr.String(), "could not scan 1 of 2 log files")
		})
	}
}
