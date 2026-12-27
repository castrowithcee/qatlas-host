package cli

import (
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// fileRows are the rows of host security show for the changed system files, behind one row on the last look for them: a
// row for each group and one for each file it names.
func fileRows(res control.HostSecurityResult) []output.Row {
	c := res.FileCheck
	if c == nil {
		return nil
	}
	var rows []output.Row
	row := func(id any, at time.Time, kind, detail string, count int) {
		stamp := ""
		if !at.IsZero() {
			stamp = at.UTC().Format(time.RFC3339)
		}
		rows = append(rows, output.Row{"id": id, "time": stamp, "kind": kind, "user": "", "address": "", "detail": detail,
			"count": count, "known": false})
	}
	at := c.Finished
	if at.IsZero() {
		at = c.Started
	}
	row(0, at, "file-check", fileCheckText(*c), c.Compared)
	const kind = "system-files-changed"
	for _, g := range res.FileGroups {
		detail := g.Folder + ": " + strconv.Itoa(g.Count) + " " + g.Kind
		if len(g.Files) < g.Count {
			detail += ", the first " + strconv.Itoa(len(g.Files)) + " follow"
		}
		row(g.ID, g.Since, kind, detail, g.Count)
		for _, f := range g.Files {
			row(f.ID, f.Since, kind, f.Path+" ("+g.Kind+")", 1)
		}
	}
	return rows
}

// fileCheckText says how the last look went and how old it is.
func fileCheckText(c control.HostFileCheck) string {
	switch {
	case c.Unreadable:
		return "the result of the last look for changed system files cannot be read, see the log of the host service"
	case c.Outcome == "":
		return "no look for changed system files yet; start one with sudo qhost host security check-files"
	}
	text := c.Outcome
	if c.Reason != "" {
		text += " (" + c.Reason + ")"
	}
	text += ", " + strconv.FormatInt(c.AgeSeconds/3600, 10) + " hours ago"
	if c.Outcome != "failed" {
		text += ", " + strconv.Itoa(c.Explained) + " changes explained, " + strconv.Itoa(c.Open) + " open"
	}
	if c.Reason == "stored-state" {
		text += "; to begin anew, delete the folder /var/lib/qhost-aide and start sudo qhost host security check-files"
	}
	if c.Stale {
		text += ", too old: the daily run is missing, see systemctl status qhost-file-check.timer"
	}
	return text
}
