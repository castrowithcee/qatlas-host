package profile

import (
	"os"
	"path/filepath"
)

// Assigned lists the layers that have a profile in dir, from the lowest to the highest. A missing folder is a host
// without assignment.
func Assigned(dir string) []Layer {
	var out []Layer
	for _, l := range Layers {
		if _, err := os.Lstat(filepath.Join(dir, l.File())); err == nil {
			out = append(out, l)
		}
	}
	return out
}
