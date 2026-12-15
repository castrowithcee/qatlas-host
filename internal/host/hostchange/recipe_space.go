package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// freeBytes is the free space of the file system that holds dir, or of its nearest parent that exists: the folder
// of a tool is not there before its packages are. Tests replace it.
var freeBytes = func(dir string) (int64, error) {
	for {
		if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) || dir == "/" {
			break
		}
		dir = filepath.Dir(dir)
	}
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// spacePart refuses, before anything changes, a setting whose data could take more than half of the free space. It
// is a check without a trace, so the journal knows it as one.
func spacePart(s recipe.Space, values map[string]string) recipePart {
	return recipePart{partVerify, Plan{Capture: func(context.Context) (json.RawMessage, error) {
		need, err := s.Needed(values)
		if err != nil {
			return nil, Argf("the setting %s: %v", s.Setting, err)
		}
		free, err := freeBytes(s.Dir)
		if err != nil {
			return nil, Refusef("the free space of %s cannot be read: %v", s.Dir, err)
		}
		if need > free/2 {
			return nil, Refusef("%s=%s could take about %d MB in %s, more than half of the %d MB free there: choose a shorter %s or free some space",
				s.Setting, values[s.Setting], need>>20, s.Dir, free>>20, s.Setting)
		}
		return json.RawMessage("{}"), nil
	}}}
}
