package notifier

import (
	"slices"
	"time"
)

// The events of the security assessment of the host service.
const (
	// EventSecurityAlert is a new open critical finding of the security assessment, sent at once, see urgentEvents.
	// EventSecurityFinding is a new open finding that is important or a note, collected. Only the channels of the
	// host select them.
	EventSecurityAlert   = "security-alert"
	EventSecurityFinding = "security-finding"
	// EventSecurityReport is the periodic security report. No channel selects it: it goes at once to every channel
	// of the host whose Report setting names the period of the report, see Dispatcher.Submit.
	EventSecurityReport = "security-report"
)

// The values of the Report setting of a channel of the host, which is also the period of a report.
const (
	ReportOff    = "off"
	ReportDaily  = "daily"
	ReportWeekly = "weekly"
)

// SecurityFinding is one finding of the security assessment as an alert, a collected finding or a line of the
// report. Urgency is critical, important or note. The JSON names are stable.
type SecurityFinding struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	Urgency string `json:"urgency"`
	Why     string `json:"why,omitempty"`
}

// SecurityReport is the content of an EventSecurityReport. The caller fills what it could read and leaves the
// rest out; what it could not read goes into Notes. The message code cuts the lists and masks the foreign text.
// The JSON names are stable.
type SecurityReport struct {
	// Period is ReportDaily or ReportWeekly: the channels whose Report setting equals it get the report.
	Period string    `json:"period"`
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	Score  int       `json:"score"`
	// History is the score at the end of each of the last periods, the oldest first.
	History []int        `json:"history,omitempty"`
	Open    SecurityOpen `json:"open"`
	// WithoutRoot says the assessment ran without root, so the checks that need root are missing.
	WithoutRoot bool `json:"without_root,omitempty"`
	// New and Fixed are the findings that appeared or went away in the period; the message lists at most
	// maxReportList of each and NewMore and FixedMore count the rest (set by the message code, not by the caller).
	New       []SecurityFinding `json:"new,omitempty"`
	NewMore   int               `json:"new_more,omitempty"`
	Fixed     []SecurityFinding `json:"fixed,omitempty"`
	FixedMore int               `json:"fixed_more,omitempty"`
	// Anomalies counts the anomalies of the period by kind (an anomaly event type such as login-failures);
	// Recent lists the last of them in time order, at most maxRecentAnomalies.
	Anomalies []SecurityCount   `json:"anomalies,omitempty"`
	Recent    []SecurityAnomaly `json:"recent,omitempty"`
	// Bans are the bans of the period and the blocked addresses now per blocking tool.
	Bans []SecurityBans `json:"bans,omitempty"`
	// Updates is nil when the package manager could not be read.
	Updates *SecurityUpdates `json:"updates,omitempty"`
	// Notes are short remarks on what could not be read.
	Notes []string `json:"notes,omitempty"`
}

// SecurityOpen counts the open findings by urgency.
type SecurityOpen struct {
	Critical  int `json:"critical"`
	Important int `json:"important"`
	Note      int `json:"note"`
}

