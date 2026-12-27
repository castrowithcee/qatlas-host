package stationtui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tuitest"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
)

// person drives a program and reads its screen.
type person struct {
	*testing.T
	p *tuitest.Program
}

func (u person) sees(texts ...string) {
	u.Helper()
	for _, text := range texts {
		if !strings.Contains(u.p.View(), text) {
			u.Fatalf("the screen does not show %q:\n%s", text, u.p.View())
		}
	}
}

func (u person) misses(texts ...string) {
	u.Helper()
	for _, text := range texts {
		if strings.Contains(u.p.View(), text) {
			u.Fatalf("the screen shows %q:\n%s", text, u.p.View())
		}
	}
}

func (u person) model() *model { return u.p.Model().(*model) }

// locked checks that nothing of the station is left in the model and that no answer comes any more.
func (u person) locked(host string) {
	u.Helper()
	u.sees("The control station is locked")
	u.misses(host)
	m := u.model()
	if m.station != nil || m.session != nil || m.live != nil || m.stop != nil || m.secret != nil || m.windows.Active() || m.form != nil || m.formOpen != nil {
		u.Fatalf("the locked model still holds its station: %+v", m.vaultState)
	}
	if m.readHosts() != nil || m.position != "" {
		u.Fatal("the locked model still reads hosts")
	}
}

// TestTheWholeWay runs every action of an own station against a host with real SSH and a real vault.
func TestTheWholeWay(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "control")
	backup := "an invented backup key"
	host := pairclienttest.StartInvited(t, "office", backup)
	u := person{t, start(t, english, testConfig(t, english, dir, nil))}
	u.sees("Set up a control station for this user", "one central control station on a server", "Settings")
	u.misses("Overview", "Backups", "Deployment")

	u.p.Press("enter")
	paste(u.p, passphrase, "another one")
	u.p.Press("ctrl+s")
	u.sees("The two passphrases differ")
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("a refused form made the station")
	}
	u.p.Press("esc", "enter")
	for range 2 { // enter moves on, and saves in the last field
		u.p.Send(tea.PasteMsg{Content: passphrase})
		u.p.Press("enter")
	}
	u.sees("Keep this recovery key now")
	key := shownKey(t, u)
	u.misses(passphrase)
	// Neither enter, esc nor the lock takes the key off the screen.
	u.p.Press("enter", "esc", "ctrl+l")
	u.sees(strings.Fields(key)[0], "Keep the key first")
	u.p.Press("y")
	u.misses(strings.Fields(key)[0])
	u.sees("No host is coupled")

	u.pairs(host)
	u.changesGroupAndWay(host)
	u.proposes(host)
	u.showsBackupKeys(host, backup)

	before := host.Token
	u.p.Press("esc", "K", "y")
	u.sees("Key replaced", "The new key is on 1 of 1 coupled hosts")
	u.p.Press("esc")
	u.p.Press("ctrl+l")
	u.locked(host.Address)
	u.misses(before)

	u.changesPassphrase(dir, key, host)
}

// shownKey is the recovery key as a person copies it from the dialog, where it wraps.
func shownKey(t *testing.T, u person) string {
	t.Helper()
	lines := strings.Split(ansi.Strip(u.p.View()), "\n")
	for i, line := range lines {
		if _, rest, found := strings.Cut(line, "║ AGE-"); found {
			_, next, _ := strings.Cut(lines[i+1], "║ ")
			return "AGE-" + strings.Fields(rest)[0] + " " + strings.Fields(next)[0]
		}
	}
	t.Fatalf("no recovery key on the screen:\n%s", u.p.View())
	return ""
}

func (u person) pairs(host *pairclienttest.Invited) {
	u.Helper()
	u.p.Press("n")
	paste(u.p, "no token")
	u.p.Press("ctrl+s")
	u.sees("This is no pairing token")
	u.p.Press("esc", "n")
	paste(u.p, host.Token)
	u.misses(host.Token)
	u.p.Press("ctrl+s")
	u.sees("Pair with the host at "+host.Address, host.Fingerprint)
	u.misses("sudo", "qhost control")
	u.p.Press("y")
	u.sees("Paired with "+host.Address, "keeps the backup keys")
	u.p.Press("esc", "R")
	u.sees("reachable")
	if u.model().busy != "" {
		u.Fatalf("still busy: %s", u.model().busy)
	}
}

