package routes

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// ListRel is the list file below the stack root. The folder starts with a dot, so the deploy service does not read it
// as a stack.
const ListRel = ".qhost/routes.json"

// maxFileBytes bounds the list file that is read; MaxRoutes of the longest names fit into it.
const maxFileBytes = 4 << 20

// ReadFile returns the content of the list file, nil when it is not there. A link or a file that is not plain
// is refused, so that root never reads where somebody else pointed.
func ReadFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a plain file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err == nil && len(data) > maxFileBytes {
		err = fmt.Errorf("%s is too large", path)
	}
	return data, err
}

// WriteFile replaces the list file with the list in one rename, and creates its folder when it is missing.
func WriteFile(path string, l List) error {
	content, err := l.Encode()
	if err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a plain file", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeAtomic(path, content)
}

// RemoveFile removes the list file; one that is not there is no error.
func RemoveFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
