package hostlogs

import (
	"strings"
	"time"
)

// Filter narrows the entries of the full view; every set field must match. The zero value matches everything.
type Filter struct {
	Service     string    // the exact service, or the unit without ".service"
	MaxPriority int       // the highest priority number shown, 1 to 7; 0 shows every priority
	Since       time.Time // inclusive
	Until       time.Time // exclusive
	Text        string    // a case-insensitive part of the message or of the service
}

func (f Filter) matches(e Entry) bool {
	if f.Service != "" && e.Service != f.Service && strings.TrimSuffix(e.Service, ".service") != f.Service {
		return false
	}
	if f.MaxPriority > 0 && e.Priority > f.MaxPriority {
		return false
	}
	if !f.Since.IsZero() && e.Time.Before(f.Since) || !f.Until.IsZero() && !e.Time.Before(f.Until) {
		return false
	}
	if f.Text != "" {
		t := strings.ToLower(f.Text)
		return strings.Contains(strings.ToLower(e.Message), t) || strings.Contains(strings.ToLower(e.Service), t)
	}
	return true
}

// Apply returns the entries that match, in their order.
func (f Filter) Apply(entries []Entry) []Entry {
	out := []Entry{}
	for _, e := range entries {
		if f.matches(e) {
			out = append(out, e)
		}
	}
	return out
}

// Page is one page of a list of entries. Page counts from 1 and is clamped to the existing pages.
type Page struct {
	Entries []Entry `json:"entries"`
	Page    int     `json:"page"`
	Pages   int     `json:"pages"`
	Size    int     `json:"size"`
	Total   int     `json:"total"`
}

// Paginate returns page number page (from 1) of size entries each. A size below 1 is 1.
func Paginate(entries []Entry, page, size int) Page {
	size = max(size, 1)
	pages := max((len(entries)+size-1)/size, 1)
	page = min(max(page, 1), pages)
	lo := (page - 1) * size
	return Page{Entries: append([]Entry{}, entries[lo:min(lo+size, len(entries))]...), Page: page, Pages: pages, Size: size, Total: len(entries)}
}
