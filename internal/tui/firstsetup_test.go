package tui

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// fakeSetup is an invented host for the page: what Detect reads, the keys of root, whether a new login shows and the
// port of this login.
type fakeSetup struct {
	st      firstsetup.State
	keys    []hostchange.Key
	session bool
	login   int
	asked   []time.Time
	uids    []int
	// areaSet records the choices of the purpose areas written.
	areaSet []fsAreaChange
}

func (h *fakeSetup) source(acting int) *FirstSetup {
	return &FirstSetup{
		Detect:   func(context.Context) (firstsetup.State, error) { return h.st, nil },
		RootKeys: func() ([]hostchange.Key, error) { return h.keys, nil },
		NewSession: func(uid int, since time.Time) (bool, error) {
			h.uids, h.asked = append(h.uids, uid), append(h.asked, since)
			return h.session, nil
		},
		LoginPort:   func() (int, error) { return h.login, nil },
		SuggestPort: func() int { return 24680 },
		ActingUID:   acting,
		SetArea:     func(area string, on bool) error { h.areaSet = append(h.areaSet, fsAreaChange{area, on}); return nil },
	}
}

func fsUser(name string, uid int, admin, locked bool, keys int) hostadmin.User {
	expired := false
	u := hostadmin.User{Name: name, UID: uid, Admin: admin, Locked: &locked, Expired: &expired}
	for range keys {
		u.SSHKeys = append(u.SSHKeys, hostadmin.SSHKey{})
	}
	return u
}

// freshHost is a host right after the installation: root only, SSH open on port 22.
func freshHost() firstsetup.State {
	return firstsetup.State{Users: []hostadmin.User{fsUser("root", 0, false, false, 1)}, Ports: []int{22}}
}

// withAdmin adds the complete administrator demo-admin.
func withAdmin(st firstsetup.State) firstsetup.State {
	st.Users = append(slices.Clone(st.Users), fsUser("demo-admin", 1001, true, false, 1))
	st.Admin = "demo-admin"
	return st
}

// securedHost has every required step done and SSH on the port given.
func securedHost(ports ...int) firstsetup.State {
	st := withAdmin(freshHost())
	st.Users[0] = fsUser("root", 0, false, true, 1)
	st.Hardened, st.RootLocked, st.Ports, st.Port = true, true, ports, firstsetup.PortMoved
	if slices.Equal(ports, []int{22}) {
		st.Port = firstsetup.PortDefault
	}
	return st
}

// setupModel is the interface as qhost setup starts it, as root behind the sudo of acting.
func setupModel(t *testing.T, lang i18n.Lang, width, rows, acting int, h *fakeSetup) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), width, rows)
	m.euid = func() int { return 0 }
	f := &fakeRoot{root: true}
	f.reports = func(argv []string) string {
		if i := slices.Index(argv, "--"); i >= 0 {
			return appliedReport(argv[i+1])
		}
		return `{"journal_id":"demo-trial"}`
	}
	m.root = f.hook()
	m.startFirstSetup(h.source(acting))
	drain(m, m.showSecurity())
	return m, f
}

func fsHasNot(t *testing.T, what, screen string, words ...string) {
	t.Helper()
	for _, w := range words {
		if strings.Contains(screen, w) {
			t.Errorf("%s shows %q:\n%s", what, w, screen)
		}
	}
}

