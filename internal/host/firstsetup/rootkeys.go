package firstsetup

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

const (
	rootKeysPath = "/root/.ssh/authorized_keys"
	maxKeysBytes = 1 << 20
)

// RootKeys lists the keys in the authorized_keys of root, for the person to choose from. A line that user.add-key
// would refuse, such as one with options, is counted in skipped and not offered. A missing file is no keys. root is
// put in front of the path; empty is the real root.
func RootKeys(root string) (keys []hostchange.Key, skipped int, err error) {
	path := filepath.Join(root, rootKeysPath)
	// A link could point a root-owned read at any file.
	if info, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	} else if err != nil {
		return nil, 0, err
	} else if !info.Mode().IsRegular() {
		return nil, 0, errors.New(rootKeysPath + " is not a plain file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, maxKeysBytes))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, err := hostchange.ParseKey(line); err != nil {
			skipped++
		} else {
			keys = append(keys, k)
		}
	}
	return keys, skipped, sc.Err()
}
