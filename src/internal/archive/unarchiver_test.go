package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

/*
table tests
- simple archive with one log file
- empty archive
- archive with big files > 2MB
*/
func Test_Table_UnpackArchive_Successful(t *testing.T) {

	cases := []struct {
		TestCaseTitle   string
		FileAndLines    map[string]int
		FileNumExpected int
	}{
		{
			"Simple case, several small log files",
			map[string]int{
				"logs/app.log":      2,
				"logs/nested/b.log": 1,
			}, 2},
		{
			"Case with big log file",
			map[string]int{
				// 150,000 lines exceed the 2 MiB buffer
				"logs/app.log": 150000,
			}, 1,
		},
		{
			"Case with empty archive",
			map[string]int{}, 0,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.TestCaseTitle,
			func(t *testing.T) {
				archivePath := makeTarGz(t, testCase.FileAndLines)

				tempDir, files, err := UnpackArchive(archivePath)
				require.NoError(t, err)
				defer func(t *testing.T) {
					err := os.RemoveAll(tempDir)
					require.NoError(t, err)
				}(t)
				require.Equal(t, testCase.FileNumExpected, len(files))

				for _, fileName := range files {
					f, err := os.Open(fileName)
					require.NoError(t, err)
					err = f.Close()
					require.NoError(t, err)
				}
			})
	}

}

/*
here used random invalid path
*/
func Test_UnpackArchive_Err_NoArchive(t *testing.T) {
	archivePath := t.TempDir() + "no_such_archive.tar.gz"

	_, err := os.Open(archivePath)
	if err == nil {
		err = os.Remove(archivePath)
		require.NoError(t, err)
	}
	_, _, err = UnpackArchive(archivePath)
	require.Error(t, err)
}

func TestUnpackArchiveCleansUpAfterCorruption(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)
	input := makeTarGz(t, map[string]int{"job.log": 4})
	data, err := os.ReadFile(input)
	require.NoError(t, err)
	zr, err := gzip.NewReader(bytes.NewReader(data))
	require.NoError(t, err)
	tarData, err := io.ReadAll(zr)
	require.NoError(t, err)
	require.NoError(t, zr.Close())
	var truncated bytes.Buffer
	zw := gzip.NewWriter(&truncated)
	_, err = zw.Write(tarData[:514])
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	data[len(data)-8] ^= 1

	archives := map[string][]byte{"bad gzip checksum": data, "truncated tar entry": truncated.Bytes()}
	for name, content := range archives {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(input, content, 0600))
			_, _, err := UnpackArchive(input)
			require.Error(t, err)
			leftovers, err := filepath.Glob(filepath.Join(tempDir, DestPath+"*"))
			require.NoError(t, err)
			require.Empty(t, leftovers)
		})
	}
}

func TestUnpackArchiveUsesPrivateModesAndReturnsEachFileOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.tar.gz")
	file, err := os.Create(path)
	require.NoError(t, err)
	gw := gzip.NewWriter(file)
	tw := tar.NewWriter(gw)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "logs/", Typeflag: tar.TypeDir, Mode: 0555}))
	for _, entry := range []struct{ name, content string }{
		{"logs/job.log", "first\n"},
		{"./logs/job.log", "second\n"},
	} {
		require.NoError(t, tw.WriteHeader(&tar.Header{
			Name: entry.name, Typeflag: tar.TypeReg, Mode: 0444, Size: int64(len(entry.content)),
		}))
		_, err := io.WriteString(tw, entry.content)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gw.Close())
	require.NoError(t, file.Close())

	root, files, err := UnpackArchive(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(root)) })
	require.Equal(t, []string{filepath.Join(root, "logs", "job.log")}, files)
	content, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.Equal(t, "second\n", string(content))
}

func TestProcessTarHeaderRejectsNonLocalNames(t *testing.T) {
	header := &tar.Header{Name: "/", Typeflag: tar.TypeDir}
	_, err := processTarHeader(t.TempDir(), header, nil)
	require.ErrorIs(t, err, ErrInvalidPath)
}

const (
	// Maximum number of lines written per Write call
	maxLinesPerWrite = 1000
)

// Log line templates
var logLinePatterns = []string{
	"INFO ok %d\n",
	"ERROR boom %d\n",
	"WARN slow %d\n",
}

// help func for creating temp archives
// files: file name in archive -> number of log lines
func makeTarGz(t *testing.T, files map[string]int) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.tar.gz")
	out, err := os.Create(path)
	require.NoError(t, err)
	defer out.Close()

	gw := gzip.NewWriter(out)
	defer gw.Close()

	tw := tar.NewWriter(gw)
	defer tw.Close()

	for name, lineNum := range files {
		chunks := makeContentChunks(lineNum)

		size := 0
		for _, chunk := range chunks {
			size += len(chunk)
		}

		hdr := &tar.Header{
			Name: name,
			Mode: 0o644,
			Size: int64(size),
		}
		require.NoError(t, tw.WriteHeader(hdr))

		for _, chunk := range chunks {
			_, err := tw.Write([]byte(chunk))
			require.NoError(t, err)
		}
	}

	return path
}

// makeContentChunks generates lineNum lines in chunks of up to maxLinesPerWrite lines
func makeContentChunks(lineNum int) []string {
	chunks := make([]string, 0, lineNum/maxLinesPerWrite+1)
	var sb strings.Builder

	for start := 0; start < lineNum; start += maxLinesPerWrite {
		end := min(start+maxLinesPerWrite, lineNum)

		sb.Reset()
		for i := start; i < end; i++ {
			sb.WriteString(fmt.Sprintf(logLinePatterns[i%len(logLinePatterns)], i))
		}
		chunks = append(chunks, sb.String())
	}

	return chunks
}
