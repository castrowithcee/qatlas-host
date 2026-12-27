package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profileoffer"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

const offerText = "format: 1\n# web hosts\nssh:\n  harden: true\n  port: 40222\nfirewall:\n  ports: []\nupdates:\n  automatic: true\n"

// offerProposals is a host service with one open proposal of the control station office for the layer role.
func offerProposals(t *testing.T, text string) *fakeHostProposals {
	t.Helper()
	content, err := json.Marshal(control.ProposalStationProfile{Layer: "role", Profile: text})
	if err != nil {
		t.Fatal(err)
	}
	store := proposals.New(t.TempDir(), "", func() time.Time { return at(30, 9, 0) }, slog.New(slog.DiscardHandler),
		func(_ context.Context, _ string, content json.RawMessage) (any, *control.Error) { return content, nil }, proposals.IDPrefix(control.HostProposalIDPrefix))
	p, err := store.SubmitAs(t.Context(), proposals.Submitter{UID: 4301, Station: "office"},
		control.ProposalSubmitArgs{Kind: control.ProposalKindStationProfile, Content: content, Reason: "The new web hosts."})
	if err != nil {
		t.Fatal(err)
	}
	info := p.ProposalInfo
	info.ID = "h-0010"
	return &fakeHostProposals{list: []control.ProposalInfo{info}, raw: map[string]json.RawMessage{info.ID: content}}
}

// demoOffer is what root answers about the proposal: updates, a new administrator, a port to close and two changes with a
// deadline, of which the last one waits.
func demoOffer(t *testing.T, h *fakeHostProposals) profileoffer.Preview {
	t.Helper()
	info := h.list[0]
	step := func(action string, args ...string) profile.Step { return profile.Step{Action: action, Args: args} }
	admin := step(hostchange.ActionUserCreate, "demo-user", hostchange.OptionAdmin)
	admin.Password, admin.Keys = true, []string{demoKey(t, 7)}
	shut := step(hostchange.ActionFirewallClose, "8080", "tcp")
	shut.Port = &profile.PortUse{Reason: "old app", Listening: []string{"demo-web"}}
	p := profileoffer.Preview{Effect: "effect-1",
		Offer:    profileoffer.Offer{Proposal: info.ID, Fingerprint: info.Fingerprint, Station: "office", Layer: profile.LayerRole, Profile: offerText},
		Replaces: &profileoffer.Replaced{Station: "camp", Diff: []string{"- ssh: {harden: false}", "+ ssh:"}},
		Blocks: []profileoffer.Block{
			{Name: "admin", Layer: profile.LayerBase, Value: map[string]any{"user": "demo-user"}, Status: profile.StatusDiffers, Message: profile.AdminUserMissing + "demo-user"},
			{Name: "ssh", Layer: profile.LayerRole, Value: map[string]any{"harden": true, "port": 40222}, Status: profile.StatusDiffers, Message: profile.SSHPortDiffers + "22 -> 40222"},
			{Name: "firewall", Layer: profile.LayerRole, Value: map[string]any{"ports": []string{}}, Status: profile.StatusDiffers, Message: profile.FirewallExtraByHand + "3000:3010/tcp"},
			{Name: "updates", Layer: profile.LayerBase, Value: map[string]any{"automatic": true}, Status: profile.StatusDiffers, Message: profile.UpdatesOff},
		},
		Assign: profileoffer.Change{Step: step(hostchange.ActionProfileReceive, "role", "office"), Sentence: "Assign the profile to the layer role.", Commands: []string{"write /etc/qhost/profile/role.yaml"}},
		Changes: []profileoffer.Change{
			{Number: 1, Block: "updates", Step: step(hostchange.ActionUpdatesAutoSetup), Sentence: "Set up automatic updates.", Commands: []string{"apt-get install unattended-upgrades"}, NotReversible: "a demo"},
			{Number: 2, Block: "admin", Step: admin, Access: true, Sentence: "Create the user demo-user.", Commands: []string{"useradd demo-user"}},
			{Number: 3, Block: "firewall", Step: shut, Access: true, Sentence: "Close port 8080/tcp.", Commands: []string{"ufw delete allow 8080/tcp"}},
			{Number: 4, Block: "ssh", Step: step(hostchange.ActionSSHPort, "40222"), Access: true, Sentence: "Move SSH to port 40222.", Commands: []string{"systemctl restart ssh"}, RevertAfter: "10m0s"},
			{Number: 5, Block: "firewall", Step: step(hostchange.ActionFirewallEnable), Access: true, Sentence: "Turn the firewall on.", Commands: []string{"ufw enable"}, RevertAfter: "10m0s"},
		},
		Open: []profileoffer.Open{{Block: "firewall", Message: profile.FirewallExtraByHand + "3000:3010/tcp"}},
	}
	return p
}

