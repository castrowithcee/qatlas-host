package hostrestore

import (
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Checks are the entries of a step whose action checked its snapshot. What is left out unless chosen says how to add it;
// what stays out is listed as unusable.
func Checks(found []hostchange.RestoreCheck) []Entry {
	out := make([]Entry, 0, len(found))
	for _, c := range found {
		// The ID is the argument of the action, so a name that would need a mask is one that no restore takes.
		id := backupcompare.Mask(c.ID)
		e := Entry{ID: id, Kind: c.Kind, Name: backupcompare.Mask(c.Name), State: New, Selected: !c.Off}
		notes := c.Notes
		if c.Off {
			notes = append([]string{"left out by default: add it with --add " + id}, notes...)
		}
		e.Reason = maskWords(strings.Join(notes, "; "))
		switch {
		case id != c.ID:
			e.State, e.Selected, e.Reason = Unusable, false, "its name is too long or not printable"
		case c.Problem != "":
			e.State, e.Selected, e.Reason = Unusable, false, maskWords(c.Problem)
		case c.Present:
			e.State, e.Selected = Present, false
		}
		out = append(out, e)
	}
	return out
}

// maskWords masks each word of a text on its own: names in it are foreign, and the text itself is not cut.
func maskWords(s string) string {
	words := strings.Fields(s)
	for i := range words {
		words[i] = backupcompare.Mask(words[i])
	}
	return strings.Join(words, " ")
}
