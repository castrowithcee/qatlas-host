package tui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlview"
)

var (
	_ controlview.ProfileProposer = (*HostChannel)(nil)
	_ controlview.ProfileRepo     = (*HostChannel)(nil)
)

// fakeProfiles is what a fakeHosts answers about profiles and what it was sent. states are the answers by host, for the
// look before and for the sending; a host without one takes the profile.
type fakeProfiles struct {
	asked, sent []control.ProfileProposeArgs
	before      map[string]control.ProfileHost
	after       map[string]control.ProfileHost
	err         error
	repo        control.ProfileSourceResult
	repoErr     error
	files       map[string]control.ProfileSourceFileResult
}

func (f *fakeHosts) ControlProposeProfile(_ context.Context, a control.ProfileProposeArgs) (res control.ProfileProposeResult, err error) {
	p, answers := &f.profiles, f.profiles.before
	usual := control.ProfileHost{State: control.ProfileHostReady}
	if a.Confirm {
		p.sent, answers = append(p.sent, a), p.after
		usual = control.ProfileHost{State: control.ProfileHostSubmitted, ID: "hp-7"}
		if p.err != nil {
			return res, p.err
		}
	} else {
		p.asked = append(p.asked, a)
	}
	for _, name := range a.Hosts {
		h, ok := answers[name]
		if !ok {
			h = usual
		}
		h.Name = name
		res.Hosts = append(res.Hosts, h)
	}
	return res, nil
}

func (f *fakeHosts) ProfileSource(context.Context) (control.ProfileSourceResult, error) {
	return f.profiles.repo, f.profiles.repoErr
}

func (f *fakeHosts) ProfileSourceFile(_ context.Context, a control.ProfileSourceFileArgs) (control.ProfileSourceFileResult, error) {
	return f.profiles.files[a.Path], nil
}

const demoProfile = "format: 1\nareas:\n  - deploy\nrecipes:\n  - tmux\n"

// demoProfileHosts are invented hosts of which web, spare, far and slow take a profile, old has an earlier release and the
// rest only the role read, with a Git repository of two files, one of which does not fit.
func demoProfileHosts() *fakeHosts {
	h := demoProposeHosts()
	up := h.res.Hosts[0]
	up.Version.Value = control.StationProfileSince
	h.res.Hosts[0] = up
	for _, name := range []string{"spare.example.org", "far.example.org", "slow.example.org", "old.example.org"} {
		more := up
		more.Name, more.Address = name, name
		switch name {
		case "old.example.org":
			more.Version.Value = "v0.11.0"
		case "spare.example.org", "far.example.org":
			more.Group = "Family"
		}
		h.res.Hosts = append(h.res.Hosts, more)
	}
	h.profiles.repo = control.ProfileSourceResult{Set: true, Files: []control.ProfileSourceFile{{Path: "roles/web.yaml", Fits: true},
		{Path: "roles/draft.yaml", Problem: "it holds a password"}}}
	h.profiles.files = map[string]control.ProfileSourceFileResult{"roles/web.yaml": {Path: "roles/web.yaml", Fits: true, Content: demoProfile}}
	return h
}

// profileToPreview leads from Control to the look at the second shipped profile for the marked host and the group Family.
var profileToPreview = []string{"F", "home", "down", "space", "enter", "down", "enter", "ctrl+s"}

// profileSendCases are the pages, the form and the question of a profile to send.
func profileSendCases() []screenCase {
	return []screenCase{
		{id: "control/control/profilehosts", open: controlOpen(demoProfileHosts, "F")},
		{id: "control/control/profilepick", open: controlOpen(demoProfileHosts, "F", "enter")},
		{id: "title:title.ctlprofile", window: true, open: controlOpen(demoProfileHosts, "F", "enter", "enter")},
		{id: "control/control/profilepreview", open: controlOpen(demoProfileHosts, profileToPreview...)},
		{id: "title:title.ctlprofilesend", window: true, open: controlOpen(demoProfileHosts, seq(profileToPreview, keys("enter"))...)},
		{id: "control/control/profileresult", open: controlOpen(demoProfileHosts, seq(profileToPreview, keys("enter", "y"))...)},
	}
}

