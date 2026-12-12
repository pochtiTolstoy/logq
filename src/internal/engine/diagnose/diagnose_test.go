package diagnose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiagnoseRequiresSameLineAndPreservesEvidenceOrder(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "profile.yaml")
	require.NoError(t, os.WriteFile(config, []byte(`
profile: sample-ci
sources:
  build: pipeline/build.log
  system: system.log
signals:
  disk_error:
    source: build
    contains_all: ["[ERROR]", "No space left"]
  kernel_error:
    source: system
    contains_all: ["I/O error"]
rules:
  - id: disk-full
    require: [disk_error]
    supporting: [kernel_error]
    stage: Build
    summary: Could not write artifact
`), 0600))
	p, err := loadProfile(config)
	require.NoError(t, err)

	log := filepath.Join(dir, "build.log")
	files := map[string]string{"pipeline/build.log": log}
	// The successful match starts after the first 1 MiB range
	noise := strings.Repeat(strings.Repeat("x", 4095)+"\n", 256)
	separateLines := "[ERROR] unrelated\nNo space left in an example\n"
	require.NoError(t, os.WriteFile(log, []byte(noise+separateLines+"[ERROR] No space left\n"), 0600))

	sequential, _, err := diagnose(p, files, 1)
	require.NoError(t, err)
	parallel, _, err := diagnose(p, files, 4)
	require.NoError(t, err)
	require.Equal(t, sequential, parallel)
	require.Contains(t, parallel, "Finding: disk-full\nStage: Build\nFailure: Could not write artifact")
	require.Contains(t, parallel, "pipeline/build.log:259")
	require.Contains(t, parallel, "Missing source: system.log")
	require.Contains(t, parallel, "Patch attribution: undetermined")

	require.NoError(t, os.WriteFile(log, []byte(separateLines), 0600))
	report, _, err := diagnose(p, files, 1)
	require.NoError(t, err)
	require.Contains(t, report, "Failure: undetermined")
	require.NotContains(t, report, "Finding:")
	require.NotContains(t, report, "Missing source: system.log")
}

func TestDiagnoseReportsIncompleteCandidates(t *testing.T) {
	log := filepath.Join(t.TempDir(), "job.log")
	content := strings.Repeat("connection attempt failed\n", candidateLimit) +
		"[ERROR] connection attempt failed\n"
	require.NoError(t, os.WriteFile(log, []byte(content), 0600))

	match, incomplete, err := findSignal(log, []string{"[ERROR]", "connection attempt failed"}, 1)
	require.NoError(t, err)
	require.Zero(t, match.LineNumber)
	require.True(t, incomplete)
}

func TestLoadProfileRejectsAdditionalYAMLDocuments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
profile: sample-ci
sources:
  build: job.log
signals:
  failure:
    source: build
    contains_all: [ERROR]
rules:
  - id: failure
    require: [failure]
    stage: Build
    summary: Build stopped
---
profile: another-profile
`), 0600))

	_, err := loadProfile(path)
	require.ErrorContains(t, err, "expected exactly one YAML profile")
}
