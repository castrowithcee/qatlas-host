// Package updategroup folds the per-image update results of one stack into one entry per version variable,
// the form the command line and the terminal interface show.
package updategroup

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/updates"
)

// Row is the result of one variable, with the images that share it, in the order of the entries.
type Row struct {
	control.UpdateInfo
	Images []string
	failed string // the image whose own error the row shows
}

// Merge joins the entries of one variable that carry the same result. An entry with another current value
// stays apart, as the images then have different defaults. When the check failed, the row shows the error of
// the image that failed, led by that image, not the follow-up text of its peers.
func Merge(items []control.UpdateInfo) []Row {
	var rows []Row
	for _, it := range items {
		i := slices.IndexFunc(rows, func(r Row) bool { return same(r.UpdateInfo, it) })
		if i < 0 {
			rows = append(rows, Row{UpdateInfo: it, Images: []string{it.Image}})
			i = len(rows) - 1
		} else {
			rows[i].Images = append(rows[i].Images, it.Image)
		}
		if it.Status == "error" && it.Error != updates.TextPeerFailed && rows[i].failed == "" {
			rows[i].Error, rows[i].failed = it.Error, it.Image
		}
	}
	for i := range rows {
		if r := &rows[i]; len(r.Images) > 1 && r.failed != "" {
			r.Error = r.failed + ": " + r.Error
		}
	}
	return rows
}

func same(a, b control.UpdateInfo) bool {
	if a.Variable != b.Variable || a.Status != b.Status || a.Current != b.Current ||
		a.Selected != b.Selected || a.Next != b.Next || a.MajorAvailable != b.MajorAvailable {
		return false
	}
	return a.Status == "error" || a.Error == b.Error
}

// Groups joins the rows of one update group that carry the same result into one row: Variable lists the
// variables joined by commas, Images the images of all of them. Rows without a group, and rows of a group
// with another result (the variables then differ in their current version), stay as they are.
func Groups(rows []Row) []Row {
	var out []Row
	for _, r := range rows {
		i := -1
		if r.Group != "" {
			i = slices.IndexFunc(out, func(o Row) bool { return o.Group == r.Group && sameResult(o.UpdateInfo, r.UpdateInfo) })
		}
		if i < 0 {
			out = append(out, r)
			continue
		}
		if r.Status == "error" && out[i].Error == updates.TextPeerFailed {
			out[i].Error = r.Error // the variable that failed itself says why, not its peers
		}
		out[i].Variable += "," + r.Variable
		out[i].Images = append(slices.Clone(out[i].Images), r.Images...)
	}
	return out
}

func sameResult(a, b control.UpdateInfo) bool {
	a.Variable, a.Image, b.Variable, b.Image = "", "", "", ""
	if a.Status == "error" && b.Status == "error" {
		a.Error, b.Error = "", ""
	}
	return a == b
}