func (u person) changesGroupAndWay(*pairclienttest.Invited) {
	u.Helper()
	u.p.Press("g", "enter", "down", "enter", "tab")
	paste(u.p, "Family")
	u.p.Press("ctrl+s")
	u.sees("into the group Family")
	u.p.Press("y")
	u.sees("Family (1)")
	u.p.Press("r")
	paste(u.p, " and friends")
	u.p.Press("ctrl+s", "y")
	u.sees("Family and friends (1)")

	u.p.Press("o")
	u.sees("Way to the host")
	u.p.Press("tab")
	paste(u.p, "anna", "server")
	u.p.Press("ctrl+s")
	u.sees("over qrelay as")
	u.p.Press("y")
	u.misses("The way was not changed")
}

func (u person) proposes(*pairclienttest.Invited) {
	u.Helper()
	u.p.Press("enter", "I", "down")
	paste(u.p, "monthly")
	u.p.Press("ctrl+s", "y")
	u.p.Press("esc", "end")
	u.sees("Install all available updates", "open")
	u.p.Press("x")
	u.p.Press("ctrl+s", "y")
	u.p.Press("esc", "end")
	u.sees("withdrawn")
}

func (u person) showsBackupKeys(_ *pairclienttest.Invited, backup string) {
	u.Helper()
	u.misses(backup)
	u.p.Press("s", "y")
	u.sees(backup)
	u.p.Press("esc")
	u.misses(backup)
}

// changesPassphrase opens the locked station again, with every way in.
func (u person) changesPassphrase(dir, key string, host *pairclienttest.Invited) {
	u.Helper()
	u.p.Press("ctrl+l") // on the locked page the key asks for the passphrase
	paste(u.p, "wrong")
	u.p.Press("ctrl+s")
	u.sees("This passphrase does not open")
	u.misses("wrong")
	paste(u.p, passphrase)
	u.p.Press("ctrl+s")
	u.sees(host.Address, "Family and friends (1)")
	u.p.Press("P")
	paste(u.p, passphrase, "a second one", "a second one")
	u.p.Press("ctrl+s")
	u.sees("The passphrase is changed")
	u.p.Press("ctrl+l")
	u.locked(host.Address)

	later := person{u.T, start(u.T, english, testConfig(u.T, english, dir, nil))}
	later.sees("Enter the passphrase of your control station")
	later.p.Press("esc", "down", "enter")
	paste(later.p, key, "a third one", "a third one")
	later.p.Press("ctrl+s")
	later.sees(host.Address)
	later.model().close()

	s, err := ownstation.New(u.Context(), ownstation.Options{Dir: dir})
	if err != nil {
		u.Fatal(err)
	}
	defer s.Close()
	if err := s.Unlock("a third one"); err != nil {
		u.Fatal(err)
	}
}

func TestLockDropsWhatIsOnTheWay(t *testing.T) {
	dir := existingDir(t)
	st := demoStation()
	u := person{t, start(t, english, testConfig(t, english, dir, st))}
	paste(u.p, passphrase)
	u.p.Press("ctrl+s")
	u.sees("web.example.org")
	m := u.model()
	late := m.ctl.Read(true)
	secret := []byte("an invented secret")
	answer := stationMsg{gen: m.gen, out: secret, apply: func() tea.Cmd { t.Fatal("a late answer was applied"); return nil }}
	u.p.Press("ctrl+l")
	if !st.closed || m.gen == answer.gen {
		t.Fatal("the station was not closed")
	}
	u.p.Send(late(), answer)
	u.locked("web.example.org")
	if strings.Trim(string(secret), "\x00") != "" {
		t.Fatal("the output of a late command stays in memory")
	}
	reads := st.reads
	u.p.Send(refreshMsg{})
	if st.reads != reads {
		t.Fatal("the locked interface asks the station")
	}
}

