package pkg

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func Unzip(src, dstOverrides string, targetFiles []string) (map[string][]byte, error) {
	targetSet := make(map[string]bool, len(targetFiles))
	for _, name := range targetFiles {
		targetSet[filepath.Base(name)] = true
	}

	r, err := zip.OpenReader(src)
	if err != nil {
		return nil, fmt.Errorf("failed to open zip: %w", err)
	}
	defer r.Close()

	if err = os.MkdirAll(dstOverrides, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory %s: %w", dstOverrides, err)
	}

	readFiles := make(map[string][]byte)

	for _, f := range r.File {
		fname := filepath.ToSlash(f.Name)

		if isInsideOverrides(fname) {
			relPath, err := pathInsideOverrides(fname)
			if err != nil {
				return nil, err
			}

			targetPath := filepath.Join(dstOverrides, relPath)
			cleanDst := filepath.Clean(dstOverrides)
			if !strings.HasPrefix(targetPath, cleanDst+string(os.PathSeparator)) {
				return nil, fmt.Errorf("unsafe file path: %s", f.Name)
			}

			if f.FileInfo().IsDir() {
				if err = os.MkdirAll(targetPath, f.Mode()); err != nil {
					return nil, fmt.Errorf("failed to create directory %s: %w", targetPath, err)
				}
				continue
			}

			if err = os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
				return nil, fmt.Errorf("failed to create directory %s: %w", targetPath, err)
			}

			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("failed to open file %s: %w", f.Name, err)
			}

			outFile, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
			if err != nil {
				rc.Close()
				return nil, fmt.Errorf("failed to open file %s: %w", f.Name, err)
			}

			_, err = io.Copy(outFile, rc)

			rc.Close()
			outFile.Close()

			if err != nil {
				return nil, fmt.Errorf("failed to copy file %s: %w", f.Name, err)
			}
		}

		if f.FileInfo().IsDir() {
			continue
		}

		baseName := filepath.Base(fname)

		if targetSet[baseName] {
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("failed to open file %s: %w", f.Name, err)
			}

			data, err := io.ReadAll(rc)
			rc.Close()

			if err != nil {
				return nil, fmt.Errorf("failed to read file %s: %w", f.Name, err)
			}

			readFiles[f.Name] = data
		}
	}

	return readFiles, nil
}

func isInsideOverrides(path string) bool {
	clean := filepath.ToSlash(filepath.Clean(path))
	return clean == "overrides" || strings.HasPrefix(clean, "overrides/") || strings.HasPrefix(clean, "/overrides/")
}

func pathInsideOverrides(path string) (string, error) {
	clean := filepath.ToSlash(filepath.Clean(path))

	if idx := strings.Index(clean, "/overrides/"); idx != -1 {
		after := clean[idx+len("/overrides/"):]
		if after == "" {
			return ".", nil
		}
		return after, nil
	}

	if strings.HasPrefix(clean, "overrides/") {
		after := clean[len("overrides/"):]
		if after == "" {
			return ".", nil
		}
		return after, nil
	}

	if clean == "overrides" {
		return ".", nil
	}

	return "", fmt.Errorf("path %s is not inside of overrides", path)
}
