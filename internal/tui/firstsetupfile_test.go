package tui

import (
	"bytes"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const fsFilePassword = "demo-file-pw-48"

// setupFile is an invented setup file with the administrator demo-admin and the key of seed 3.
func setupFile(t *testing.T, parts ...string) []byte {
	t.Helper()
	body := "format: 1\n" + strings.Join(parts, "\n") + "\n"
	return []byte(strings.ReplaceAll(body, "KEY", demoKey(t, 3)))
}

const (
	fileAdmin   = "admin:\n  user: demo-admin\n  keys: [\"KEY\"]\n  password: " + fsFilePassword
	fileAdminNo = "admin:\n  user: demo-admin\n  keys: [\"KEY\"]"
	fileSSH     = "ssh:\n  harden: true\n  port: random"
	fileBasics  = "updates:\n  automatic: true\nrecipes: [fail2ban]"
)

// pasteFile opens the form with p and submits the text.
func pasteFile(t *testing.T, m *Model, data []byte) {
	t.Helper()
	send(m, "p")
	if m.set.form == nil || m.set.form.kind != formFsFile {
		t.Fatalf("no form for the setup file:\n%s", m.render())
	}
	m.submitFsFile(m.set.form, map[kittui.FieldID]kittui.FormValue{fieldFsFile: {Text: string(data)}})
}

// zeroed says every byte of b was overwritten.
func zeroed(b []byte) bool { return len(b) > 0 && bytes.Count(b, []byte{0}) == len(b) }

// fsFileLeaks fails where the password shows on the screen, in a message or on a command line.
func fsFileLeaks(t *testing.T, m *Model, f *fakeRoot, password string) {
	t.Helper()
	noLeak(t, m.render()+toldFailure(m)+toldResult(m), password)
	for _, r := range f.reqs {
		noLeak(t, strings.Join(r.Args, " "), password)
	}
}

func TestSetupFileInTheSessionOfRootCreatesTheAdministratorAndWaits(t *testing.T) {
	t.Chdir(t.TempDir())
	h := &fakeSetup{st: freshHost()}
	m, f := setupModel(t, i18n.English, wideWidth, 80, 0, h)
	lacks(t, "page", flat(m.render()), "Or press p and paste a setup file", "Setup file")
	pasteFile(t, m, setupFile(t, fileAdmin, fileSSH, "nothing: 1"))
	screen := flat(m.render())
	lacks(t, "overview", screen, "Set up the host from the file?", "- admin: runs", "- nothing: does not fit", "plain text",
		"1. Create the user demo-admin?", "useradd", "2. Make demo-admin an administrator", "usermod -aG sudo,qhost demo-admin",
		"must choose a new password", "Give the file there again", "Entry nothing")
	fsHasNot(t, "overview", screen, "Harden SSH", "shown only this once")
	fsFileLeaks(t, m, f, fsFilePassword)
	h.st = withAdmin(freshHost())
	send(m, "y")
	if got, want := applyActions(f), []string{"user.create demo-admin", "user.set-admin demo-admin on", "user.add-key demo-admin"}; !slices.Equal(got, want) {
		t.Fatalf("ran %q, want %q", got, want)
	}
	secretsOnStdinOnly(t, f, fsFilePassword, demoKey(t, 3))
	send(m, "esc")
	screen = flat(m.render())
	lacks(t, "page", screen, "Test the login now", "sudo qhost setup --file", "Not done by the setup file", "Entry nothing")
	fsFileLeaks(t, m, f, fsFilePassword)
	if left, _ := os.ReadDir("."); len(left) != 0 {
		t.Fatalf("the setup wrote %v", left)
	}
}

func TestSetupFileRunsEveryActionUpToTheWaitAfterOneConfirmation(t *testing.T) {
	h := &fakeSetup{st: withAdmin(freshHost()), login: 22}
	m, f := setupModel(t, i18n.English, wideWidth, 80, 1001, h)
	pasteFile(t, m, setupFile(t, fileAdminNo, fileSSH))
	lacks(t, "overview", flat(m.render()), "- admin: done already", "- ssh: runs", "1. Harden SSH", "2. Lock the password of root?",
		"3. Move SSH to port 24680?", "3 changes run one after another")
	h.st = securedHost(22, 24680)
	h.st.Port, h.st.NewPort, h.st.OldPort, h.st.TrialID = firstsetup.PortTrial, 24680, 22, "demo-trial"
	send(m, "y")
	if got, want := applyActions(f), []string{"ssh.harden", "user.lock root", "ssh.port 24680"}; !slices.Equal(got, want) {
		t.Fatalf("ran %q, want %q", got, want)
	}
	if args := f.reqs[len(f.reqs)-1].Args; !slices.Contains(args, "--revert-after") {
		t.Errorf("the move runs without its deadline: %q", args)
	}
	lacks(t, "result", flat(m.render()), "Now open a new SSH connection through port 24680")
	send(m, "esc")
	lacks(t, "page", flat(m.render()), "Open a new SSH connection through port 24680", "sudo qhost setup --file")
}

func TestSetupFileEachPasteNeedsItsOwnConfirmationAndListsWhatStaysOpen(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.UFW = true
	h := &fakeSetup{st: st, login: 24680}
	m, f := setupModel(t, i18n.English, wideWidth, 80, 1001, h)
	data := setupFile(t, fileBasics, "updates2: 1")
	pasteFile(t, m, data)
	lacks(t, "overview", flat(m.render()), "Set up the host from the file?", "1. Set up automatic updates", "2. Install fail2ban?", "- updates2: does not fit")
	send(m, "n")
	if len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("a dropped overview ran %q", applyActions(f))
	}
	pasteFile(t, m, data)
	if m.modal == nil || len(f.reqs) != 0 {
		t.Fatal("the second file runs without its own question")
	}
	h.st.Auto.Active, h.st.BanTool = true, "fail2ban"
	send(m, "y")
	got := applyActions(f)
	if len(got) != 2 || !strings.HasPrefix(got[0], "updates.auto-setup") || got[1] != "recipe.install fail2ban" {
		t.Fatalf("ran %q", got)
	}
	send(m, "esc")
	lacks(t, "page", flat(m.render()), "Not done by the setup file", "Entry updates2 (unknown entry", "Parts of Qatlas Host: Settings > Areas")
	pasteFile(t, m, data)
	if m.modal == nil || len(applyActions(f)) != 2 {
		t.Fatalf("a third file ran without a question: %q", applyActions(f))
	}
}