// offerRows is the report of a run by the results of its changes; the last applied one waits for its confirmation.
func offerRows(results ...string) string {
	rows := []map[string]any{{"result": "applied", "journal_id": "20261102T090000-0001"}}
	for i, r := range results {
		row := map[string]any{"change": i + 1, "result": r}
		switch r {
		case hostchange.ResultApplied:
			row["journal_id"] = "20261102T09000" + string(rune('1'+i)) + "-0002"
			if i == 3 {
				row["revert_at"] = "2026-11-02T09:10:00Z"
			}
		case hostchange.ResultRestored:
			row["error"] = "the check\x1b[31m failed"
		}
		rows = append(rows, row)
	}
	b, _ := json.Marshal(rows)
	return string(b)
}

// offerModel is the proposals page with the profile of the control station. root answers preview and, with --confirm, run.
func offerModel(t *testing.T, lang i18n.Lang, width, rows int, preview profileoffer.Preview, h *fakeHostProposals, run string) (*Model, *fakeRoot) {
	t.Helper()
	m, f := systemModel(t, lang, width, rows)
	useOffer(t, m, f, h, preview, run)
	return m, f
}

func useOffer(t *testing.T, m *Model, f *fakeRoot, h *fakeHostProposals, preview profileoffer.Preview, run string) {
	t.Helper()
	m.hostReg = hostchange.Default()
	f.runErr = errors.New("exit status 2")
	f.reports = func(argv []string) string {
		if slices.Contains(argv, "--confirm") {
			return run
		}
		return jsonOf(t, preview)
	}
	toProposalsPage(t, m, h)
}

// sheetText is the whole open sheet.
func sheetText(m *Model) string {
	return flat(strings.Join(append(m.questionLines(m.modal.question, m.modal.consequence, 200, true), m.modal.body(200)...), "\n"))
}

func confirmed(f *fakeRoot) []string {
	var out []string
	for _, r := range f.reqs {
		if slices.Contains(r.Args, "--confirm") {
			out = append(out, strings.Join(r.Args, " "))
		}
	}
	return out
}

func TestTheProfileOfAControlStationIsShownBeforeAnythingIsRead(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"The new web hosts.", "control station office", "Proposed profile for the layer Role, word for word", "> # web hosts", "> port: 40222"},
		i18n.German:  {"Leitstelle office", "Vorgeschlagenes Profil für die Ebene Rolle, im Wortlaut", "> # web hosts"},
	} {
		h := offerProposals(t, offerText)
		m, f := offerModel(t, lang, wideWidth, 60, demoOffer(t, h), h, "")
		contains(t, m, map[i18n.Lang]string{i18n.English: "profile", i18n.German: "Profil"}[lang])
		if strings.Contains(m.render(), control.ProposalKindStationProfile) {
			t.Fatalf("the list shows the bare kind:\n%s", m.render())
		}
		send(m, "enter")
		lacks(t, "the view", sheetText(m), want...)
		if len(f.reqs) != 0 {
			t.Fatalf("something ran before an answer: %v", f.reqs)
		}
	}
}

