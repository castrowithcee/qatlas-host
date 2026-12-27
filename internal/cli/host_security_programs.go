package cli

import (
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// securityRows are the rows of host security show: the open suspicions and findings first, then the anomalies.
func securityRows(res control.HostSecurityResult) []output.Row {
	rows := []output.Row{}
	for _, x := range res.Suspicions {
		rows = append(rows, output.Row{"id": x.ID, "time": x.Time.UTC().Format(time.RFC3339), "kind": "break-in-suspicion",
			"user": x.User, "address": x.Address, "detail": x.Reason, "count": x.Failures, "known": false})
		rows = append(rows, countermeasureRows(x)...)
	}
	for _, x := range res.Findings {
		rows = append(rows, findingRow(x))
	}
	rows = append(rows, programRows(res)...)
	rows = append(rows, fileRows(res)...)
	for _, a := range res.Anomalies {
		rows = append(rows, output.Row{"id": a.ID, "time": a.Time.UTC().Format(time.RFC3339), "kind": a.Kind, "user": a.User,
			"address": a.Address, "detail": a.Detail, "count": a.Count, "known": a.Known})
	}
	return rows
}

// programRows are the rows of host security show for the programs that differ from their packages, behind one row on the
// last comparison.
func programRows(res control.HostSecurityResult) []output.Row {
	var rows []output.Row
	row := func(id int64, at time.Time, kind, detail string, count int) {
		stamp := ""
		if !at.IsZero() {
			stamp = at.UTC().Format(time.RFC3339)
		}
		rows = append(rows, output.Row{"id": id, "time": stamp, "kind": kind, "user": "", "address": "", "detail": detail,
			"count": count, "known": false})
	}
	if c := res.ProgramCheck; c != nil {
		at := c.Finished
		if at.IsZero() {
			at = c.Started
		}
		row(0, at, "program-check", programCheckText(*c), c.Compared)
	}
	for _, x := range res.Programs {
		detail := x.Path + " (package " + x.Package + ")"
		if x.Package == "" {
			detail = x.Path + " (package no longer installed)"
		}
		if x.Gone {
			detail += " (differs no longer)"
		}
		row(x.ID, x.Time, "program-changed", detail, 0)
	}
	return rows
}

// programCheckText says how the last comparison went and how old it is.
func programCheckText(c control.HostProgramCheck) string {
	switch {
	case c.Unreadable:
		return "the result of the last comparison cannot be read, see the log of the host service"
	case c.Outcome == "":
		return "no comparison yet; start one with sudo qhost host security check"
	}
	text := c.Outcome
	if c.Reason != "" {
		text += " (" + c.Reason + ")"
	}
	text += ", " + strconv.FormatInt(c.AgeSeconds/3600, 10) + " hours ago"
	if c.Stale {
		text += ", too old: the daily run is missing, see systemctl status qhost-program-check.timer"
	}
	return text
}