func TestSetupFileReadTakesBackTheMessageOfTheFailedOne(t *testing.T) {
	m, _ := setupModel(t, i18n.English, wideWidth, 80, 1001, &fakeSetup{st: withAdmin(freshHost()), login: 22})
	pasteFile(t, m, []byte("admin: ["))
	if len(m.msgs.Inbox.Entries()) != 1 {
		t.Fatalf("the failed reading left %v", m.msgs.Inbox.Entries())
	}
	pasteFile(t, m, setupFile(t, fileAdminNo, fileSSH))
	if left := m.msgs.Inbox.Entries(); len(left) != 0 || m.modal == nil {
		t.Fatalf("the read file left %v:\n%s", left, m.render())
	}
}

func TestSetupFileWithoutPasswordAsksAndShowsARandomOneOnce(t *testing.T) {
	m, f := setupModel(t, i18n.English, wideWidth, 80, 0, &fakeSetup{st: freshHost()})
	pasteFile(t, m, setupFile(t, fileAdminNo, fileSSH))
	if m.set.form == nil || m.set.form.kind != formFsFilePassword || m.modal != nil {
		t.Fatalf("no question for the password:\n%s", m.render())
	}
	held := m.sec.setup.file
	m.submitFsFilePassword(m.set.form, map[kittui.FieldID]kittui.FormValue{})
	if !zeroed(held) || m.sec.setup.file != nil {
		t.Fatal("the file is kept after the password was given")
	}
	screen := flat(m.render())
	password := regexp.MustCompile(`shown only this once: (\S+)`).FindStringSubmatch(screen)
	if len(password) != 2 || len(password[1]) != 20 || strings.Contains(screen, "plain text") {
		t.Fatalf("no random password in the overview:\n%s", screen)
	}
	send(m, "n")
	fsFileLeaks(t, m, f, password[1])
	// A form dropped with esc overwrites the file at once.
	pasteFile(t, m, setupFile(t, fileAdminNo))
	held = m.sec.setup.file
	send(m, "esc")
	if !zeroed(held) || m.sec.setup.file != nil || len(f.reqs) != 0 {
		t.Fatal("a dropped password form keeps the file")
	}
}

