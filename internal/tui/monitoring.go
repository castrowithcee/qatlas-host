package tui

import (
	"bytes"
	"encoding/json"
	"strconv"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostlogs"
)

// areaMonitoring watches the host. Its first page is Usage, the load of the host, its second Logs, the system log of the
// host (the journal), its third Alerts, the settings of the watch for scarce resources. Its pages are
// pages of the System screen, as the Settings pages stand under Deployment or Settings: they read, act and draw as
// the pages of Host do.
const areaMonitoring kittui.AreaID = "monitoring"

// monitorPages are the System pages that stand under Monitoring rather than Host.
var monitorPages = []systemPage{pageUsage, pageLogs, pageResources}

// logsPageSize is the number of entries one page of the full view reads.
const logsPageSize = 100

// Only root can read the whole journal. The page Logs reads it with `sudo qhost logs`, the summary and the full view
// alike, through the same hand-over to sudo as a change: started as root the page reads it on its own, otherwise
// only on the key that reads, so that no password prompt appears unasked. When the interface makes sudo forget the
// password after the idle time, the page drops what it read (dropLogs), so it shows nothing of the journal without a
// valid sudo.

// logsPage is what the page Logs holds. sum is the summary and full the page of the full view, nil until read; full
// shows while showFull is set. The period of filter applies to the summary too. gen separates the answer of a read
// that was overtaken or dropped.
type logsPage struct {
	sum      *hostlogs.Summary
	full     *logsFull
	showFull bool
	filter   logsFilter
	groups   *kittui.List
	entries  *kittui.List
	reading  bool
	gen      int
}

// logsFull is a page of the full view as `qhost logs --full --output json` prints it.
type logsFull struct {
	hostlogs.Page
	Truncated bool `json:"truncated"`
}

// logsFilter is what the full view shows: the values of the options of `qhost logs`, empty for none. level is a
// name of --level; since and until are a duration back from now or a time.
type logsFilter struct {
	service, level, since, until, text string
	page                               int
}

// args are the arguments after qhost that read the summary, or with full the page of the full view. Every value is
// joined to its option, so a value that starts with a dash stays a value.
func (f logsFilter) args(full bool) []string {
	args := []string{"logs"}
	if full {
		args = append(args, "--full")
	}
	add := func(flag, v string) {
		if v != "" {
			args = append(args, flag+"="+v)
		}
	}
	add("--since", f.since)
	add("--until", f.until)
	if full {
		add("--service", f.service)
		add("--level", f.level)
		add("--text", f.text)
		args = append(args, "--page="+strconv.Itoa(max(f.page, 1)), "--page-size="+strconv.Itoa(logsPageSize))
	}
	return append(args, "--output", "json")
}

// shown is the list of the page, nil before what it shows was read.
func (p *logsPage) shown() *kittui.List {
	switch {
	case p.showFull && p.full != nil:
		return p.entries
	case !p.showFull && p.sum != nil:
		return p.groups
	}
	return nil
}

// showLogs starts what the page reads on its own: only an interface that runs as root reads before it is asked.
func (m *Model) showLogs() tea.Cmd {
	p := &m.sys.logs
	if m.euid() == 0 && m.root.run != nil && p.sum == nil && !p.showFull {
		return m.readLogs()
	}
	return nil
}

// readLogs reads what the page shows, the summary or the page of the full view, with `sudo qhost logs`.
func (m *Model) readLogs() tea.Cmd {
	p := &m.sys.logs
	if p.reading {
		return nil
	}
	p.reading = true
	p.gen++
	gen, full := p.gen, p.showFull
	return m.runHost(HostRequest{Args: p.filter.args(full)}, func(out []byte, err error) tea.Cmd {
		if gen != p.gen {
			return nil
		}
		p.reading = false
		raw := bytes.TrimSpace(out)
		var sum hostlogs.Summary
		var page logsFull
		bad := err != nil
		switch {
		case bad:
		case full:
			bad = json.Unmarshal(raw, &page) != nil
		default:
			bad = json.Unmarshal(raw, &sum) != nil
		}
		if bad {
			m.hostFailed(out, err, false)
			return nil
		}
		if full {
			p.full = &page
		} else {
			p.sum = &sum
		}
		m.fillLogs()
		return nil
	})
}

// openLogsFull shows the full view with filter, from its first page, and reads it; a read under way is overtaken.
func (m *Model) openLogsFull(filter logsFilter) tea.Cmd {
	p := &m.sys.logs
	filter.page = 1
	p.filter, p.showFull, p.full, p.reading = filter, true, nil, false
	return m.readLogs()
}

// stepLogsPage reads the page by pages after the one shown, when there is one.
func (m *Model) stepLogsPage(by int) tea.Cmd {
	p := &m.sys.logs
	if !p.showFull || p.full == nil || p.reading {
		return nil
	}
	next := p.full.Page.Page + by
	if next < 1 || next > p.full.Pages {
		return nil
	}
	p.filter.page = next
	return m.readLogs()
}

// dropLogs forgets what the page read, as sudo forgot the password; a read under way is ignored when it ends.
func (m *Model) dropLogs() {
	p := &m.sys.logs
	if p.sum == nil && p.full == nil && !p.reading {
		return
	}
	p.sum, p.full, p.reading = nil, nil, false
	p.gen++
	m.fillLogs()
}
