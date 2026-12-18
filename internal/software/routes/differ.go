package routes

import (
	"os"
	"path/filepath"
	"strings"
)

// Differing returns the names of the files in dir with the mark of qhost that are not what Sync would leave there for l:
// changed by hand, or for a route that is not in the list. It changes nothing, and what it cannot read or render it
// leaves out.
func (f Format) Differing(dir string, l List, gateway Gateway) []string {
	want := map[string][]byte{}
	unknown := map[string]bool{}
	for _, r := range l.Routes {
		content, err := f.Render(r, gateway)
		want[f.FileName(r.Domain)], unknown[f.FileName(r.Domain)] = content, err != nil
	}
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		n := e.Name()
		path := filepath.Join(dir, n)
		if !strings.HasPrefix(n, filePrefix) || !strings.HasSuffix(n, f.Suffix) || !e.Type().IsRegular() || !hasMarker(path) {
			continue
		}
		if content, wanted := want[n]; !unknown[n] && !(wanted && sameFile(path, content)) {
			out = append(out, n)
		}
	}
	return out
}

// OverrideDiffers is Differing for the file of SyncOverride.
func OverrideDiffers(dir, service string, l List) bool {
	path := filepath.Join(dir, OverrideFile)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !hasMarker(path) {
		return false
	}
	stacks := l.Stacks()
	return len(stacks) == 0 || !sameFile(path, RenderOverride(service, stacks))
}
