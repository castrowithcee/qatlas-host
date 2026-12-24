package controlview

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// A profile that a host assigns directly is sent with 'qhost control propose profile', as every direct change, so that
// it has the rights of the person. The command asks the hosts again and may only run directly what was shown so.

// direct are the hosts that were shown as assigning the profile directly.
func (p *profileSend) direct() []string {
	var names []string
	for _, h := range p.answers {
		if h.State == control.ProfileHostReady && h.Way == control.ProfileWayDirect {
			names = append(names, h.Name)
		}
	}
	return names
}

// orderedState says state is one of an order that was sent.
func orderedState(state string) bool {
	return slices.Contains([]string{control.ProfileHostRunning, control.ProfileHostDone, control.ProfileHostFailed, control.ProfileHostUnclear}, state)
}

// resendable says a host does not have the profile and it may be sent to it again.
func (p *profileSend) resendable() bool {
	return slices.ContainsFunc(p.answers, func(h control.ProfileHost) bool {
		switch h.State {
		case control.ProfileHostSubmitted, control.ProfileHostDone, control.ProfileHostRunning:
			return false
		}
		return h.State != control.ProfileHostUnclear || h.Way != control.ProfileWayDirect
	})
}

// sum is the one sentence about what became of the profile.
func (p *profileSend) sum(t kittui.Translator) string {
	if !slices.ContainsFunc(p.answers, func(h control.ProfileHost) bool { return h.Way == control.ProfileWayDirect }) {
		return t.Lookup(textProfDone, p.got(), len(p.answers))
	}
	return t.Lookup(textProfDoneDirect, p.count(control.ProfileHostDone), p.count(control.ProfileHostSubmitted), len(p.answers))
}

// profileCommandFailed is why the command that sends a profile ended without an answer for the hosts.
type profileCommandFailed string

func (e profileCommandFailed) Error() string { return string(e) }

// askProfileDirect asks about a profile that the hosts in direct assign without an approval; only yes runs the command,
// which sends it once.
func (m *View) askProfileDirect(direct []string) {
	t, u := m.Text(), m.mv
	p := u.prof
	hosts := p.ready()
	args := []string{"control", "propose", "profile", p.layer, "--file=-"}
	var lead []string
	for i, name := range hosts {
		way := textProfWayProposal
		args = append(args, "--host="+name)
		if slices.Contains(direct, name) {
			way, args = textProfWayDirect, append(args, "--direct="+name)
		}
		if i < maxAskedHosts {
			lead = append(lead, t.Lookup(way, kittui.Escape(name)))
		}
	}
	if len(hosts) > maxAskedHosts {
		lead = append(lead, t.Lookup(textProfMoreHosts, len(hosts)-maxAskedHosts))
	}
	args = append(args, "--confirm", "--output", "json")
	if p.reason != "" {
		args = append(args, "--reason="+p.reason)
	}
	var gen int
	m.AskCommand(Question{Title: textTitleCtlProfileSend, Text: t.Lookup(textAskProfDirect, p.row.name, m.layerWord(p.layer), len(direct), len(hosts)-len(direct)),
		Consequence: t.Lookup(textProfDirectMeans), Lead: dialogLines(lead), Answer: textAnswerCtlDirect},
		Command{Args: args, Secret: []byte(p.text), Live: true,
			Start: func() {
				m.showMove(u, pageProfileResult)
				u.loading, u.err, gen = true, nil, u.gen
			},
			Done: func(out []byte, err error) tea.Cmd {
				res, ok := profileAnswer(out)
				if ok {
					return m.profileDone(u, gen, res, nil)
				}
				why := profileCommandFailed(m.Problem(out, err))
				return m.profileDone(u, gen, res, why)
			}})
}

// profileAnswer reads what the command printed for the hosts, which also a command that failed for one of them does.
func profileAnswer(out []byte) (res control.ProfileProposeResult, ok bool) {
	var v struct {
		Hosts []struct {
			control.ProfileHost
			Number  string `json:"number"`
			Text    string `json:"reason"`
			Aligned *int   `json:"aligned"`
			Waiting int    `json:"waiting"`
			Open    int    `json:"open"`
		} `json:"hosts"`
	}
	if !decode(out, &v) || len(v.Hosts) == 0 {
		return res, false
	}
	for _, row := range v.Hosts {
		h := row.ProfileHost
		h.Number = row.Number
		if h.Way != control.ProfileWayDirect || !orderedState(h.State) {
			h.Message = row.Text
			res.Hosts = append(res.Hosts, h)
			continue
		}
		order := control.StationOrderResult{State: h.State, Reason: row.Text}
		if row.Aligned != nil {
			order.Profile = &control.StationProfileRun{Aligned: *row.Aligned, Waiting: row.Waiting, Open: row.Open, Proposal: h.ID}
		}
		res.Hosts = append(res.Hosts, h.Ordered(order))
	}
	return res, true
}

// profileRunLines say what an order for a profile did.
func (m *View) profileRunLines(r control.StationProfileRun) []string {
	t := m.Text()
	out := []string{t.Lookup(textProfRanCounts, r.Aligned, r.Waiting, r.Open)}
	switch {
	case r.Waiting > 0 && r.Proposal != "":
		out = append(out, t.Lookup(textProfRanWaiting, kittui.Escape(r.Proposal)))
	case r.Waiting > 0:
		out = append(out, t.Lookup(textProfRanNoID))
	}
	return out
}

// profileRanWords are profileHostWords for a host that got an order.
func (m *View) profileRanWords(h control.ProfileHost) (word string, tone kittui.TextStyle, why, next string) {
	t := m.Text()
	var lines []string
	if h.Run != nil {
		lines = m.profileRunLines(*h.Run)
	}
	switch h.State {
	case control.ProfileHostDone:
		word, tone = t.Lookup(textProfRanDone), kittui.StyleOK
		if h.Run != nil && h.Run.Waiting > 0 {
			next = t.Lookup(textProfRanReview)
		}
	case control.ProfileHostRunning:
		word, tone, next = t.Lookup(textProfRanRunning), kittui.StyleWarn, t.Lookup(textProfRanAsk)
	case control.ProfileHostFailed:
		word, tone = t.Lookup(textProfRanFailed), kittui.StyleFail
		reason := textCtlRanFailedNote
		if id, ok := orderReasons[h.Reason]; ok {
			reason = id
		}
		lines = append([]string{t.Lookup(reason)}, lines...)
	default:
		word, tone, next = t.Lookup(textProfUnclear), kittui.StyleWarn, t.Lookup(textProfRanAsk)
		lines = append([]string{t.Lookup(textCtlRanUnclearNote)}, lines...)
	}
	return word, tone, strings.Join(lines, "\n"), next
}

// profileKind is a proposal of a profile in words.
func (m *View) profileKind(p control.StationProfile) string {
	id := textCtlKindProfile
	if p.Rest {
		id = textCtlKindRest
	}
	return m.Text().Lookup(id, m.layerWord(p.Layer))
}
