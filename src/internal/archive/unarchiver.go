package archive

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const (
	DestPath = "logq_archive"
	// Use a 2 MiB buffer when copying file contents
	BufferSizeInBytes = 1024 * 1024 * 2
)

var (
	ErrInvalidPath = errors.New("Invalid path")
)

// UnpackArchive extracts regular files into a temporary directory owned by the caller
func UnpackArchive(archiveName string) (string, []string, error) {
	filesNames := make([]string, 0, 4)
	seen := make(map[string]bool)
	file, err := os.Open(archiveName)
	if err != nil {
		return "", nil, err
	}
	defer file.Close()

	gzr, err := gzip.NewReader(file)
	if err != nil {
		return "", nil, err
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)

	tempDir, err := os.MkdirTemp("", DestPath)
	if err != nil {
		return "", nil, err
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(tempDir)
		}
	}()

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", nil, err
		}

		targetPathRes, err := processTarHeader(tempDir, header, tr)
		if err != nil {
			return "", nil, err
		}

		if targetPathRes != nil && !seen[*targetPathRes] {
			filesNames = append(filesNames, *targetPathRes)
			seen[*targetPathRes] = true
		}
	}

	// The tar reader may reach its end marker before gzip validates the checksum
	if _, err := io.Copy(io.Discard, gzr); err != nil {
		return "", nil, err
	}
	complete = true
	return tempDir, filesNames, nil
}

func processTarHeader(destPath string,
	header *tar.Header,
	tr *tar.Reader) (*string, error) {
	if header.Typeflag != tar.TypeDir && header.Typeflag != tar.TypeReg {
		return nil, nil
	}
	if !filepath.IsLocal(header.Name) || !ValidatePath(header.Name) {
		return nil, ErrInvalidPath
	}
	targetPath := filepath.Join(destPath, header.Name)

	// These are temporary copies for analysis, so use private, writable directories
	if header.Typeflag == tar.TypeDir {
		return nil, os.MkdirAll(targetPath, 0700)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0700); err != nil {
		return nil, err
	}
	if err := writeTarFile(targetPath, tr); err != nil {
		return nil, err
	}
	return &targetPath, nil
}

func writeTarFile(targetPath string, tr *tar.Reader) error {
	outFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	_, err = io.CopyBuffer(outFile, tr, make([]byte, BufferSizeInBytes))
	return errors.Join(err, outFile.Close())
}