func TestFirstSetupCreatesTheAdministratorAndWaitsForItsLogin(t *testing.T) {
	key, err := hostchange.ParseKey(demoKey(t, 3))
	if err != nil {
		t.Fatal(err)
	}
	h := &fakeSetup{st: freshHost(), keys: []hostchange.Key{key}}
	m, f := setupModel(t, i18n.English, wideWidth, 40, 0, h)
	lacks(t, "page", flat(m.render()), "Administrator with SSH key: open", "Password of root locked: open", "create administrator")
	send(m, "enter")
	if m.set.form == nil || m.set.form.kind != formFsAdmin {
		t.Fatalf("no form:\n%s", m.render())
	}
	lacks(t, "form", flat(m.render()), "Keys of root", key.Fingerprint)
	m.submitFsAdmin(m.set.form, map[kittui.FieldID]kittui.FormValue{fieldUserName: {Text: "demo-admin"}, fieldFsRootKeys: {Selected: []kittui.ChoiceID{"0"}}})
	screen := flat(m.render())
	lacks(t, "question", screen, "Create the user demo-admin?", "useradd", "chage -d 0 demo-admin", "Then: Make demo-admin an administrator",
		"usermod -aG sudo,qhost demo-admin", "Then: Store the SSH key "+key.Fingerprint, "must choose a new password", "shown only this once")
	password := regexp.MustCompile(`shown only this once: (\S+)`).FindStringSubmatch(screen)
	if len(password) != 2 || len(password[1]) != 20 {
		t.Fatalf("no random password in the question:\n%s", screen)
	}
	h.st = withAdmin(freshHost())
	send(m, "y")
	if got, want := applyActions(f), []string{"user.create demo-admin", "user.set-admin demo-admin on", "user.add-key demo-admin"}; !slices.Equal(got, want) {
		t.Fatalf("ran %q, want %q", got, want)
	}
	secretsOnStdinOnly(t, f, password[1], key.Line)
	send(m, "esc")
	screen = flat(m.render())
	lacks(t, "wait", screen, "Administrator with SSH key: demo-admin", "Test the login now", "admin@<this host>")
	fsHasNot(t, "the wait", screen, password[1], "harden SSH")
	timersOf[m].fire(t, m)
	if len(h.asked) != 1 || !h.asked[0].Equal(testNow) || h.uids[0] != 1001 {
		t.Fatalf("asked for a login of %v since %v", h.uids, h.asked)
	}
	h.session = true
	timersOf[m].fire(t, m)
	screen = flat(m.render())
	lacks(t, "after the login", screen, "Login with the key tested: done", "The login as demo-admin works", "sudo qhost setup")
	if len(applyActions(f)) != 3 || m.fsKey() != "" {
		t.Fatalf("the session of root goes on after the test: %q", applyActions(f))
	}
}

// secretsOnStdinOnly checks that the password and the key reached the actions on standard input and no command line.
func secretsOnStdinOnly(t *testing.T, f *fakeRoot, password, key string) {
	t.Helper()
	var in hostchange.CreateInput
	if err := json.Unmarshal(f.stdins[0], &in); err != nil || in.Password != password || string(f.stdins[2]) != key {
		t.Fatalf("standard inputs %q", f.stdins)
	}
	for _, r := range f.reqs {
		fsHasNot(t, "a command line", strings.Join(r.Args, " "), password, key)
	}
}

func TestFirstSetupFormRefusesWhatTheActionsWouldRefuse(t *testing.T) {
	m, f := setupModel(t, i18n.English, wideWidth, 40, 0, &fakeSetup{st: freshHost()})
	send(m, "enter")
	for _, tc := range []struct {
		name, first, repeat, want string
	}{
		{"root", hiddenA, hiddenA, "not root"},
		{"demo-admin", hiddenA, hiddenB, "The two passwords differ."},
		{"demo-admin", hiddenA, hiddenA, "At least one SSH key is needed"},
	} {
		m.submitFsAdmin(m.set.form, map[kittui.FieldID]kittui.FormValue{fieldUserName: {Text: tc.name}, fieldUserFirst: {Text: tc.first}, fieldUserRepeat: {Text: tc.repeat}})
		screen := m.render()
		if m.modal != nil || len(f.reqs) != 0 {
			t.Fatal("the form asked")
		}
		lacks(t, "form", flat(screen), tc.want)
		noLeak(t, screen, hiddenA, hiddenB)
	}
}

func TestFirstSetupInTheAdministratorsLoginHardensAndLocksRoot(t *testing.T) {
	h := &fakeSetup{st: withAdmin(freshHost())}
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
	lacks(t, "page", flat(m.render()), "Allow SSH logins with a key only", "harden SSH")
	send(m, "enter")
	lacks(t, "question", flat(m.render()), "Harden SSH: keys only, no login as root?", "00-qhost-hardening.conf", "PermitRootLogin no")
	h.st.Hardened = true
	send(m, "y", "esc")
	lacks(t, "page", flat(m.render()), "Lock the password of root.", "lock root password")
	send(m, "enter")
	lacks(t, "question", flat(m.render()), "Lock the password of root?", "root is the account with all rights", "cron jobs of root")
	h.st = securedHost(22)
	send(m, "y", "esc")
	if got, want := applyActions(f), []string{"ssh.harden", "user.lock root"}; !slices.Equal(got, want) {
		t.Fatalf("ran %q, want %q", got, want)
	}
	if slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Contains(r.Args, "--revert-after") }) {
		t.Error("a step without a port change runs with a deadline")
	}
	lacks(t, "done", flat(m.render()), "The first setup is done", "Optional: move SSH", "change port", "firewall of your provider")
}

