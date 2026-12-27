package filecheck

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
)

const (
	// maxOpen bounds the open changes that are kept by name.
	maxOpen = 100000
	// maxGroups is how many groups there are at most, but for changes in that many folders at the root of the host: folders
	// are put together until it fits. maxNamed bounds the files that are named for each group.
	maxGroups = 40
	maxNamed  = 20
)

// openGroup is the number of a group with exactly these members.
type openGroup struct {
	ID      int64  `json:"id"`
	Folder  string `json:"folder"`
	Kind    Kind   `json:"kind"`
	Members string `json:"members"`
}

// grouped are the open changes of one kind below one folder.
type grouped struct {
	folder string
	kind   Kind
	files  []openFile
}

func realPath(key string) string {
	p, err := url.PathUnescape(key)
	if err != nil {
		return key
	}
	return p
}

// group puts the open changes together by folder and kind, with as few parts of the path as it takes.
func group(files []openFile) []grouped {
	type at struct {
		folder string
		kind   Kind
	}
	for depth := 16; ; depth-- {
		groups := map[at][]openFile{}
		for _, f := range files {
			k := at{cut(path.Dir(realPath(f.Key)), depth), f.Kind}
			groups[k] = append(groups[k], f)
		}
		if len(groups) > maxGroups && depth > 1 {
			continue
		}
		out := make([]grouped, 0, len(groups))
		for k, list := range groups {
			slices.SortFunc(list, func(a, b openFile) int { return strings.Compare(a.Key, b.Key) })
			out = append(out, grouped{k.folder, k.kind, list})
		}
		slices.SortFunc(out, func(a, b grouped) int {
			return cmp.Or(strings.Compare(a.folder, b.folder), strings.Compare(string(a.kind), string(b.kind)))
		})
		return out
	}
}

// cut keeps the first depth parts of a folder.
func cut(folder string, depth int) string {
	parts := strings.Split(strings.TrimPrefix(folder, "/"), "/")
	return "/" + strings.Join(parts[:min(depth, len(parts))], "/")
}

func (g grouped) members() string {
	h := sha256.New()
	for _, f := range g.files {
		fmt.Fprintf(h, "%d\n", f.ID)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// number gives each group its number, the one from before when it holds the same changes.
func (o *openState) number() []Group {
	before := o.Groups
	o.Groups = nil
	var out []Group
	for _, g := range group(o.Files) {
		now := openGroup{Folder: g.folder, Kind: g.kind, Members: g.members()}
		if i := slices.IndexFunc(before, func(b openGroup) bool {
			return b.Folder == now.Folder && b.Kind == now.Kind && b.Members == now.Members
		}); i >= 0 {
			now.ID = before[i].ID
		} else {
			o.Last++
			now.ID = o.Last
		}
		o.Groups = append(o.Groups, now)
		out = append(out, g.report(now.ID, o.Run))
	}
	return out
}

func (g grouped) report(id int64, run time.Time) Group {
	r := Group{ID: id, Folder: persistence.Mask(g.folder), Kind: g.kind, Count: len(g.files)}
	for _, f := range g.files {
		if f.Since.Equal(run) {
			r.New++
		}
		if f.Since.After(r.Since) {
			r.Since = f.Since
		}
		r.LastFile = max(r.LastFile, f.ID)
	}
	// The new ones first, since they are what a message is about.
	list := slices.Clone(g.files)
	slices.SortStableFunc(list, func(a, b openFile) int { return b.Since.Compare(a.Since) })
	for _, f := range list[:min(len(list), maxNamed)] {
		r.Files = append(r.Files, File{ID: f.ID, Path: persistence.Mask(realPath(f.Key)), Since: f.Since})
	}
	return r
}
