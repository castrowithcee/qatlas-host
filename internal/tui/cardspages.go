package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// cardsOver draws the cards at the top of a page and below them the page, which draw makes in the rows that are left.
// list is the list of the page, nil where it has none.
func (m *Model) cardsOver(list *kittui.List, cards []tuiparts.Card, width, height int, draw func(height int) string) string {
	if len(cards) == 0 {
		return draw(height)
	}
	room := height
	if list == nil {
		// cardsAbove keeps a list its rows itself; any other page needs the same.
		room = max(height-minListRows, 0)
	}
	head := m.cardsAbove(list, cards, nil, width, room)
	from := len(m.parts)
	view := draw(max(height-len(head), 1))
	for i := from; i < len(m.parts); i++ {
		m.parts[i].rect.Y += len(head)
	}
	out := strings.Split(strings.Join(append(head, view), "\n"), "\n")
	return strings.Join(out[:min(len(out), height)], "\n")
}

// offer is c with the button of the action id, only where hints, the actions that work on the page now, has it.
func offer(c tuiparts.Card, hints []kittui.Hint, id kittui.ActionID) tuiparts.Card {
	if i := slices.IndexFunc(hints, func(h kittui.Hint) bool { return h.Action == id }); i >= 0 {
		c.Button = pageButton(id, hints[i].Label)
	}
	return c
}

// reloadable is c with the button that reads the page again.
func reloadable(c tuiparts.Card) tuiparts.Card {
	c.Button = reloadButton()
	return c
}

// pageCard is a card with a title of the catalog.
func (m *Model) pageCard(id string, kind kittui.NoticeKind, title kittui.TextID, text string) tuiparts.Card {
	return tuiparts.Card{ID: id, Kind: kind, Title: m.text.Lookup(title), Text: text}
}

// readCards says that a part of a page could not be read.
func (m *Model) readCards(id string, p part, title kittui.TextID) []tuiparts.Card {
	if p.err == nil {
		return nil
	}
	return []tuiparts.Card{m.failedCard(id, m.text.Lookup(title), m.cardError(p.err), false)}
}

// settingsCards are what the page of Settings shown asks for or could not read.
func (m *Model) settingsCards() []tuiparts.Card {
	s := m.set
	var cards []tuiparts.Card
	if p := s.pagePart(s.page); p != nil {
		cards = m.readCards("settings.read", *p, textCardSetRead)
	}
	switch s.page {
	case pageHostNotify:
		return append(cards, m.vaultCards()...)
	case pageProfiles:
		return append(cards, m.profileCards()...)
	case pageStorage:
		return append(cards, m.storageCards()...)
	case pageWindow:
		return append(cards, m.windowCards()...)
	case pageLimits:
		return append(cards, m.limitCards()...)
	}
	if c, ok := m.settingsProblem(); ok {
		cards = append(cards, c)
	}
	return cards
}

// settingsProblem says that a setting of the page shown cannot be used.
func (m *Model) settingsProblem() (tuiparts.Card, bool) {
	s, t := m.set, m.text
	card := func(id string, kind kittui.NoticeKind, title, text kittui.TextID, args ...any) (tuiparts.Card, bool) {
		return m.pageCard(id, kind, title, t.Lookup(text, args...)), true
	}
	switch {
	case s.page == pageSchedule && s.schedPart.loaded && s.sched.Problem != "":
		return reloadable(m.pageCard("schedule.problem", kittui.NoticeError, textCardSchedule, s.sched.Problem)), true
	case s.page == pageHooks:
		return m.hookCard()
	case s.page == pageBackups && s.backups.loaded && s.backupInfo.Problem != "":
		c, ok := card("backups.problem", kittui.NoticeError, textCardBkSwitch, textCardFileDo, s.backupInfo.Problem)
		return reloadable(c), ok
	case s.page == pageAreas && m.choice.Problem != "":
		return card("areas.problem", kittui.NoticeError, textCardChoice, textCardFileDo, m.choice.Problem)
	}
	return tuiparts.Card{}, false
}

// hookCard says that the webhook receiver cannot be used or is open without encryption.
func (m *Model) hookCard() (tuiparts.Card, bool) {
	s, t := m.set, m.text
	switch info := s.hookInfo; {
	case !s.hooks.loaded || !info.SetUp:
	case info.Problem != "":
		return reloadable(m.pageCard("hooks.problem", kittui.NoticeError, textCardHooks, t.Lookup(textHookProblem, info.Problem))), true
	case !hookListenLocal(info.Listen):
		return offer(m.pageCard("hooks.proxy", kittui.NoticeWarning, textCardHookProxy, t.Lookup(textHookProxy)), m.hookHints(), actEdit), true
	}
	return tuiparts.Card{}, false
}

