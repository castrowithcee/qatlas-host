package controlview

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The titles and texts of the cards of the view.
const (
	textCardCtlRead      kittui.TextID = "card.ctl.read"
	textCardCtlWaiting   kittui.TextID = "card.ctl.waiting"
	textCardCtlGone      kittui.TextID = "card.ctl.gone"
	textCardCtlDown      kittui.TextID = "card.ctl.unreachable"
	textCardCtlAdmit     kittui.TextID = "card.ctl.admission"
	textCardCtlProps     kittui.TextID = "card.ctl.proposals"
	textCardCtlMoves     kittui.TextID = "card.ctl.moves"
	textCardCtlRefused   kittui.TextID = "card.ctl.refused"
	textCardCtlCompare   kittui.TextID = "card.ctl.compare"
	textCardCtlFollow    kittui.TextID = "card.ctl.follow"
	textCardCtlProfile   kittui.TextID = "card.ctl.profile"
	textCardCtlRepo      kittui.TextID = "card.ctl.repo"
	textCardCtlWaitingDo kittui.TextID = "card.ctl.waiting.do"
	textCardCtlGoneDo    kittui.TextID = "card.ctl.gone.do"
)

var cardTexts = map[kittui.TextID]tuiparts.Pair{
	textCardCtlWaitingDo: {"Its view shows the next step.", "Seine Ansicht zeigt den nächsten Schritt."},
	textCardCtlGoneDo:    {"Press {back} to go back to the list.", "Drücke {back}, um zur Liste zurückzugehen."},
	textCardCtlRead:      {"The hosts of the control station cannot be read.", "Die Hosts der Leitstelle lassen sich nicht lesen."},
	textCardCtlWaiting:   {"A host has not let this control station in yet.", "Ein Host hat diese Leitstelle noch nicht zugelassen."},
	textCardCtlGone:      {"The host is not there any more.", "Den Host gibt es nicht mehr."},
	textCardCtlDown:      {"The host does not answer.", "Der Host antwortet nicht."},
	textCardCtlAdmit:     {"This control station waits for the admission.", "Diese Leitstelle wartet auf die Zulassung."},
	textCardCtlProps:     {"The proposals of the host cannot be read.", "Die Vorschläge des Hosts lassen sich nicht lesen."},
	textCardCtlMoves:     {"The moves cannot be read.", "Die Umzüge lassen sich nicht lesen."},
	textCardCtlRefused:   {"A host cannot take stacks.", "Ein Host kann keine Stacks abgeben."},
	textCardCtlCompare:   {"The hosts cannot be compared.", "Die Hosts lassen sich nicht vergleichen."},
	textCardCtlFollow:    {"The move cannot be followed.", "Der Umzug lässt sich nicht verfolgen."},
	textCardCtlProfile:   {"The profile cannot be sent.", "Das Profil lässt sich nicht senden."},
	textCardCtlRepo:      {"The profiles of the source cannot be read.", "Die Profile der Quelle lassen sich nicht lesen."},
}

// reloadable is c with the button that asks the hosts again.
func reloadable(c tuiparts.Card) tuiparts.Card {
	c.Button = kittui.Hint{Action: kittui.ActionReload, Label: kittui.TextKeyReload}
	return c
}

// card is a card of the view with a title of the catalog.
func (m *View) card(id string, kind kittui.NoticeKind, title kittui.TextID, text string) tuiparts.Card {
	// A card names what the person can do in the interface, never a command.
	text = strings.ReplaceAll(text, m.Text().Lookup(textLogNotRunning), m.Text().Lookup(tuiparts.TextCardServiceDown))
	return tuiparts.Card{ID: id, Kind: kind, Title: m.Text().Lookup(title), Text: text}
}

// failureCard is a card for a failure with its next step.
func (m *View) failureCard(id string, title kittui.TextID, err error) tuiparts.Card {
	why, next := m.ctlFailure(err)
	return m.card(id, kittui.NoticeError, title, why+"\n"+m.Text().Lookup(textCtlNextStep, next))
}

// listCards are the cards of the list of the hosts.
func (m *View) listCards() []tuiparts.Card {
	var cards []tuiparts.Card
	if m.err != nil {
		text := m.controlError(m.err)
		if len(m.byID) > 0 {
			text += "\n" + m.Text().Lookup(textCtlStale)
		}
		cards = append(cards, reloadable(m.card("ctl.read", kittui.NoticeError, textCardCtlRead, text)))
	}
	if slices.ContainsFunc(m.entries, waiting) {
		cards = append(cards, reloadable(m.card("ctl.waiting", kittui.NoticeWarning, textCardCtlWaiting, m.Text().Lookup(textCardCtlWaitingDo))))
	}
	return cards
}