func TestSetupFileGivenAtTheStartWaitsForTheConfirmationOfThePortAndIsOverwritten(t *testing.T) {
	h := &fakeSetup{st: securedHost(22, 24680), login: 24680}
	h.st.Port, h.st.NewPort, h.st.OldPort, h.st.TrialID = firstsetup.PortTrial, 24680, 22, "demo-trial"
	data := setupFile(t, fileAdmin, fileSSH)
	src := h.source(1001)
	src.File = data
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 80)
	m.euid = func() int { return 0 }
	f := &fakeRoot{root: true}
	f.reports = func(argv []string) string {
		if i := slices.Index(argv, "--"); i >= 0 {
			return appliedReport(argv[i+1])
		}
		return `{"journal_id":"demo-trial"}`
	}
	m.root = f.hook()
	m.startFirstSetup(src)
	drain(m, m.showSecurity())
	if src.File != nil || zeroed(data) {
		t.Fatal("the file must wait in the page while the port waits for its confirmation")
	}
	lacks(t, "page", flat(m.render()), "confirm the change", "Your setup file waits")
	send(m, "enter")
	h.st.Port, h.st.TrialID = firstsetup.PortBoth, ""
	send(m, "y")
	if !zeroed(data) || m.sec.setup.file != nil {
		t.Fatal("the file is kept after it was planned")
	}
	lacks(t, "overview", flat(m.render()), "Set up the host from the file?", "Finish moving SSH to port 24680?", "plain text")
	fsFileLeaks(t, m, f, fsFilePassword)
	if got := applyActions(f); len(got) != 0 {
		t.Fatalf("ran %q before the confirmation", got)
	}
}

func TestSetupFileRunsItsRecipesInOrderBeforeThePorts(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.UFW, st.NoDeploy, st.Backend = true, true, "apt"
	st.Recipes = map[string]recipe.Detection{"tmux": {Status: recipe.Foreign}}
	m, f := setupModel(t, i18n.English, wideWidth, 120, 1001, &fakeSetup{st: st, login: 24680})
	pasteFile(t, m, setupFile(t, "firewall:\n  ports: [{port: 443, reason: web}]", "recipes: [traefik, tmux, docker]"))
	lacks(t, "overview", flat(m.render()), "- recipes: runs", "1. Install docker?", "2. Hand tmux to Qatlas Host?", "3. Install traefik?",
		"This host has no deploy service yet", "4. Open port 443")
	send(m, "y")
	want := []string{"recipe.install docker", "recipe.take-over tmux", "recipe.install traefik --enable-deploy", "firewall.open 443 tcp web"}
	if got := applyActions(f); !slices.Equal(got, want) {
		t.Fatalf("ran %q, want %q", got, want)
	}
}

func TestSetupFileNotUsableInThisLoginIsOverwritten(t *testing.T) {
	data := setupFile(t, fileAdmin)
	h := &fakeSetup{st: withAdmin(freshHost())}
	src := h.source(0)
	src.File = data
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 80)
	m.euid = func() int { return 0 }
	m.root = (&fakeRoot{root: true}).hook()
	m.startFirstSetup(src)
	drain(m, m.showSecurity())
	if !zeroed(data) || m.sec.setup.file != nil || m.modal != nil {
		t.Fatal("a file the session of root cannot run is kept or shown")
	}
	lacks(t, "page", flat(m.render()), "The setup file was not used")
	if m.fsFileKey() {
		t.Error("the wait for the new login takes a file")
	}
}