// storageCards say which services gave no stores.
func (m *Model) storageCards() []tuiparts.Card {
	var cards []tuiparts.Card
	for _, r := range m.set.stores {
		if r.err != nil {
			cards = append(cards, reloadable(m.pageCard(fmt.Sprintf("storage.unread %q", r.service), kittui.NoticeWarning, textCardStorage,
				m.text.Lookup(textCardStorageDo, m.serviceLabel(r.service), m.cardCause(r.err)))))
		}
	}
	return cards
}

// windowCards say that a maintenance window could not be read or carries a warning.
func (m *Model) windowCards() []tuiparts.Card {
	var cards []tuiparts.Card
	for _, w := range m.set.windows {
		switch {
		case w.err != nil:
			cards = append(cards, m.failedCard(fmt.Sprintf("window.read %q", w.engine), m.text.Lookup(textCardSetRead), m.cardError(w.err), false))
		case w.res.Warning != "":
			cards = append(cards, m.pageCard(fmt.Sprintf("window.warning %q", w.engine), kittui.NoticeWarning, textCardWindow,
				m.text.Lookup(textWindowWarning, w.res.Warning)))
		}
	}
	return cards
}

// limitCards say that limits could not be read or that stacks are held back.
func (m *Model) limitCards() []tuiparts.Card {
	var cards []tuiparts.Card
	for _, l := range m.set.limitList {
		switch {
		case l.err != nil && !refusedWith(l.err, control.CodeUnknownCommand):
			cards = append(cards, m.failedCard(fmt.Sprintf("limits.read %q", l.engine), m.text.Lookup(textCardSetRead), m.cardError(l.err), false))
		case l.err == nil && l.res.Held > 0:
			cards = append(cards, m.pageCard(fmt.Sprintf("limits.held %q", l.engine), kittui.NoticeWarning, textCardHeld,
				plural(m.text, l.res.Held, textLimitsHeldOne, textLimitsHeldMany)))
		}
	}
	return cards
}

// vaultCards say that the credentials of the host are not protected or cannot be used.
func (m *Model) vaultCards() []tuiparts.Card {
	s, t := m.set, m.text
	var remote *control.Error
	var c tuiparts.Card
	switch info := s.vaultInfo; {
	case s.vault.err != nil && errors.As(s.vault.err, &remote) && remote.Code == control.CodeUnknownCommand:
		return nil
	case s.vault.err != nil:
		return []tuiparts.Card{m.failedCard("vault.unreadable", t.Lookup(textCardVaultRead), m.cardError(s.vault.err), false)}
	case !s.vault.loaded:
		return nil
	case info.State == control.VaultLocked:
		c = m.pageCard("vault.locked", kittui.NoticeError, textCardVaultLocked, t.Lookup(textCardVaultLockedDo, m.vaultReason(info.Reason)))
	case info.State == control.VaultNone && info.Plain > 0:
		c = m.pageCard("vault.plain", kittui.NoticeWarning, textCardVaultPlain, t.Lookup(textCardVaultPlainDo, info.Plain))
	default:
		return nil
	}
	c.Button = pageButton(actVault, textKeyVault)
	return []tuiparts.Card{c}
}

// profileCards say that the profiles cannot be merged, compared or read from their source.
func (m *Model) profileCards() []tuiparts.Card {
	p, t := m.set.profilePage, m.text
	if !m.profilesReady() {
		return nil
	}
	var cards []tuiparts.Card
	if p.problem != "" {
		cards = append(cards, m.pageCard("profiles.merge", kittui.NoticeError, textCardProfMerge, t.Lookup(textCardProfMergeDo, p.problem)))
	}
	if p.driftErr != "" {
		cards = append(cards, reloadable(m.pageCard("profiles.drift", kittui.NoticeWarning, textCardProfDrift, p.driftErr)))
	}
	switch {
	case p.host == nil:
	case p.srcErr != nil:
		cards = append(cards, reloadable(m.pageCard("profiles.source", kittui.NoticeWarning, textCardProfSource, t.Lookup(textSourceUnreachable, m.cardCause(p.srcErr)))))
	case p.src.Set && p.src.Error != "":
		cards = append(cards, offer(m.pageCard("profiles.fetch", kittui.NoticeWarning, textCardProfSource,
			t.Lookup(textSourceError, m.sourceTime(p.src.CheckedAt), p.src.Error)), m.sourceHints(), actFetch))
	}
	return cards
}

