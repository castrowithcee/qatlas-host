package notifier

import (
	_ "embed"
	"html/template"
	"strings"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/displayname"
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

	// The own look, see htmlLook; Rule is the color of the lines under the table head.
	Rule, Accent, Alt, Footer string
	LogoSrc                   template.URL
}

// htmlLook is the own look of an email channel in its HTML. Logo tells that the message carries the logo as an
// image with the ID LogoID; the template refers to it as cid: only, so nothing outside the email is loaded.
type htmlLook struct {
	Accent, Name, Footer string
	Logo                 bool
}

// lookOf is the look of the channel; logo is true when the message carries the logo.
func lookOf(c Channel, logo bool) htmlLook {
	return htmlLook{Accent: c.AccentColor, Name: c.SenderName, Footer: c.Footer, Logo: logo}
}

// renderHTML fills the template. It returns "" when that fails or the result is too large, so the message goes
// out as text only. Every value is escaped by html/template.
func renderHTML(d htmlData, l htmlLook) string {
	d.Rule, d.Accent, d.Alt, d.Footer = "#888888", l.Accent, l.Name, l.Footer
	if l.Accent != "" {
		d.Rule = l.Accent
	}
	if l.Logo {
		// A constant of the program, so the template may use it as an address.
		d.LogoSrc = template.URL("cid:" + LogoID)
	}
	var b strings.Builder
	if err := htmlTemplate.Execute(&b, d); err != nil || b.Len() > maxHTML {
		return ""
	}
	return b.String()
}

// htmlRows are the rows of the table for the events, with host in each: the display name with the host name, or
// the host name alone.
func htmlRows(ps []pending, host, name string) []htmlRow {
	var rows []htmlRow
	for _, p := range ps {
		rows = append(rows, htmlRow{cell(subjectOf(p.ev).String()), cell(stateOf(p.ev)), utc(p.at), cell(displayname.Label(name, host))})
	}
	return rows
}

// digestHTML is the HTML version of a digest: the rows the text shows, the count of the rest and the note on
// the settled events.
func digestHTML(m kitnotify.Message, ps []pending, shown, settled int, host, name string, l htmlLook) string {
	d := htmlData{Title: m.Subject, Rows: htmlRows(ps[:shown], host, name), More: len(ps) - shown}
	if settled > 0 {
		d.Note = settledNote(settled)
	}
	return renderHTML(d, l)
}

// eventHTML is the HTML version of a single event: one row, and the text of the message below it.
func eventHTML(m kitnotify.Message, p pending, host, name string, l htmlLook) string {
	return renderHTML(htmlData{Title: m.Subject, Rows: htmlRows([]pending{p}, host, name), Details: m.Text}, l)
}

// withLook gives an email of a channel with an own look its HTML version and the logo, and leaves any other message
// as it is. logo is nil when the channel has none or it cannot be used; the message then goes out without it. A
// logo is only sent with HTML that shows it.
func withLook(c Channel, m kitnotify.Message, logo []byte) kitnotify.Message {
	if c.Type != TypeSMTP || !c.hasLook() {
		return m
	}
	m.HTML = renderHTML(htmlData{Title: m.Subject, Details: m.Text}, lookOf(c, len(logo) > 0))
	if m.HTML != "" && len(logo) > 0 {
		m.Images = []kitnotify.Image{{ID: LogoID, Data: logo}}
	}
	return m
}

// TestMessageFor is TestMessage for the channel: an email of a channel with an own look carries it, so the operator
// sees the result. logo comes from Logos.For.
func TestMessageFor(c Channel, logo []byte) kitnotify.Message {
	return withLook(c, TestMessage(), logo)
}