func TestFirstSetupMovesThePortAndSendsThePersonToTheNewLogin(t *testing.T) {
	h := &fakeSetup{st: securedHost(22), login: 22}
	h.st.UFW = true
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
	send(m, "enter")
	if m.set.form == nil || !strings.Contains(m.render(), "24680") {
		t.Fatalf("no form with the suggestion:\n%s", m.render())
	}
	send(m, "f2")
	lacks(t, "question", flat(m.render()), "Open port 24680 in the firewall", "Then: Move SSH to port 24680?", "00-qhost-port.conf", "within 10m")
	h.st.Ports, h.st.Port, h.st.NewPort, h.st.OldPort, h.st.TrialID = []int{22, 24680}, firstsetup.PortTrial, 24680, 22, "demo-trial"
	send(m, "y")
	lacks(t, "result", flat(m.render()), "Now open a new SSH connection through port 24680", "within 10m")
	if got := applyActions(f); !slices.Equal(got, []string{"firewall.open 24680 tcp " + hostchange.SSHPortReason, "ssh.port 24680"}) {
		t.Fatalf("ran %q", got)
	}
	if args := f.reqs[len(f.reqs)-1].Args; !slices.Contains(args, "--revert-after") {
		t.Errorf("the move runs without a deadline: %q", args)
	}
	send(m, "esc")
	lacks(t, "page", flat(m.render()), "Open a new SSH connection through port 24680", "ssh -p 24680 demo-admin@")
	if m.fsKey() != "" {
		t.Error("the old login offers a step")
	}
}

func TestFirstSetupConfirmsAndFinishesThePortFromTheNewLogin(t *testing.T) {
	h := &fakeSetup{st: securedHost(22, 24680), login: 24680}
	h.st.Port, h.st.NewPort, h.st.OldPort, h.st.TrialID, h.st.UFW = firstsetup.PortTrial, 24680, 22, "demo-trial", true
	m, f := setupModel(t, i18n.English, wideWidth, 40, 1001, h)
	send(m, "enter")
	lacks(t, "question", flat(m.render()), "Confirm the move of SSH to port 24680?", "qhost host confirm demo-trial")
	h.st.Port, h.st.TrialID = firstsetup.PortBoth, ""
	send(m, "y")
	if got := f.reqs[len(f.reqs)-1].Args; !slices.Equal(got, []string{"host", "confirm", "demo-trial"}) {
		t.Fatalf("confirmed with %q", got)
	}
	lacks(t, "page", flat(m.render()), "Let SSH listen on the new port 24680 only", "finish port change")
	send(m, "enter")
	lacks(t, "question", flat(m.render()), "Finish moving SSH to port 24680?", "Then: Close the old port 22 in the firewall?")
	h.st = securedHost(24680)
	send(m, "y", "esc")
	if got := applyActions(f); !slices.Equal(got, []string{"ssh.port-finish 24680", "firewall.close 22 tcp"}) {
		t.Fatalf("ran %q", got)
	}
	lacks(t, "page", flat(m.render()), "SSH port (optional): 24680", "Nothing is left to change")
}

func TestFirstSetupChangesNothingOnASecuredHost(t *testing.T) {
	m, f := setupModel(t, i18n.English, wideWidth, 40, 0, &fakeSetup{st: securedHost(24680)})
	send(m, "enter")
	if m.modal != nil || m.set.form != nil || len(f.reqs) != 0 {
		t.Fatalf("a secured host offers a change:\n%s", m.render())
	}
	lacks(t, "page", flat(m.render()), "Administrator with SSH key: demo-admin", "Login with the key tested: done", "SSH: keys only, no login as root: done",
		"Password of root locked: done", "Nothing is left to change")
}

func TestFirstSetupPageWithoutQhostSetupNamesTheCommand(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	send(m, "tab:security/setup")
	lacks(t, "page", flat(m.render()), "start it with sudo qhost setup")
	if m.fsKey() != "" {
		t.Error("the page offers a step without qhost setup")
	}
}

func TestGoldenFirstSetup(t *testing.T) {
	for name, st := range map[string]firstsetup.State{"fresh": freshHost(), "wait": withAdmin(freshHost()), "done": securedHost(22), "offer": openBasics(securedHost(24680))} {
		for lang, l := range goldenLangs {
			for size, width := range goldenSizes {
				t.Run(name+"."+lang+"."+size, func(t *testing.T) {
					m, _ := setupModel(t, l, width, 32, 0, &fakeSetup{st: st})
					screen := m.render()
					checkScreen(t, screen, width, 32)
					checkGolden(t, "security.setup."+name+"."+lang+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