func TestSetupFileRefusedLaterInTheChainReadsTheHostAgain(t *testing.T) {
	st := openBasics(securedHost(24680))
	st.UFW = true
	h := &fakeSetup{st: st, login: 24680}
	m, f := setupModel(t, i18n.English, wideWidth, 80, 1001, h)
	f.reports = func(argv []string) string {
		if slices.Contains(argv, hostchange.ActionRecipeInstall) {
			return `{"journal_id":"","action":"recipe.install","sentence":"x","commands":[],"result":"refused","check":"","check_error":"",` +
				`"restored":false,"reversible":true,"error":"demo refusal","warning":""}`
		}
		return appliedReport(argv[slices.Index(argv, "--")+1])
	}
	pasteFile(t, m, setupFile(t, fileBasics))
	h.st.Auto.Active = true
	send(m, "y", "esc")
	if p, _ := m.fsNext(); p != setupOffer || m.fsOffered() != firstsetup.StepBans {
		t.Fatalf("the page did not read the host after the refusal: phase %v, %q", p, m.fsOffered())
	}
	lacks(t, "page", flat(m.render()), "Automatic security updates: switched on")
}

func TestSetupFromAShippedProfileIsOfferedOnlyOnceAnAdministratorExists(t *testing.T) {
	m, _ := setupModel(t, i18n.English, wideWidth, 80, 0, &fakeSetup{st: freshHost()})
	send(m, "P")
	if m.set.form != nil || m.fsProfileKey() {
		t.Fatalf("a profile is offered without an administrator:\n%s", m.render())
	}
	m, _ = setupModel(t, i18n.English, wideWidth, 80, 1001, &fakeSetup{st: openBasics(securedHost(22))})
	lacks(t, "page", shown(m), "Shipped profile")
}

func TestSetupFromAShippedProfileShowsItsOwnOverviewAndRunsAfterOneConfirmation(t *testing.T) {
	h := &fakeSetup{st: openBasics(securedHost(22)), login: 22}
	m, f := setupModel(t, i18n.English, wideWidth, 80, 1001, h)
	send(m, "P")
	if m.set.form == nil || m.set.form.kind != formFsProfile {
		t.Fatalf("no form for the profiles:\n%s", m.render())
	}
	lacks(t, "form", flat(m.render()), "Setup from a profile of Qatlas Host", "Base", "Role")
	// The base is preselected, and the first step of the role is Traefik.
	send(m, "tab", "pick:next")
	if form := flat(m.render()); !strings.Contains(form, "Role Web host with Docker and Traefik") {
		t.Fatalf("the first step of the role is not Traefik:\n%s", form)
	}
	send(m, "ctrl+s")
	screen := flat(m.render())
	lacks(t, "overview", screen, "Setup from a profile of Qatlas Host", "Set up the host from the profiles?", "What the profiles ask for:",
		"- firewall: runs", "- recipes: runs", "Turn on the firewall")
	fsHasNot(t, "overview", screen, "the setup file", "the file", "Setup from a file", "Give the file")
	// The firewall waits for a confirmation from a new login: the page says to choose the profiles again.
	h.st.UFW, h.st.FirewallTrial = true, "demo-trial"
	send(m, "y")
	if got := applyActions(f); len(got) == 0 || got[len(got)-1] != "firewall.enable" {
		t.Fatalf("ran %q", got)
	}
	send(m, "esc")
	screen = flat(m.render())
	lacks(t, "page", screen, "choose the base and the role again with P")
	fsHasNot(t, "page", screen, "paste the file", "--file")
}

func TestSetupFromAShippedProfileNeedsABaseOrARole(t *testing.T) {
	m, f := setupModel(t, i18n.English, wideWidth, 80, 1001, &fakeSetup{st: openBasics(securedHost(22)), login: 22})
	send(m, "P")
	m.submitFsProfile(m.set.form, map[kittui.FieldID]kittui.FormValue{fieldFsBase: {Choice: choiceNone}, fieldFsRole: {Choice: choiceNone}})
	if m.set.form == nil || m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("an empty choice went on:\n%s", m.render())
	}
}