func TestApprovingAProfileShowsItsWholeEffect(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"Assign the profile of the control station office to the layer Role", "> # web hosts", "From control station camp", "- ssh: {harden: false}", "+ ssh:",
			"updates, from the layer Base", "The host differs: automatic updates are off", "Assign the profile to the layer role.", "write /etc/qhost/profile/role.yaml",
			"[x] Change 1 of 5: updates", "$ apt-get install unattended-upgrades", "This change cannot be undone.", "[x] Change 2 of 5: admin, user.create", "decides who gets into this host",
			"SSH key of demo-user", "enter the initial password", "Reason in the firewall: old app", "Listening on it: demo-web", "within 10m", "[-] Change 5 of 5: firewall, firewall.enable",
			"Not in this approval", "firewall: Open, but not in the profile, to close by hand: 3000:3010/tcp", "sudo qhost host apply --proposal h-0010"},
		i18n.German: {"Das Profil der Control station office der Ebene Rolle zuweisen", "Von Control station camp", "[x] Änderung 1 von 5", "Zugang: Diese Änderung entscheidet",
			"[-] Änderung 5 von 5", "Nicht in dieser Freigabe", "von Hand zu schließen: 3000:3010/tcp"},
	} {
		h := offerProposals(t, offerText)
		m, f := offerModel(t, lang, wideWidth, 40, demoOffer(t, h), h, "")
		send(m, "y")
		if m.modal == nil {
			t.Fatalf("no sheet: %s", toldFailure(m))
		}
		lacks(t, "the approval", sheetText(m), want...)
		if len(f.reqs) != 1 || strings.Join(f.reqs[0].Args, " ") != "host apply --proposal h-0010 --fingerprint "+h.list[0].Fingerprint+" --plan --output json" {
			t.Fatalf("read with %v", f.reqs)
		}
	}
}

func TestAChangeIsLeftOutByKeyAndByClick(t *testing.T) {
	h := offerProposals(t, offerText)
	m, f := offerModel(t, i18n.English, wideWidth, 30, demoOffer(t, h), h, offerRows("applied", "left-out", "applied", "left-out", "applied"))
	send(m, "y")
	if strings.Contains(m.render(), "Change 1 of 5") {
		t.Fatal("the changes are in sight, so this proves nothing about the scrolling")
	}
	send(m, "space")
	contains(t, m, "▸ [x] Change 1 of 5") // the first press only shows the change
	send(m, "tab", "space")
	contains(t, m, "▸ [ ] Change 2 of 5", "Left out: this change does not run")
	m.mouseOn = true
	if strings.Contains(m.render(), "Change 5 of 5") {
		t.Fatal("the last change is in sight, so this proves nothing about the wheel")
	}
	for !strings.Contains(m.render(), "Change 5 of 5") {
		top := m.modal.view.Offset()
		wheelAt(m, 10, 10, tea.MouseWheelDown)
		if m.modal.view.Offset() == top {
			t.Fatal("the wheel ends before the last change")
		}
	}
	clickOn(t, m, "Change 4 of 5")
	contains(t, m, "▸ [ ] Change 4 of 5")
	// Without the change before it, the one that waited runs.
	lacks(t, "the sheet", sheetText(m), "[x] Change 5 of 5", "--without 2 --without 4")
	send(m, "shift+tab", "space", "space")
	contains(t, m, "▸ [x] Change 3 of 5")
	send(m, "y")
	want := "host apply --proposal h-0010 --fingerprint " + h.list[0].Fingerprint + " --expect-effect effect-1 --without 2 --without 4 --confirm --output json"
	if got := confirmed(f); len(got) != 1 || got[0] != want {
		t.Fatalf("ran %v, want %s", got, want)
	}
	lacks(t, "the result", sheetText(m), "Matched: 3, failed: 0, open: 3.", "open, left out")
}

func TestAProfileWithANewAdministratorAsksForItsPasswordFirst(t *testing.T) {
	for _, area := range []string{"host", "inbox"} {
		h := offerProposals(t, offerText)
		m, f := offerModel(t, i18n.English, wideWidth, 60, demoOffer(t, h), h, offerRows("applied", "applied", "applied", "applied", "waits"))
		if area == "inbox" {
			send(m, "go:inbox")
		}
		send(m, "y", "y")
		if m.set.form == nil || len(confirmed(f)) != 0 {
			t.Fatalf("no form, or a run before the password: %v", f.reqs)
		}
		send(m, seq(typed(hiddenA), keys("down"), typed(hiddenA), keys("ctrl+s"))...)
		if m.modal == nil || m.set.form != nil {
			t.Fatalf("no question after the password:\n%s", m.render())
		}
		contains(t, m, "run 4 changes")
		noLeak(t, m.render(), hiddenA)
		send(m, "y")
		if got := confirmed(f); len(got) != 1 || strings.Contains(got[0], hiddenA) {
			t.Fatalf("ran %v", got)
		}
		if len(f.stdins) == 0 || !bytes.Equal(f.stdins[len(f.stdins)-1], []byte(hiddenA+"\n")) {
			t.Fatalf("%d inputs, the last is not the password", len(f.stdins))
		}
		lacks(t, "the result", sheetText(m), "Matched: 4, failed: 0, open: 2.", "through port 40222", "sudo qhost host confirm", "waits for the confirmation")
	}
}