func TestSendAProfileToSeveralHosts(t *testing.T) {
	h := demoProfileHosts()
	h.profiles.before = map[string]control.ProfileHost{"far.example.org": {State: control.ProfileHostNotReached, Code: control.CodeCoupledUnreachable}}
	h.profiles.after = map[string]control.ProfileHost{"spare.example.org": {State: control.ProfileHostUnclear, Code: control.CodeCoupledUnclear}}
	m := movesModel(t, i18n.English, h, wideWidth, 60, "F")
	contains(t, m, "1 ticked", "All that take a profile", "Group Family", "role read only", "needs "+control.StationProfileSince)
	send(m, profileToPreview[1:]...)
	contains(t, m, "Send web-host-traefik", "Role", "web.example.org: takes the profile", "far.example.org: not reached", "Text of the profile", "format: 1")
	send(m, "enter")
	contains(t, m, "Propose the profile web-host-traefik for the layer Role?", "Hosts that get it: 2.", "spare.example.org", "nothing about the origin")
	send(m, "n")
	if len(h.profiles.sent) != 0 {
		t.Fatalf("cancelled, but sent %+v", h.profiles.sent)
	}
	lists := h.lists
	send(m, "enter", "y")
	if len(h.profiles.sent) != 1 {
		t.Fatalf("sent %d times", len(h.profiles.sent))
	}
	a := h.profiles.sent[0]
	if !slices.Equal(a.Hosts, []string{"web.example.org", "spare.example.org"}) || a.Layer != "role" || !strings.HasPrefix(a.Profile, "format: 1") {
		t.Fatalf("sent %+v", a)
	}
	if raw, _ := json.Marshal(a); strings.Contains(string(raw), "web-host-traefik") {
		t.Fatalf("the name of the profile was sent: %s", raw)
	}
	contains(t, m, "Hosts that have the proposal: 1 of 3.", "web.example.org: has the proposal hp-7", "spare.example.org: unclear", "may have arrived",
		"far.example.org: not reached", "Nothing is sent again by itself")
	send(m, "R", "enter", "esc")
	if len(h.profiles.sent) != 1 || h.lists != lists || m.ctl.HelpState() != "" {
		t.Fatalf("sent %d times, page %q", len(h.profiles.sent), m.ctl.HelpState())
	}
}

func TestAHostThatTakesNoProfileCannotBeTicked(t *testing.T) {
	h := demoProfileHosts()
	m := movesModel(t, i18n.English, h, wideWidth, 60, "F", "space", "enter")
	contains(t, m, "Tick at least one host first.")
	send(m, "end", "space")
	contains(t, m, "Runs v0.11.0 and needs "+control.StationProfileSince+" or newer.")
	send(m, "enter")
	contains(t, m, "Tick at least one host first.")
	send(m, "home", "space", "enter")
	contains(t, m, "Ticked hosts: 4")
	send(m, "esc")
	contains(t, m, "4 ticked")
}

func TestSendAProfileFromTheViewOfAHostAndItsRepository(t *testing.T) {
	h := demoProfileHosts()
	m := movesModel(t, i18n.English, h, wideWidth, 60, "enter", "F", "enter")
	contains(t, m, "Ticked hosts: 1", "roles/web.yaml", "Git repository", "Cannot be sent: it holds a password")
	send(m, "end", "up", "enter")
	contains(t, m, "Cannot be sent: it holds a password")
	if m.set.form != nil {
		t.Fatal("a file that does not fit opened the form")
	}
	send(m, "up", "enter", "ctrl+s")
	contains(t, m, "Choose the layer the profile is for.")
	send(m, seq(keys("pick:next", "pick:next", "down"), typed("tidy k"), keys("ctrl+s"))...)
	contains(t, m, "Send roles/web.yaml", "Reason", "tidy k", "- tmux")
	lists := h.lists
	send(m, "enter", "y")
	if a := h.profiles.sent[0]; a.Layer != "role" || a.Profile != demoProfile || a.Reason != "tidy k" || !slices.Equal(a.Hosts, []string{"web.example.org"}) {
		t.Fatalf("sent %+v", a)
	}
	if h.lists != lists+1 {
		t.Fatal("the proposals of the open host were not read again")
	}
	h.profiles.repoErr = client.ErrNotRunning
	m = movesModel(t, i18n.English, h, wideWidth, 60, "F", "enter")
	contains(t, m, "The Git repository for profiles cannot be read.", "secure-base")
}

func TestAProfileFromAFileIsCheckedBeforeAnyHostIsAsked(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for name, tc := range map[string]struct{ path, want string }{
		"missing":  {filepath.Join(dir, "none.yaml"), "no such file"},
		"invalid":  {write("bad.yaml", "format: 1\nareas: 7\n"), "areas"},
		"password": {write("secret.yaml", "format: 1\nadmin:\n  user: demo\n  password: an-invented-word\n"), "password"},
	} {
		t.Run(name, func(t *testing.T) {
			h := demoProfileHosts()
			m := movesModel(t, i18n.English, h, wideWidth, 60, seq(keys("F", "enter", "end", "enter"), typed(tc.path), keys("down", "pick:next", "ctrl+s"))...)
			containsFlat(t, m, "This profile is not sent", tc.want)
			send(m, "enter", "R", "enter")
			if len(h.profiles.asked)+len(h.profiles.sent) != 0 || m.modal != nil {
				t.Fatalf("asked %d hosts, question %v", len(h.profiles.asked), m.modal != nil)
			}
			if strings.Contains(m.render(), "an-invented-word") {
				t.Fatal("the screen shows the password")
			}
		})
	}
}