// changesCards say what stands in the way of the changes of a stack folder.
func (m *Model) changesCards(c *stackChanges) []tuiparts.Card {
	cards := m.readCards("changes.read", c.read, textCardChanges)
	if c.hasConflict() {
		cards = append(cards, m.pageCard("changes.conflict", kittui.NoticeError, textCardConflict, m.conflictWarning(c)))
	}
	if c.res.Truncated {
		cards = append(cards, offer(m.pageCard("changes.cut", kittui.NoticeWarning, textCardListCut, m.text.Lookup(textCardChangesCutDo)),
			m.changesButtons(c), actCommit))
	}
	return cards
}

// historyCards say that the history could not be read or is cut.
func (m *Model) historyCards(h *stackHistory) []tuiparts.Card {
	cut, text := h.res.Truncated, textHistoryCut
	if h.files != nil {
		cut, text = h.commit.PathsTruncated, textHistoryFilesCut
	}
	var cards []tuiparts.Card
	if h.files == nil {
		cards = m.readCards("history.read", h.read, textCardHistory)
	}
	if cut {
		cards = append(cards, m.pageCard("history.cut", kittui.NoticeWarning, textCardListCut, m.text.Lookup(text)))
	}
	return cards
}

// heldCards say that new stacks wait for a decision.
func (m *Model) heldCards(v *heldView) []tuiparts.Card {
	t := m.text
	cards := m.readCards("held.read", v.read, textCardHeldRead)
	if !v.read.loaded && v.res.Source == "" {
		return cards
	}
	src := v.src
	src.Held = &v.res.HeldInfo
	id := textCardHeldMany
	if v.res.Count == 1 {
		id = textCardHeldOne
	}
	facts := t.Lookup(id, v.res.Count, m.stamp(v.res.Since.In(m.loc)))
	cards = append(cards, m.pageCard("held.waiting", kittui.NoticeWarning, textCardHeld, strings.TrimSpace(facts+" "+m.heldLimits(src))))
	if v.res.Truncated {
		cards = append(cards, m.pageCard("held.cut", kittui.NoticeWarning, textCardListCut, t.Lookup(textHeldCut, len(v.res.Stacks), v.res.Count)))
	}
	return cards
}

// containersCards say that the containers, or those of an engine, could not be read.
func (m *Model) containersCards() []tuiparts.Card {
	t := m.text
	var cards []tuiparts.Card
	if m.ct.err != nil {
		cards = append(cards, m.failedCard("containers.read", t.Lookup(textCardContainers), m.containerErrorText(m.ct.err), m.ct.loaded))
	}
	for _, s := range m.ct.secs {
		if s.reason != "" {
			cards = append(cards, m.engineCard(s.engine, s.reason))
		}
	}
	return cards
}

// engineCard says that one engine of the host was not looked at.
func (m *Model) engineCard(engine, reason string) tuiparts.Card {
	return reloadable(m.pageCard(fmt.Sprintf("engine.unchecked %q", engine), kittui.NoticeWarning, textCardEngine,
		m.text.Lookup(textCardEngineDo, engine, reason)))
}

// inboxCards say which services gave no proposals.
func (m *Model) inboxCards() []tuiparts.Card {
	if silent := m.silentServices(); len(silent) > 0 {
		c := m.pageCard("inbox.silent", kittui.NoticeWarning, textCardInbox, strings.Join(silent, "\n"))
		c.Button = reloadButton()
		return []tuiparts.Card{c}
	}
	return nil
}

// routesCards say what of the routes from labels could not be read.
func (m *Model) routesCards() []tuiparts.Card {
	p := &m.sw.rt
	var cards []tuiparts.Card
	for i, n := range p.data.labels.Notes {
		cards = append(cards, reloadable(m.pageCard(fmt.Sprintf("routes.note %d", i), kittui.NoticeWarning, textCardRoutes, routefound.Clip(n))))
	}
	return cards
}