// hostCards are the cards of the view of the opened host.
func (m *View) hostCards() []tuiparts.Card {
	t := m.Text()
	h, ok := m.byID[m.openID]
	if !ok {
		return []tuiparts.Card{m.card("ctl.gone", kittui.NoticeWarning, textCardCtlGone, t.Lookup(textCardCtlGoneDo))}
	}
	var cards []tuiparts.Card
	id := func(cause string) string { return fmt.Sprintf("%s %q", cause, m.openID) }
	if h.State == control.HostUnreachable {
		reason, next := m.unreachableCause(h)
		cards = append(cards, reloadable(m.card(id("ctl.down"), kittui.NoticeError, textCardCtlDown, reason+"\n"+t.Lookup(textCtlNextStep, next))))
	} else if waiting(h) {
		if s := m.admissionStand(h.Admission); s.next != "" {
			cards = append(cards, reloadable(m.card(id("ctl.admission"), kittui.NoticeWarning, textCardCtlAdmit, t.Lookup(textCtlWaitWhy)+"\n"+t.Lookup(textCtlNextStep, s.next))))
		}
	}
	if canPropose(h) && m.props.err != nil {
		cards = append(cards, reloadable(m.failureCard(id("ctl.proposals"), textCardCtlProps, m.props.err)))
	}
	return cards
}

// unreachableCause is why a host does not answer and what to do about it.
func (m *View) unreachableCause(h control.HostEntry) (reason, next string) {
	t := m.Text()
	reason, next = m.reasonText(h.Reason)
	if !slices.Contains(relayReasons, h.Reason) {
		return reason, next
	}
	// With an address both ways failed. What qrelay said is text of another program, shown as text only.
	if h.Address != "" {
		reason = t.Lookup(textCtlWhyBoth) + " " + strings.ToLower(reason[:1]) + reason[1:]
	}
	if h.ReasonDetail != "" {
		reason += " " + t.Lookup(textCtlRelaySaid, h.ReasonDetail)
	}
	return reason, next
}

// moveCards are the cards of the page of a move or of a profile shown.
func (m *View) moveCards() []tuiparts.Card {
	u := m.mv
	switch u.page {
	case pageProfilePick, pageProfilePreview, pageProfileResult:
		return m.profilePageCards()
	}
	var cards []tuiparts.Card
	switch u.page {
	case movePageSelect:
		if h, ok := m.hostNamed(u.source); ok && m.hostRefusal(h) != "" {
			cards = append(cards, m.card("move.refusal", kittui.NoticeWarning, textCardCtlRefused, m.hostRefusal(h)))
		}
	case movePagePreview:
		if u.err != nil {
			cards = append(cards, reloadable(m.failureCard("move.compare", textCardCtlCompare, u.err)))
		}
	case movePageProgress:
		if f := m.follows[u.id]; f != nil && f.err != nil {
			why, _ := m.ctlFailure(f.err)
			cards = append(cards, reloadable(m.card("move.follow", kittui.NoticeError, textCardCtlFollow, why)))
		}
	default:
		if u.err != nil {
			cards = append(cards, reloadable(m.failureCard("move.list", textCardCtlMoves, u.err)))
		}
	}
	return cards
}

// profilePageCards are the cards of the pages of a profile.
func (m *View) profilePageCards() []tuiparts.Card {
	t, u := m.Text(), m.mv
	var cards []tuiparts.Card
	switch u.page {
	case pageProfilePick:
		if !u.loading && u.prof.repoErr != nil {
			cards = append(cards, reloadable(m.card("profile.repo", kittui.NoticeWarning, textCardCtlRepo, m.controlError(u.prof.repoErr))))
		}
	case pageProfilePreview:
		var refused profileProblem
		switch {
		case errors.As(u.err, &refused):
			cards = append(cards, m.card("profile.refused", kittui.NoticeError, textCardCtlProfile,
				t.Lookup(textProfRefused, refused.Error())+"\n"+t.Lookup(textCtlNextStep, t.Lookup(textProfRefusedNext))))
		case u.err != nil:
			cards = append(cards, reloadable(m.failureCard("profile.failed", textCardCtlProfile, u.err)))
		}
	case pageProfileResult:
		if u.loading || u.err == nil {
			return nil
		}
		var command profileCommandFailed
		c := m.failureCard("profile.result", textCardCtlProfile, u.err)
		if errors.As(u.err, &command) {
			c.Text = command.Error()
		}
		if !nothingSent(u.err) {
			c.Text += "\n" + t.Lookup(textProfMayHave)
		}
		cards = append(cards, c)
	}
	return cards
}