func TestAProfileWhoseStateChangedIsShownAgain(t *testing.T) {
	h := offerProposals(t, offerText)
	now := demoOffer(t, h)
	now.Effect = "effect-2"
	now.Changes = slices.Delete(now.Changes, 0, 1)
	for i := range now.Changes {
		now.Changes[i].Number = i + 1
	}
	m, f := offerModel(t, i18n.English, wideWidth, 60, demoOffer(t, h), h, jsonOf(t, now))
	send(m, "y", "tab", "tab", "space", "y")
	if len(confirmed(f)) != 1 || m.modal == nil {
		t.Fatalf("ran %v, sheet %v", confirmed(f), m.modal)
	}
	// The new administrator was left out and stays so under its new number.
	lacks(t, "the new state", sheetText(m), "is not what was shown before, so nothing ran", "[ ] Change 1 of 4: admin", "[x] Change 2 of 4", "--expect-effect effect-2 --without 1 ")
	contains(t, m, "is not what was shown before")
}

func TestAnInterruptedProfileSaysWhatStaysAndLeadsToTheProfilesPage(t *testing.T) {
	h := offerProposals(t, offerText)
	m, f := offerModel(t, i18n.English, wideWidth, 60, demoOffer(t, h), h, offerRows("applied", "left-out", "restored", "not-reached", "waits"))
	m.set.profiles.loaded, m.set.profilePage.drift = true, map[string]control.ProfileDrift{"ssh": {}}
	send(m, "y", "tab", "tab", "space", "y")
	if len(confirmed(f)) != 1 {
		t.Fatalf("ran %v", f.reqs)
	}
	text := sheetText(m)
	lacks(t, "the result", text, "Matched: 1, failed: 1, open: 4.", "Settings > Profiles compares the host again", "open, not reached", `the check\x1b[31m failed`)
	if strings.Contains(text, "takes it back") {
		t.Error("a change that does not stand is offered for an undo")
	}
	if m.set.profilePage.drift != nil || m.set.profiles.loaded {
		t.Error("the Profiles page would show the comparison from before the run")
	}
	send(m, "c")
	if m.tabArea() != areaPlatform || m.set.page != pageProfiles || m.modal != nil {
		t.Fatalf("area %s, page %s", m.tabArea(), m.set.page)
	}
}

func TestAProfileThatWasNotAssignedSaysSo(t *testing.T) {
	h := offerProposals(t, offerText)
	m, _ := offerModel(t, i18n.English, wideWidth, 60, demoOffer(t, h), h, `[{"change":0,"result":"failed","error":"no space left"},{"change":1,"result":"not-reached"}]`)
	send(m, "y", "tab", "tab", "space", "y")
	lacks(t, "the result", sheetText(m), "was not assigned to the layer Role", "No change of the host ran", "no space left")
}

func TestAProfileIsNotApprovedBesideAChangeThatWaits(t *testing.T) {
	h := offerProposals(t, offerText)
	m, f := offerModel(t, i18n.English, wideWidth, 60, demoOffer(t, h), h, "")
	m.rev.list = []roothelper.OpenOrder{{ID: "demo", Made: m.now(), At: m.now().Add(time.Minute)}}
	send(m, "y")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("read %v", f.reqs)
	}
	contains(t, m, "waits for its confirmation")
}

func TestAProfileThatRootRefusesNamesTheReason(t *testing.T) {
	h := offerProposals(t, offerText)
	m, f := offerModel(t, i18n.English, wideWidth, 60, demoOffer(t, h), h, "")
	f.reports, f.stderr = func([]string) string { return "" }, "qhost: change-refused: refused: the control station was removed\n"
	send(m, "y")
	lacks(t, "the message", dialogText(m), "Reading as root failed", "the control station was removed")
}