// netCards say that the network could not be read, or what of it is old or missing.
func (m *Model) netCards() []tuiparts.Card {
	p, t := &m.ts.nw, m.text
	var cards []tuiparts.Card
	if p.err != nil {
		cause := t.Lookup(textCardStaleShown)
		if !p.loaded {
			cause = p.err.Error()
		}
		cards = append(cards, m.failedCard("net.read", t.Lookup(textCardNet), cause, false))
	}
	if r := p.rep.Public; p.loaded && r.Enabled && r.Err != "" {
		cards = append(cards, reloadable(m.pageCard("net.public", kittui.NoticeWarning, textCardPublic, t.Lookup(textNSPublicFailed, r.URL, r.Err))))
	}
	return cards
}

// vpnCards say that a state of the VPN tab is old or that the DNS name could not be checked.
func (m *Model) vpnCards() []tuiparts.Card {
	t := m.text
	var cards []tuiparts.Card
	old := func(shown bool, err error, id string, title, text kittui.TextID) {
		if shown && err != nil {
			c := m.pageCard(id, kittui.NoticeWarning, title, t.Lookup(text))
			c.Button = reloadButton()
			cards = append(cards, c)
		}
	}
	old(m.vpnShown(), m.ts.vpn.err, "vpn.read", textCardVPNRead, textVPNReadFailed)
	old(m.tailscaleShown(), m.ts.err, "tailscale.read", textCardTailscale, textNetReadFailed)
	old(m.netbirdShown(), m.nb.err, "netbird.read", textCardNetbird, textNetReadFailed)
	if h := m.ts.vpn.st.hub; h != nil && m.vpnShown() && m.ts.vpn.dns.name == h.DNSName && m.ts.vpn.dns.err != nil {
		c := m.pageCard("vpn.dns", kittui.NoticeWarning, textCardDNS, m.ts.vpn.dns.err.Error())
		if m.vpnHubKnown() {
			c.Button = pageButton(actVPNDNS, textKeyVPNDNS)
		}
		cards = append(cards, c)
	}
	return cards
}

// regularCards are what went wrong with the regular backup and what the page could not read.
func (m *Model) regularCards() []tuiparts.Card {
	r, t := &m.bk.reg, m.text
	var cards []tuiparts.Card
	hints := m.backupRegularFooter(nil)
	add := func(id string, kind kittui.NoticeKind, title kittui.TextID, action kittui.ActionID, text string) {
		cards = append(cards, offer(m.pageCard(id, kind, title, text), hints, action))
	}
	if r.err != nil {
		return []tuiparts.Card{m.failedCard("backup.read", t.Lookup(textCardBkRead), t.Lookup(textCardBkReadDo, r.err.Error()), false)}
	}
	if !r.read {
		return nil
	}
	cards = append(cards, m.backupRunCards()...)
	if res := r.foreign; r.foreignRead && len(res.Unreadable) > 0 {
		add("backup.foreign", kittui.NoticeWarning, textCardBkForeign, "", t.Lookup(textCardBkForeignDo, strings.Join(res.Unreadable, ", ")))
	}
	if n, ok := backupNoticeTexts[r.res.Notice]; ok && r.res.Enabled {
		add("backup.notice", kittui.NoticeWarning, textCardBkNotice, actBackupNow, t.Lookup(n))
	}
	if r.shown == nil && r.res.SnapshotsError != "" {
		add("backup.snapshots", kittui.NoticeWarning, textCardBkSnap, actBackupNow, t.Lookup(textBkrSnapError, r.res.SnapshotsError))
	}
	if r.shown == nil && r.res.SnapshotsMore > 0 {
		add("backup.more", kittui.NoticeInfo, textCardListCut, "", t.Lookup(textBkrSnapMore, r.res.SnapshotsMore))
	}
	return cards
}

