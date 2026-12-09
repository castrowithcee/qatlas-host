package hostlogs

import (
	"sort"
	"time"
)

// Group is the errors and warnings of one service in the period.
type Group struct {
	Service      string        `json:"service"`
	Errors       int           `json:"errors"`
	Warnings     int           `json:"warnings"`
	First        time.Time     `json:"first"`
	Last         time.Time     `json:"last"`
	Example      Entry         `json:"example"`
	Explanations []Explanation `json:"explanations"`
}

// Summary is the errors and warnings of a period grouped by service, the service with most entries first.
// Truncated tells that the reading left out older entries, so the counts are a lower bound.
type Summary struct {
	Since     time.Time `json:"since"`
	Until     time.Time `json:"until"`
	Truncated bool      `json:"truncated"`
	Errors    int       `json:"errors"`
	Warnings  int       `json:"warnings"`
	Groups    []Group   `json:"groups"`
}

// Summarize groups the errors and warnings of a reading. Entries of a lower severity are ignored. The example of
// a group is the newest entry of its highest severity.
func Summarize(res Result, since, until time.Time) Summary {
	s := Summary{Since: since, Until: until, Truncated: res.Truncated, Groups: []Group{}}
	byService := map[string]*Group{}
	messages := map[string][]string{}
	for _, e := range res.Entries {
		if e.Priority > PriorityWarning {
			continue
		}
		g := byService[e.Service]
		if g == nil {
			g = &Group{Service: e.Service, First: e.Time, Last: e.Time, Example: e}
			byService[e.Service] = g
		}
		if e.Priority <= PriorityErr {
			g.Errors++
			s.Errors++
		} else {
			g.Warnings++
			s.Warnings++
		}
		if e.Time.Before(g.First) {
			g.First = e.Time
		}
		if e.Time.After(g.Last) {
			g.Last = e.Time
		}
		if e.Priority < g.Example.Priority || (e.Priority == g.Example.Priority && e.Time.After(g.Example.Time)) {
			g.Example = e
		}
		messages[e.Service] = append(messages[e.Service], e.Message)
	}
	for name, g := range byService {
		g.Explanations = Explain(messages[name])
		if g.Explanations == nil {
			g.Explanations = []Explanation{}
		}
		s.Groups = append(s.Groups, *g)
	}
	sort.Slice(s.Groups, func(i, j int) bool {
		a, b := s.Groups[i], s.Groups[j]
		if na, nb := a.Errors+a.Warnings, b.Errors+b.Warnings; na != nb {
			return na > nb
		}
		return a.Service < b.Service
	})
	return s
}
