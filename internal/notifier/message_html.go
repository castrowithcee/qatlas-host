package notifier

import (
	_ "embed"
	"html/template"
	"strings"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
)

//go:embed message_html.tmpl
var htmlSource string

var htmlTemplate = template.Must(template.New("message").Parse(htmlSource))

// maxHTML is the size the HTML part may have. It is half the limit of the kit, which redacts the HTML before it
// checks the size and then refuses the whole message instead of cutting it.
const maxHTML = kitnotify.MaxHTML / 2

type htmlRow struct{ Subject, State, Time, Host string }

type htmlData struct {
	Title   string
	Rows    []htmlRow
	More    int
	Note    string
	Details string
	// Sections are headed lists below the table; a report has them and no rows.
	Sections []htmlSection
}

// renderHTML fills the template. It returns "" when that fails or the result is too large, so the message goes
// out as text only. Every value is escaped by html/template.
func renderHTML(d htmlData) string {
	var b strings.Builder
	if err := htmlTemplate.Execute(&b, d); err != nil || b.Len() > maxHTML {
		return ""
	}
	return b.String()
}

// htmlRows are the rows of the table for the events, with host in each.
func htmlRows(ps []pending, host string) []htmlRow {
	var rows []htmlRow
	for _, p := range ps {
		rows = append(rows, htmlRow{cell(subjectOf(p.ev).String()), cell(stateOf(p.ev)), utc(p.at), cell(host)})
	}
	return rows
}

// digestHTML is the HTML version of a digest: the rows the text shows, the count of the rest and the note on
// the settled events.
func digestHTML(m kitnotify.Message, ps []pending, shown, settled int, host string) string {
	d := htmlData{Title: m.Subject, Rows: htmlRows(ps[:shown], host), More: len(ps) - shown}
	if settled > 0 {
		d.Note = settledNote(settled)
	}
	return renderHTML(d)
}

// eventHTML is the HTML version of a single event: one row, and the text of the message below it.
func eventHTML(m kitnotify.Message, p pending, host string) string {
	return renderHTML(htmlData{Title: m.Subject, Rows: htmlRows([]pending{p}, host), Details: m.Text})
}
