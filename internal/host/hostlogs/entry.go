// Package hostlogs reads the system journal with limits, summarizes errors and warnings per service with plain
// explanations of known patterns, and filters and pages the entries for a full view. Reading needs the rights
// of an admin, so it runs in the command of the admin and never in the host service.
package hostlogs

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Priorities of the journal, as syslog numbers them.
const (
	PriorityEmerg   = 0
	PriorityAlert   = 1
	PriorityCrit    = 2
	PriorityErr     = 3
	PriorityWarning = 4
	PriorityNotice  = 5
	PriorityInfo    = 6
	PriorityDebug   = 7
)

// Text is a text in both languages of the interface; the JSON form carries both so that a reader picks.
type Text struct {
	EN string `json:"en"`
	DE string `json:"de"`
}

// In returns the text for lang, "de" for German and English for everything else.
func (t Text) In(lang string) string {
	if lang == "de" && t.DE != "" {
		return t.DE
	}
	return t.EN
}

// Entry is one journal entry. Service is the unit, else the identifier of the program.
type Entry struct {
	Time     time.Time `json:"time"`
	Priority int       `json:"priority"`
	Service  string    `json:"service"`
	Message  string    `json:"message"`
}

// Level names the priority: "error" for 0 to 3, then "warning", "notice", "info" and "debug".
func (e Entry) Level() string {
	switch {
	case e.Priority <= PriorityErr:
		return "error"
	case e.Priority == PriorityWarning:
		return "warning"
	case e.Priority == PriorityNotice:
		return "notice"
	case e.Priority == PriorityInfo:
		return "info"
	}
	return "debug"
}

// rawEntry holds the journal fields that are read; journalctl prints every value as a string, or as an array of
// bytes when it is not valid text.
type rawEntry struct {
	Realtime   string          `json:"__REALTIME_TIMESTAMP"`
	Priority   string          `json:"PRIORITY"`
	Unit       string          `json:"_SYSTEMD_UNIT"`
	About      string          `json:"UNIT"`
	Identifier string          `json:"SYSLOG_IDENTIFIER"`
	Message    json.RawMessage `json:"MESSAGE"`
}

func parseEntry(line []byte) (Entry, error) {
	var r rawEntry
	if err := json.Unmarshal(line, &r); err != nil {
		return Entry{}, err
	}
	us, err := strconv.ParseInt(r.Realtime, 10, 64)
	if err != nil {
		return Entry{}, fmt.Errorf("timestamp %q", r.Realtime)
	}
	prio, err := strconv.Atoi(r.Priority)
	if err != nil || prio < PriorityEmerg || prio > PriorityDebug {
		prio = PriorityInfo // an entry without a priority is a plain message
	}
	// systemd reports a failure of a service as init.scope with the service in UNIT.
	unit := r.Unit
	if r.About != "" && (unit == "" || unit == "init.scope") {
		unit = r.About
	}
	service := unit
	if service == "" {
		service = r.Identifier
	}
	return Entry{Time: time.UnixMicro(us).UTC(), Priority: prio, Service: normalizeService(service), Message: messageText(r.Message)}, nil
}

// normalizeService drops the instance of a template unit, so all instances of one template, such as the dumps of
// systemd-coredump, group as one service.
func normalizeService(s string) string {
	at := strings.IndexByte(s, '@')
	dot := strings.LastIndexByte(s, '.')
	if at < 0 || dot < at {
		return s
	}
	return s[:at+1] + s[dot:]
}

func messageText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var b []byte // a JSON array of numbers decodes into bytes
	_ = json.Unmarshal(raw, &b)
	return strings.ToValidUTF8(string(b), "\uFFFD")
}
