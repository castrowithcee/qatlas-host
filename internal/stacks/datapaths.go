package stacks

import (
	"errors"
	"fmt"
	"io/fs"
)

// DataPaths lists the paths below the stack folder dir that hold data and stay as they are: <stack>/data and the
// sources of the bind mounts of every stack. A folder without stacks has none. It fails when a stack cannot be
// read, because its bind mounts are not known then.
func DataPaths(dir string) ([]string, error) {
	list, err := Load(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var keep []string
	for _, st := range list {
		if st.Err != nil {
			return nil, fmt.Errorf("stack %s cannot be read: %w", st.Name, st.Err)
		}
		keep = append(keep, st.RepoPath("data"))
		for _, bm := range st.BindMounts {
			keep = append(keep, st.RepoPath(bm))
		}
	}
	return keep, nil
}