func TestEveryStateOfAProfileOnAHostHasItsWords(t *testing.T) {
	for want, answer := range map[string]control.ProfileHost{
		"web.example.org: role read only":      {State: control.ProfileHostReadOnly, Code: control.CodeCoupledReadOnly},
		"web.example.org: needs v9.9.9":        {State: control.ProfileHostTooOld, Code: control.CodeCoupledUnsupported, NeedsVersion: "v9.9.9"},
		"up to the format version 1":           {State: control.ProfileHostFormat, HostFormat: 1},
		"The host does not accept the key":     {State: control.ProfileHostNotReached, Code: control.CodeCoupledRejected},
		"The host refused: no such recipe":     {State: control.ProfileHostRefused, Code: control.CodeCoupledRefused, Message: "no such recipe"},
		"The request may have arrived.":        {State: control.ProfileHostUnclear, Code: control.CodeCoupledUnclear},
		"web.example.org: takes the profile":   {State: control.ProfileHostReady},
		"No ticked host takes the profile now": {State: control.ProfileHostNotReached, Code: control.CodeCoupledTimeout},
	} {
		h := demoProfileHosts()
		h.profiles.before = map[string]control.ProfileHost{"web.example.org": answer}
		m := movesModel(t, i18n.English, h, wideWidth, 60, "F", "enter", "enter", "ctrl+s")
		containsFlat(t, m, want)
		send(m, "enter")
		if asks := m.modal != nil; asks != (answer.State == control.ProfileHostReady) {
			t.Errorf("%s: question %v", answer.State, asks)
		}
	}
}

func TestALostAnswerToAProfileSaysItMayHaveArrived(t *testing.T) {
	h := demoProfileHosts()
	h.profiles.err = errors.New("connection reset")
	m := movesModel(t, i18n.English, h, wideWidth, 60, seq(profileToPreview, keys("enter", "y"))...)
	containsFlat(t, m, "connection reset", "The hosts may have the profile already.")
	h.profiles.err = &control.Error{Code: control.CodeControlAreaOff, Message: "off"}
	m = movesModel(t, i18n.English, h, wideWidth, 60, seq(profileToPreview, keys("enter", "y"))...)
	if screen := flat(m.render()); strings.Contains(screen, "may have the profile") || !strings.Contains(screen, "area control is off") {
		t.Fatalf("a refusal shows as unclear:\n%s", m.render())
	}
}

func TestTheResultOfAProfileComesAfterItsPageWasLeft(t *testing.T) {
	m := movesModel(t, i18n.English, demoProfileHosts(), wideWidth, 60, seq(profileToPreview, keys("enter"))...)
	cmd := pressKey(m, "y")
	contains(t, m, "Sending the profile. Hosts: 3")
	send(m, "esc")
	drain(m, cmd)
	contains(t, m, "Hosts that have the proposal: 3 of 3.")
	if left := m.msgs.Inbox.Entries(); len(left) != 0 {
		t.Fatalf("a complete result stays in the messages: %v", left)
	}
}

func TestAProfileThatDidNotReachEveryHostStaysInTheMessages(t *testing.T) {
	h := demoProfileHosts()
	h.profiles.after = map[string]control.ProfileHost{"far.example.org": {State: control.ProfileHostFailed}}
	m := movesModel(t, i18n.English, h, wideWidth, 60, seq(profileToPreview, keys("enter"))...)
	cmd := pressKey(m, "y")
	send(m, "esc")
	drain(m, cmd)
	if left := m.msgs.Inbox.Entries(); len(left) != 1 || !strings.Contains(left[0].Title, "Hosts that have the proposal: 2 of 3.") {
		t.Fatalf("the messages hold %v", left)
	}
}

func TestTheTextOfAProfileScrollsWithKeysAndWheel(t *testing.T) {
	m := movesModel(t, i18n.English, demoProfileHosts(), 80, 24, profileToPreview...)
	m.mouseOn = true
	top := m.render()
	wheelAt(m, 10, 12, tea.MouseWheelDown)
	wheeled := m.render()
	if wheeled == top {
		t.Fatal("the wheel did not scroll")
	}
	send(m, "end")
	if m.render() == wheeled {
		t.Fatal("the key end did not scroll")
	}
}