// SecurityCount is the number of anomalies of one kind.
type SecurityCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// SecurityAnomaly is one anomaly of the period, with the fields of its event.
type SecurityAnomaly struct {
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`
	User    string    `json:"user,omitempty"`
	Address string    `json:"address,omitempty"`
	Detail  string    `json:"detail,omitempty"`
}

// The states of a blocking tool that cannot block now; a working tool has none.
const (
	BanNotInstalled = "not-installed"
	BanNotRunning   = "not-running"
)

// SecurityBans is what one blocking tool (such as fail2ban) blocked in the period and blocks now. Begun is the
// number of bans that began in the period, Jails their number per jail of fail2ban or scenario of CrowdSec and
// Origins the networks with the most blocked addresses among them, both most first. Count is the number of addresses
// blocked now, of which Addresses lists at most maxBanList (Count minus the listed is what the message calls more).
// State is empty, BanNotInstalled or BanNotRunning.
type SecurityBans struct {
	Tool      string             `json:"tool"`
	State     string             `json:"state,omitempty"`
	Begun     int                `json:"begun"`
	Count     int                `json:"count"`
	Jails     []SecurityBanGroup `json:"jails,omitempty"`
	Origins   []SecurityBanGroup `json:"origins,omitempty"`
	Addresses []string           `json:"addresses,omitempty"`
}

// SecurityBanGroup is the number of bans with one jail, scenario or network as Name.
type SecurityBanGroup struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// SecurityUpdates are the pending updates of the host.
type SecurityUpdates struct {
	Pending        int  `json:"pending"`
	Security       int  `json:"security"`
	RebootRequired bool `json:"reboot_required"`
}

// The most a report lists of each kind of line.
const (
	maxReportList      = 20
	maxRecentAnomalies = 10
	maxBanList         = 20
	maxBanGroups       = 5
	maxHistory         = 8
)

// safeIssue returns the finding with its text masked, nil for nil.
func safeIssue(f *SecurityFinding) *SecurityFinding {
	if f == nil {
		return nil
	}
	out := safeFinding(*f)
	return &out
}

func safeFinding(f SecurityFinding) SecurityFinding {
	return SecurityFinding{ID: mask(f.ID), Subject: cell(mask(f.Subject)), Urgency: mask(f.Urgency), Why: mask(f.Why)}
}

// safeReport returns a copy of the report with the lists cut, the foreign text masked and the times in UTC.
func safeReport(r *SecurityReport) *SecurityReport {
	if r == nil {
		return nil
	}
	out := *r
	out.Period = mask(r.Period)
	out.From, out.To = r.From.UTC(), r.To.UTC()
	out.History = lastN(r.History, maxHistory)
	out.New, out.NewMore = safeIssues(r.New)
	out.Fixed, out.FixedMore = safeIssues(r.Fixed)
	out.Anomalies = nil
	for _, c := range r.Anomalies {
		out.Anomalies = append(out.Anomalies, SecurityCount{Kind: mask(c.Kind), Count: c.Count})
	}
	out.Recent = nil
	for _, a := range lastN(r.Recent, maxRecentAnomalies) {
		out.Recent = append(out.Recent, SecurityAnomaly{Time: a.Time.UTC(), Kind: mask(a.Kind), User: cell(mask(a.User)),
			Address: cell(mask(a.Address)), Detail: cell(mask(a.Detail))})
	}
	out.Bans = nil
	for _, b := range r.Bans {
		nb := SecurityBans{Tool: cell(mask(b.Tool)), State: mask(b.State), Begun: b.Begun, Count: b.Count,
			Jails: safeGroups(b.Jails), Origins: safeGroups(b.Origins)}
		for _, a := range b.Addresses[:min(len(b.Addresses), maxBanList)] {
			nb.Addresses = append(nb.Addresses, cell(mask(a)))
		}
		out.Bans = append(out.Bans, nb)
	}
	out.Notes = nil
	for _, n := range r.Notes {
		out.Notes = append(out.Notes, cell(mask(n)))
	}
	if r.Updates != nil {
		u := *r.Updates
		out.Updates = &u
	}
	return &out
}

func safeGroups(list []SecurityBanGroup) []SecurityBanGroup {
	var out []SecurityBanGroup
	for _, g := range list[:min(len(list), maxBanGroups)] {
		out = append(out, SecurityBanGroup{Name: cell(mask(g.Name)), Count: g.Count})
	}
	return out
}

// safeIssues cuts the list at maxReportList, masks it and counts what it left out.
func safeIssues(list []SecurityFinding) ([]SecurityFinding, int) {
	var out []SecurityFinding
	for _, f := range list[:min(len(list), maxReportList)] {
		out = append(out, safeFinding(f))
	}
	return out, len(list) - len(out)
}

// lastN returns a copy of the last n elements of list.
func lastN[T any](list []T, n int) []T {
	return slices.Clone(list[max(0, len(list)-n):])
}