// backupRunCards are what went wrong with the last backup and the last weekly check.
func (m *Model) backupRunCards() []tuiparts.Card {
	r, t := &m.bk.reg, m.text
	var cards []tuiparts.Card
	hints := m.backupRegularFooter(nil)
	add := func(id string, kind kittui.NoticeKind, title kittui.TextID, text ...string) *tuiparts.Card {
		cards = append(cards, m.pageCard(id, kind, title, strings.Join(text, "\n")))
		return &cards[len(cards)-1]
	}
	runNow := func(c *tuiparts.Card) { *c = offer(*c, hints, actBackupNow) }
	reread := func(c *tuiparts.Card) { *c = reloadable(*c) }
	switch last := r.res.Last; {
	case last == nil && r.res.ResultError != "":
		reread(add("backup.result", kittui.NoticeWarning, textCardBkResult, r.res.ResultError))
	case last != nil && !last.OK:
		text := []string{t.Lookup(textBkrLastFailed, m.alertTime(last.Finished), m.tookText(last.Seconds), m.failedStep(last.FailedStep, last.ServiceResult))}
		if last.Error != "" {
			text = append(text, t.Lookup(textBkrLastError, last.Error))
		}
		runNow(add("backup.failed", kittui.NoticeError, textCardBkFailed, text...))
	}
	if last := r.res.Last; last != nil && len(last.DumpsFailed) > 0 {
		runNow(add("backup.dumps", kittui.NoticeWarning, textCardBkDumps, t.Lookup(textBkrDumpsFailed, strings.Join(last.DumpsFailed, ", "))))
	}
	switch c := r.res.Check; {
	case c == nil && r.res.CheckError != "":
		reread(add("backup.checkread", kittui.NoticeWarning, textCardBkCheckRead, r.res.CheckError))
	case c != nil && !c.OK:
		step := m.failedStep(c.FailedStep, c.ServiceResult)
		if id, ok := backupCheckSteps[step]; ok {
			step = t.Lookup(id)
		}
		text := []string{t.Lookup(textBkrCheckFailed, m.alertTime(c.Finished), m.tookText(c.Seconds), step, c.DataPercent, c.FilesRestored, c.FilesChosen)}
		if c.Error != "" {
			text = append(text, t.Lookup(textBkrCheckError, c.Error))
		}
		add("backup.check", kittui.NoticeError, textCardBkCheck, text...)
	}
	return cards
}

// targetsCards say that the targets could not be read or that keys are not kept.
func (m *Model) targetsCards() []tuiparts.Card {
	b, t := &m.bk, m.text
	var cards []tuiparts.Card
	if b.err != nil {
		cards = append(cards, m.failedCard("targets.read", t.Lookup(textCardBkTargets), t.Lookup(textCardBkReadDo, b.err.Error()), false))
	}
	if m.keptKeysOpen() {
		c := m.pageCard("targets.keys", kittui.NoticeWarning, textCardBkKeys, t.Lookup(textBkKeepKeysHint))
		c.Button = pageButton(actBackupKeepKeys, textKeyBkKeepKeys)
		cards = append(cards, c)
	}
	return cards
}

// checkCards say that the comparison of the program files did not happen, did not finish or is old.
func (m *Model) checkCards() []tuiparts.Card {
	c, t := m.sec.an.res.ProgramCheck, m.text
	if c == nil || !m.sec.an.read {
		return nil
	}
	var cards []tuiparts.Card
	hints := m.anomalyHints()
	add := func(id string, kind kittui.NoticeKind, title kittui.TextID, text string) {
		cards = append(cards, offer(m.pageCard(id, kind, title, text), hints, actProgramCheck))
	}
	switch {
	case c.Unreadable:
		return []tuiparts.Card{reloadable(m.pageCard("check.unreadable", kittui.NoticeError, textCardChkRead, t.Lookup(textCardChkReadDo)))}
	case c.Outcome == "":
		add("check.never", kittui.NoticeWarning, textCardChkNever, t.Lookup(textCardChkNeverDo))
		return cards
	}
	stamp, reason := m.checkStamp(c), m.checkReason(c.Reason)
	switch c.Outcome {
	case "started", "complete":
	case "incomplete":
		add("check.incomplete", kittui.NoticeWarning, textCardChkPartial, t.Lookup(textCardChkRanDo, stamp, reason))
	default:
		add("check.failed", kittui.NoticeError, textCardChkFailed, t.Lookup(textCardChkRanDo, stamp, reason))
	}
	if c.Stale {
		add("check.stale", kittui.NoticeWarning, textCardChkStale, t.Lookup(textCheckStale, int(time.Duration(c.AgeSeconds)*time.Second/time.Hour)))
	}
	return cards
}

// formStyle is the style of a line that a form keeps coloured and a page of Settings stands on a card for.
func (m *Model) formStyle(style kittui.TextStyle) kittui.TextStyle {
	if m.set.form != nil {
		return style
	}
	return kittui.StyleHint
}

// cardCause is why a service did not answer, without a command as the way out.
func (m *Model) cardCause(err error) string {
	if needsRoot(err) {
		return m.text.Lookup(textCardNeedsRoot)
	}
	return m.serviceText(err)
}

// cardError is why something could not be read, as a card says it: it names no command as the way out.
func (m *Model) cardError(err error) string {
	if needsRoot(err) {
		return m.text.Lookup(textCardNeedsRoot)
	}
	return m.errorText(err)
}
