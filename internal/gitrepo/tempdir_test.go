package gitrepo

import (
	"path/filepath"
	"testing"
)

// isolateTempDir gives the test its own TMPDIR and fails it when a directory matching pattern is left there at
// its end. Other packages and test runs sharing the system temporary directory cannot disturb the check.
func isolateTempDir(t *testing.T, pattern string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	// Registered after the removal of dir, so it runs before it.
	t.Cleanup(func() {
		if left, _ := filepath.Glob(filepath.Join(dir, pattern)); len(left) > 0 {
			t.Errorf("temporary directories left: %v", left)
		}
	})
}
