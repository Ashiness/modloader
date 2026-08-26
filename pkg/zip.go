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

	if err = os.MkdirAll(dstOverrides, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create directory %s: %w", dstOverrides, err)
	}

	readFiles := make(map[string][]byte)

	for _, f := range r.File {
		if f.FileInfo() == nil {
			return nil, fmt.Errorf("corrupted zip entry: %s has nil FileInfo", f.Name)
		}

		fname := filepath.ToSlash(f.Name)

		if isInsideOverrides(fname) {
			relPath, err := pathInsideOverrides(fname)
			if err != nil {
				return nil, err
			}

			targetPath, err := safeJoin(dstOverrides, relPath)
			if err != nil {
				return nil, fmt.Errorf("unsafe file path in archive %s: %w", f.Name, err)
			}

			if f.FileInfo().IsDir() {
				if err := os.MkdirAll(targetPath, 0o755); err != nil {
					return nil, fmt.Errorf("failed to create directory %s: %w", targetPath, err)
				}
				continue
			}

			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return nil, fmt.Errorf("failed to create directory %s: %w", filepath.Dir(targetPath), err)
			}

			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("failed to open archived file %s: %w", f.Name, err)
			}
			defer rc.Close()

			outFile, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
			if err != nil {
				return nil, fmt.Errorf("failed to create target file %s: %w", targetPath, err)
			}
			defer outFile.Close()

			if _, err := io.Copy(outFile, rc); err != nil {
				os.Remove(targetPath)
				return nil, fmt.Errorf("failed to copy file %s: %w", f.Name, err)
			}
		}

		if f.FileInfo().IsDir() {
			continue
		}
		if base := filepath.Base(fname); targetSet[base] {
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

func safeJoin(base, rel string) (string, error) {
	base = filepath.Clean(base)
	rel = filepath.Clean(rel)

	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid relative path: %s", rel)
	}

	full := filepath.Join(base, rel)
	relFromBase, err := filepath.Rel(base, full)
	if err != nil {
		return "", err
	}
	if relFromBase == ".." || strings.HasPrefix(relFromBase, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path escapes base directory: %s", rel)
	}
	return full, nil
}

func isInsideOverrides(path string) bool {
	clean := filepath.ToSlash(path)
	clean = strings.TrimPrefix(clean, "/")

	return clean == "overrides" || strings.HasPrefix(clean, "overrides/")
}

func pathInsideOverrides(path string) (string, error) {
	clean := filepath.ToSlash(path)
	clean = strings.TrimPrefix(clean, "/")

	if clean == "overrides" {
		return ".", nil
	}
	const prefix = "overrides/"
	if strings.HasPrefix(clean, prefix) {
		after := strings.TrimPrefix(clean, prefix)
		if after == "" {
			return ".", nil
		}
		return after, nil
	}
	return "", fmt.Errorf("path %s is not inside overrides", path)
}