func TestAProfileWithControlCharactersOrAnotherFingerprintIsNotApproved(t *testing.T) {
	for name, tt := range map[string]struct{ text, want string }{
		"control character": {"format: 1\n# \x1b[31mred\n", "holds a control character"},
		"other content":     {offerText, "does not belong to its content"},
		"password":          {"format: 1\nadmin:\n  user: demo-user\n  password: demo\n", "holds a password"},
	} {
		h := offerProposals(t, tt.text)
		if name == "other content" {
			h.raw["h-0010"] = json.RawMessage(`{"layer":"role","profile":"format: 1\n"}`)
		}
		m, f := offerModel(t, i18n.English, wideWidth, 60, demoOffer(t, h), h, "")
		send(m, "enter")
		contains(t, m, tt.want)
		if strings.Contains(m.render(), "red") && name == "control character" {
			t.Errorf("%s: the refused text is shown", name)
		}
		send(m, "y", "esc", "y")
		if len(f.reqs) != 0 {
			t.Errorf("%s: ran %v", name, f.reqs)
		}
	}
	// What root answers is foreign too.
	h := offerProposals(t, offerText)
	p := demoOffer(t, h)
	p.Profile, p.Changes[0].Sentence, p.Open[0].Message, p.Replaces.Diff[0] = "format: 1\n#\x1b]0;x\a", "a\x1b[2Jb", "c\x1b[2Jd", "- \x1b[2J"
	m, _ := offerModel(t, i18n.English, wideWidth, 60, p, h, "")
	send(m, "y")
	if text := strings.Join(m.modal.body(200), "\n"); strings.Contains(text, "\x1b[2J") || strings.Contains(text, "\x1b]0") || !strings.Contains(text, `a\x1b[2Jb`) {
		t.Fatalf("control characters reach the terminal: %q", text)
	}
}

func TestAProfileTakesNoTickAndNoPartInABatch(t *testing.T) {
	h := offerProposals(t, offerText)
	info := h.list[0]
	m, root := batchModel(t, newInboxBackend(), h, nil)
	for i, id := range m.inbox.list.Shown() {
		if m.inbox.rows[id].ref == (propRef{host: true, id: info.ID}) {
			tickRows(m, i)
		}
	}
	if n := m.tickedCount(); n != 0 {
		t.Fatalf("%d ticked", n)
	}
	contains(t, m, "A profile is decided on its own")
	it := &batchItem{inboxRow: inboxRow{ref: propRef{host: true, id: info.ID}, info: info}, fingerprint: info.Fingerprint, verdict: batchReady}
	m.batch = &propBatch{gen: 1, page: "inbox", items: []*batchItem{it}}
	drain(m, m.batchStep(m.batch))
	if len(root.bgs) != 0 || it.verdict != batchExcluded || it.why != m.text.Lookup(textBatchOffer) {
		t.Fatalf("ran %v, verdict %v: %s", commandsRun(root), it.verdict, it.why)
	}
}

func TestProfilesPageNamesTheControlStationOfALayer(t *testing.T) {
	for lang, want := range map[i18n.Lang]string{i18n.English: "From control station office", i18n.German: "Von Control station office"} {
		m, _, root := profileModel(t, lang, map[profile.Layer]string{profile.LayerRole: profileRoleText})
		writeOrigin(t, root, profile.LayerRole, profile.Origin{Station: "office"})
		send(m, "R")
		contains(t, m, want)
	}
}

func TestGoldenProfileOffer(t *testing.T) {
	sheet := func(run string, keys ...string) func(*testing.T, *Model) {
		return func(t *testing.T, m *Model) {
			h := offerProposals(t, offerText)
			f := &fakeRoot{}
			m.root = f.hook()
			useOffer(t, m, f, h, demoOffer(t, h), run)
			send(m, keys...)
		}
	}
	goldenSystem(t, "system.offer.view", sheet("", "enter"))
	goldenSystem(t, "system.offer.approve", sheet("", "y"))
	goldenSystem(t, "system.offer.changes", sheet("", "y", "tab", "tab", "space"))
	goldenSystem(t, "system.offer.result", sheet(offerRows("applied", "left-out", "applied", "applied", "waits"), "y", "tab", "tab", "space", "y"))
}

func writeOrigin(t *testing.T, root string, l profile.Layer, o profile.Origin) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, profile.Dir, l.OriginFile()), o.Encode(), 0o640); err != nil {
		t.Fatal(err)
	}
}