// TestEveryProposalReachesTheStation covers the proposals TestTheWholeWay does not send.
func TestEveryProposalReachesTheStation(t *testing.T) {
	st := demoStation()
	u := person{t, start(t, english, testConfig(t, english, existingDir(t), st))}
	paste(u.p, passphrase)
	u.p.Press("ctrl+s", "enter")
	const host = "web.example.org"
	stack := func(action string) control.ControlProposeArgs {
		return control.ControlProposeArgs{Host: host, Stack: "shop", Engine: control.EngineSystem, StackAction: action}
	}
	for i, c := range []struct {
		key, text string
		want      control.ControlProposeArgs
	}{
		{"S", "demo-app.service", control.ControlProposeArgs{Host: host, RestartService: "demo-app.service"}},
		{"p", "", control.ControlProposeArgs{Host: host, Recipe: "*"}}, // the first of the list without a setting
		{"ctrl+r", "", stack(control.StackActionRestart)},
		{"u", "", stack(control.StackActionUpdate)},
		{"a", "", stack(control.StackActionDeploy)},
	} {
		u.p.Press(c.key)
		if c.text != "" {
			paste(u.p, c.text)
		}
		if c.want.Recipe != "" {
			u.p.Press("enter", "down", "enter")
		}
		u.p.Press("ctrl+s", "y")
		if len(st.proposed) != i+1 {
			t.Fatalf("%s sent %+v:\n%s", c.key, st.proposed, u.p.View())
		}
		got := st.proposed[i]
		if c.want.Recipe != "" && got.Recipe != "" {
			got.Recipe = c.want.Recipe
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s sent %+v, want %+v", c.key, got, c.want)
		}
		if u.model().windows.Active() {
			u.p.Press("esc") // the result
		}
	}
}

func TestSettingsOfTheDevice(t *testing.T) {
	var saved []uiprefs.Prefs
	c := testConfig(t, english, t.TempDir(), demoStation())
	c.Prefs.Start, c.Prefs.UsageLine = "deployment", false
	c.SavePrefs = func(p uiprefs.Prefs) error { saved = append(saved, p); return nil }
	u := person{t, start(t, english, c)}
	u.p.Press("up", "right", "down", "tab", "enter", "down", "enter", "ctrl+s")
	if len(saved) != 1 || saved[0].Language != uiprefs.LanguageGerman || saved[0].Start != "deployment" || saved[0].UsageLine {
		t.Fatalf("saved %+v", saved)
	}
	u.sees("Die Einstellungen sind gespeichert", "Einstellungen")
}

func TestTheWayToTheHostIsOfferedOnlyWhereItLeadsSomewhere(t *testing.T) {
	c := testConfig(t, english, t.TempDir(), demoStation())
	u := person{t, start(t, english, c)}
	u.p.Press("down", "enter")
	if !u.p.Quit() || !u.model().toHost {
		t.Fatal("the choice does not lead to the interface of the host")
	}
	c.OffersHost = false
	u = person{t, start(t, english, c)}
	u.misses("Manage this host", "manage this host")
	u.p.Press("H")
	if u.p.Quit() {
		t.Fatal("the key acts without the offer")
	}
}

func TestEveryFormOfTheNavigationLeadsToTheSettings(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	for _, form := range schema.Navigations {
		c := testConfig(t, english, t.TempDir(), demoStation())
		c.Prefs.Navigation = form
		for name, keys := range map[string][]string{"menu": {"m", "down", "down", "enter"}, "command": {":", "s", "e", "t", "t", "enter"}} {
			u := person{t, start(t, english, c)}
			u.p.Press(keys...)
			if u.model().area != areaPlatform || u.model().windows.Active() {
				t.Errorf("%s with the navigation %s stays on %s:\n%s", name, form, u.model().area, u.p.View())
			}
			u.p.Press("ctrl+l") // no station, so nothing to lock or to open
			if u.model().windows.Active() {
				t.Errorf("the lock opens a window without a station")
			}
		}
	}
}
