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

/*
first string - temp dir

second []string - paths to all files in archive

third error - error while executing unpacking

can throw panic if temp dir creating went wrong
*/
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

	//creating temp dir
	tempDir, err := os.MkdirTemp("", DestPath)
	if err != nil {
		return "", nil, err
	}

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
	defer outFile.Close()

	buffer := make([]byte, BufferSizeInBytes)
	for {
		nIn, err := tr.Read(buffer)
		if nIn > 0 {
			if _, err := outFile.Write(buffer[:nIn]); err != nil {
				return err
			}
		} else if err != nil && err != io.EOF {
			return err
		} else if err == io.EOF {
			break
		}
	}

	return nil
}