func TestTheProposalsShowWhatBecameOfAProfile(t *testing.T) {
	for want, p := range map[string]control.StationProposal{
		"open: Profile for the layer Role":                                {State: control.ProposalOpen},
		"rejected: Profile for the layer Role":                            {State: control.ProposalRejected},
		"matched: Profile for the layer Role":                             {State: control.ProposalApplied, Profile: &control.StationProfile{Result: &control.ProposalProfileOutcome{Aligned: 2}}},
		"partly matched, open differences: 3: Profile for the layer Role": {State: control.ProposalApplied, Profile: &control.StationProfile{Result: &control.ProposalProfileOutcome{Open: 3}}},
		"approved, without a result: Profile for the layer Role":          {State: control.ProposalApplied},
	} {
		h := demoProfileHosts()
		if p.Profile == nil {
			p.Profile = &control.StationProfile{}
		}
		p.ID, p.Action, p.Profile.Layer, p.Submitted = "hp-7", "profile.receive", "role", at(28, 9, 0)
		h.props, h.stackProps = []control.StationProposal{p}, nil
		contains(t, movesModel(t, i18n.English, h, wideWidth, 80, "enter"), want)
	}
}

func TestControlProfileGoldens(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			for page, keys := range map[string][]string{"hosts": {"F"}, "pick": {"F", "enter"}, "preview": profileToPreview,
				"result": seq(profileToPreview, keys("enter", "y"))} {
				t.Run(page+"."+name+"."+size, func(t *testing.T) {
					h := demoProfileHosts()
					h.profiles.after = map[string]control.ProfileHost{"spare.example.org": {State: control.ProfileHostUnclear, Code: control.CodeCoupledUnclear},
						"far.example.org": {State: control.ProfileHostRefused, Code: control.CodeCoupledRefused, Message: "an unknown recipe"}}
					m := movesModel(t, lang, h, dim[0], dim[1], keys...)
					m.now = func() time.Time { return testNow }
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, "control.profile."+page+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}

// A host that was shown as direct assigns the profile through the command, one that was shown as proposal stays one.
func TestAProfileIsAssignedDirectlyWherePermitted(t *testing.T) {
	h := demoProfileHosts()
	direct := control.ProfileHost{State: control.ProfileHostReady, Way: control.ProfileWayDirect}
	h.profiles.before = map[string]control.ProfileHost{"web.example.org": direct,
		"spare.example.org": {State: control.ProfileHostReady, Way: control.ProfileWayProposal},
		"far.example.org":   {State: control.ProfileHostNotReached, Code: control.CodeCoupledUnreachable}}
	m := movesModel(t, i18n.English, h, wideWidth, 60, profileToPreview...)
	contains(t, m, "web.example.org: assigns the profile directly", "spare.example.org: takes the profile as a proposal", "Directly means")
	root := &fakeRoot{report: `{"layer":"role","hosts":[` +
		`{"name":"web.example.org","state":"done","way":"direct","id":"h-0123456789abcdef","aligned":2,"waiting":3,"open":0,"number":"7","reason":""},` +
		`{"name":"spare.example.org","state":"submitted","way":"proposal","id":"hp-8","reason":""}]}`}
	m.root = root.hook()
	send(m, "enter")
	contains(t, m, "Assigned directly: 1. As a proposal: 1.", "web.example.org: directly", "spare.example.org: as a proposal", "--direct=web.example.org")
	send(m, "y")
	want := []string{"control", "propose", "profile", "role", "--file=-", "--host=web.example.org", "--direct=web.example.org",
		"--host=spare.example.org", "--confirm", "--output", "json"}
	if len(root.reqs) == 0 || !slices.Equal(root.reqs[len(root.reqs)-1].Args, want) || string(root.stdins[len(root.stdins)-1]) != h.profiles.asked[0].Profile || len(h.profiles.sent) != 0 {
		t.Fatalf("requests %+v, sent %+v", root.reqs, h.profiles.sent)
	}
	contains(t, m, "Hosts that assigned the profile directly: 1, hosts with the proposal: 1, of 3.", "web.example.org: assigned directly",
		"Matched directly: 2, waiting for an approval: 3, still open: 0.", "The waiting changes are the proposal h-0123456789abcdef.", "spare.example.org: has the proposal hp-8")
}

func TestAProfileCommandWithoutAnAnswerIsNotSentAgain(t *testing.T) {
	h := demoProfileHosts()
	h.profiles.before = map[string]control.ProfileHost{"web.example.org": {State: control.ProfileHostReady, Way: control.ProfileWayDirect}}
	m := movesModel(t, i18n.English, h, wideWidth, 60, profileToPreview...)
	root := &fakeRoot{runErr: errors.New("exit status 1")}
	m.root = root.hook()
	send(m, "enter", "y")
	contains(t, m, "The hosts may have the profile already.")
	ran := len(root.reqs)
	send(m, "enter", "R")
	if len(root.reqs) != ran || len(h.profiles.sent) != 0 {
		t.Fatalf("sent again: %+v", root.reqs)
	}
}
