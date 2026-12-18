package notifier

import (
	"strconv"
	"strings"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
)

const assessHint = "Run 'qhost security assess' on the host, or open the Security page in qhost, to see the details and how to fix it. " +
	"qhost changes nothing by itself: a fix that needs root is only proposed, and you decide."

// securityFindingMessage writes the notification of a security-alert or security-finding event: what was found,
// why it counts and what to do. Without a finding it still says that something was found.
func securityFindingMessage(ev Event) (string, []string) {
	f := safeIssue(ev.Issue)
	if f == nil {
		f = &SecurityFinding{Subject: "unknown", Urgency: "note"}
	}
	kind, lead := "security finding", "A new security finding is open on this host"
	if ev.Type == EventSecurityAlert {
		kind, lead = "critical security finding", "A new critical security finding is open on this host"
	}
	text := []string{lead + ": " + f.Subject + "."}
	if f.Why != "" {
		text = append(text, "Why it matters: "+f.Why)
	}
	text = append(text, "What to do: "+assessHint)
	if f.Urgency == "note" {
		text = append(text, "A note asks for a look, not for a fix. If it is expected, you can accept the finding in qhost: accepted findings do not count and raise no alert.")
	}
	if f.ID != "" {
		text = append(text, "Finding: "+f.ID)
	}
	if !ev.Time.IsZero() {
		text = append(text, "Time: "+utc(ev.Time))
	}
	return "Host: " + kind + ": " + f.Subject, text
}

// securityReportMessage writes the notification of a security-report event as the text of reportSections.
func securityReportMessage(ev Event) (string, []string) {
	r := safeReport(ev.Report)
	if r == nil {
		return "Host: security report", []string{"No report data."}
	}
	text, _ := reportText(r, leadOf(ev))
	return reportSubject(r), []string{text}
}

func reportSubject(r *SecurityReport) string {
	return "Host: " + r.Period + " security report, score " + strconv.Itoa(r.Score) + " of 100"
}

// reportHTML is the HTML version of a report: the same sections as the text, each as a heading with a list.
func reportHTML(m kitnotify.Message, ev Event, l htmlLook) string {
	r := safeReport(ev.Report)
	if r == nil {
		return ""
	}
	_, secs := reportText(r, leadOf(ev))
	d := htmlData{Title: m.Subject, Sections: secs}
	if ev.DisplayName != "" {
		d.Note = hostLine(ev.DisplayName, ev.HostName)
	}
	return renderHTML(d, l)
}

// leadOf is the host line the message of ev starts with, empty without a display name.
func leadOf(ev Event) string {
	if ev.DisplayName == "" {
		return ""
	}
	return hostLine(ev.DisplayName, ev.HostName) + "\n"
}

// reportText is the text of the report and the sections it was made of, with the lists shortened until the text
// below the line lead fits the limit of the chat services.
func reportText(r *SecurityReport, lead string) (string, []htmlSection) {
	var text string
	var secs []htmlSection
	// The subject counts too, but only when a host line is there, so a report without a name is cut as before.
	subject := ""
	if lead != "" {
		subject = reportSubject(r)
	}
	for _, limit := range []int{maxReportList, 10, 5, 2, 0} {
		secs = reportSections(r, limit)
		text = sectionsText(secs)
		if textUnits(kitnotify.Message{Subject: subject, Text: lead + text}) <= kitnotify.MaxText-textMargin {
			break
		}
	}
	return text, secs
}

type htmlSection struct {
	Heading string
	Items   []string
}

func sectionsText(secs []htmlSection) string {
	var parts []string
	for _, s := range secs {
		lines := []string{s.Heading}
		for _, it := range s.Items {
			lines = append(lines, "- "+it)
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

// listed returns the first limit items and a line for the rest, which is more already left out plus the cut ones.
func listed(items []string, more, limit int) []string {
	if len(items) > limit {
		more += len(items) - limit
		items = items[:limit]
	}
	if more > 0 {
		items = append(items, "… and "+strconv.Itoa(more)+" more")
	}
	return items
}

func findingLines(list []SecurityFinding) []string {
	var out []string
	for _, f := range list {
		out = append(out, "["+f.Urgency+"] "+f.Subject)
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// reportSections lists what the report says, each list showing at most limit lines. The report is already safe.
func reportSections(r *SecurityReport, limit int) []htmlSection {
	days := "7 days"
	if r.Period == ReportDaily {
		days = "24 hours"
	}
	secs := []htmlSection{{Heading: "Security report for the last " + days + " (" + utc(r.From) + " to " + utc(r.To) + ")."}}
	score := htmlSection{Heading: "Score: " + strconv.Itoa(r.Score) + " of 100. The score is 100 when nothing needs attention."}
	if len(r.History) > 1 {
		var h []string
		for _, s := range r.History {
			h = append(h, strconv.Itoa(s))
		}
		score.Items = []string{"Score at the end of each period, oldest first: " + strings.Join(h, ", ")}
	}
	secs = append(secs, score)
	o := r.Open
	if o.Critical+o.Important+o.Note == 0 {
		secs = append(secs, htmlSection{Heading: "Open findings: none."})
	} else {
		secs = append(secs, htmlSection{Heading: "Open findings: " + plural(o.Critical, "critical", "critical") + ", " +
			plural(o.Important, "important", "important") + ", " + plural(o.Note, "note", "notes") + "."})
	}
	if len(r.New)+r.NewMore > 0 {
		secs = append(secs, htmlSection{Heading: "New findings in this period:", Items: listed(findingLines(r.New), r.NewMore, limit)})
	}
	if len(r.Fixed)+r.FixedMore > 0 {
		secs = append(secs, htmlSection{Heading: "Findings fixed in this period:", Items: listed(findingLines(r.Fixed), r.FixedMore, limit)})
	}
	secs = append(secs, anomalySections(r, limit)...)
	secs = append(secs, banSections(r, limit)...)
	if u := r.Updates; u != nil {
		line := "Updates waiting: " + strconv.Itoa(u.Pending) + ", of which " + strconv.Itoa(u.Security) + " fix security problems."
		if u.RebootRequired {
			line += " The host needs a restart to finish its updates."
		}
		secs = append(secs, htmlSection{Heading: line})
	}
	var notes []string
	if r.WithoutRoot {
		notes = append(notes, "The checks that need root were not made, so the score may miss problems: run 'sudo qhost security assess' to check what only root can read.")
	}
	notes = append(notes, r.Notes...)
	if len(notes) > 0 {
		secs = append(secs, htmlSection{Heading: "Notes:", Items: notes})
	}
	return append(secs, htmlSection{Heading: assessHint})
}

func anomalySections(r *SecurityReport, limit int) []htmlSection {
	total := 0
	var kinds []string
	for _, c := range r.Anomalies {
		total += c.Count
		label := states[c.Kind]
		if label == "" {
			label = c.Kind
		}
		kinds = append(kinds, strconv.Itoa(c.Count)+"x "+label)
	}
	if total == 0 {
		return []htmlSection{{Heading: "Unusual events in this period: none."}}
	}
	var recent []string
	for _, a := range r.Recent {
		parts := []string{utc(a.Time), a.Kind}
		for _, p := range []string{a.User, a.Address, a.Detail} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		recent = append(recent, strings.Join(parts, " "))
	}
	return []htmlSection{{Heading: "Unusual events in this period: " + strconv.Itoa(total) + " (" + strings.Join(kinds, ", ") + "). The last ones:",
		Items: listed(recent, max(0, total-len(r.Recent)), limit)}}
}

func banSections(r *SecurityReport, limit int) []htmlSection {
	if len(r.Bans) == 0 {
		return nil
	}
	secs := []htmlSection{{Heading: "Bans in this period and blocked addresses now:"}}
	for _, b := range r.Bans {
		h := b.Tool + ": " + strconv.Itoa(b.Begun) + " bans began in this period, " + strconv.Itoa(b.Count) + " blocked now"
		switch b.State {
		case BanNotInstalled:
			h += " (the tool is not installed)"
		case BanNotRunning:
			h += " (the tool is not running)"
		}
		items := banGroupLines(b)
		items = append(items, listed(b.Addresses, max(0, b.Count-len(b.Addresses)), limit)...)
		secs = append(secs, htmlSection{Heading: h, Items: items})
	}
	return secs
}

// banGroupLines are the lines of a tool on the bans of the period per jail (CrowdSec: scenario) and their most
// frequent origins.
func banGroupLines(b SecurityBans) []string {
	var out []string
	kind := "jail"
	if b.Tool == "crowdsec" {
		kind = "scenario"
	}
	for _, g := range []struct {
		label string
		list  []SecurityBanGroup
	}{{"Bans in this period per " + kind + ": ", b.Jails}, {"Most frequent origins in this period (networks): ", b.Origins}} {
		var parts []string
		for _, x := range g.list {
			parts = append(parts, x.Name+" "+strconv.Itoa(x.Count))
		}
		if len(parts) > 0 {
			out = append(out, g.label+strings.Join(parts, ", "))
		}
	}
	return out
}
