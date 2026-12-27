package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func vaultBackend(res control.VaultStatusResult) func() *fakeBackend {
	return func() *fakeBackend {
		b := hostChannelBackend()
		b.setVault(res)
		return b
	}
}

var (
	lockedStrict = control.VaultStatusResult{State: control.VaultLocked, Strict: true, Reason: control.VaultReasonStrict}
	plainVault   = control.VaultStatusResult{State: control.VaultNone, Plain: 2}
)

func TestHostChannelsShowTheStateOfTheVault(t *testing.T) {
	for name, tc := range map[string]struct {
		res  control.VaultStatusResult
		want string
	}{
		"locked":  {lockedStrict, "only a person opens it. The credentials"},
		"plain":   {plainVault, "Credentials without a vault: 2"},
		"none":    {control.VaultStatusResult{State: control.VaultNone}, "Vault: not set up"},
		"open":    {control.VaultStatusResult{State: control.VaultOpen}, "Vault: open."},
		"strict":  {control.VaultStatusResult{State: control.VaultOpen, Strict: true}, "Vault: open, strict"},
		"renew":   {control.VaultStatusResult{State: control.VaultOpen, RenewKeys: true}, "Renew keys"},
		"nokey":   {control.VaultStatusResult{State: control.VaultLocked, Reason: control.VaultReasonNoMachineKey}, "systemd passed no machine key"},
		"unknown": {control.VaultStatusResult{State: control.VaultOpen}, "Host channels"},
	} {
		t.Run(name, func(t *testing.T) {
			m := newSettingsModel(t, vaultBackend(tc.res)())
			send(m, toHostNotify...)
			contains(t, m, tc.want)
		})
	}
}

func TestVaultStaysOutOfTheOtherChannelPages(t *testing.T) {
	m := newSettingsModel(t, vaultBackend(lockedStrict)())
	send(m, toNotify...)
	if got := m.render(); strings.Contains(got, "Vault") {
		t.Fatalf("an instance page shows the vault:\n%s", got)
	}
}

func TestOlderHostServiceWithoutTheVaultShowsNothingAboutIt(t *testing.T) {
	b := hostChannelBackend()
	b.errs["vault:"] = control.NewError(control.CodeUnknownCommand, "no such command")
	m := newSettingsModel(t, b)
	send(m, toHostNotify...)
	if got := m.render(); strings.Contains(got, "Vault") {
		t.Fatalf("the page names the vault:\n%s", got)
	}
}

func TestLockedVaultIsOpenedByPastingTheRecoveryKeyThroughSudoOnStandardInput(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, vaultBackend(lockedStrict)(), wideWidth, 40)
	f.report = `{"state":"open","strict":true}`
	send(m, toHostNotify...)
	send(m, "$", "pick:next", "down")
	sendHidden(t, m, []string{hiddenA}, typed(hiddenA)...)
	send(m, "ctrl+s")
	args := []string{"vault", "unlock", "--recovery-key", "--stdin", "--output", "json"}
	if command := "sudo qhost " + strings.Join(args, " "); !shows(m.render(), command) {
		t.Fatalf("the question lacks %q:\n%s", command, m.render())
	}
	noLeak(t, m.render(), hiddenA)
	send(m, "y")
	if got := string(secretRun(t, f, args)); got != hiddenA {
		t.Fatalf("standard input %q, want the key alone", got)
	}
	noValueIn(t, f, hiddenA)
	contains(t, m, "The vault is open.")
	noLeak(t, m.render(), hiddenA)
}

func TestWrongPassphraseKeepsTheFormAndShowsNoValue(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, vaultBackend(lockedStrict)(), wideWidth, 40)
	f.stderr = "qhost: auth: the passphrase does not open the vault\n"
	f.runErr = exitCode(t, "1")
	send(m, toHostNotify...)
	send(m, "$", "down")
	send(m, typed(hiddenA)...)
	send(m, "ctrl+s", "y")
	contains(t, m, "does not open the vault")
	noLeak(t, m.render(), hiddenA)
	if m.set.form == nil || m.set.busy {
		t.Fatalf("form %v, busy %v", m.set.form, m.set.busy)
	}
}

func TestVaultSetupShowsTheRecoveryKeyOnceAndNotAgain(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, vaultBackend(plainVault)(), wideWidth, 40)
	recovery := "recovery-" + strings.Repeat("r", 8)
	f.report = `{"state":"open","strict":false,"recovery_key":"` + recovery + `","machine_key_file":"/x/machine-key"}`
	send(m, toHostNotify...)
	send(m, "$")
	sendHidden(t, m, []string{hiddenA}, typed(hiddenA)...)
	send(m, "down")
	sendHidden(t, m, []string{hiddenA}, typed(hiddenA)...)
	send(m, "ctrl+s", "y")
	args := []string{"vault", "setup", "--stdin", "--output", "json"}
	if got := string(secretRun(t, f, args)); got != hiddenA {
		t.Fatalf("standard input %q", got)
	}
	noValueIn(t, f, hiddenA, recovery)
	contains(t, m, "The vault is set up.", recovery)
	if n := strings.Count(m.render(), recovery); n != 1 {
		t.Fatalf("the recovery key shows %d times:\n%s", n, m.render())
	}
	send(m, "esc")
	if strings.Contains(m.render(), recovery) {
		t.Fatalf("the recovery key is still shown:\n%s", m.render())
	}
}

func TestVaultSetupAsksForTheSamePassphraseTwiceAndTheStrictWay(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, vaultBackend(plainVault)(), wideWidth, 40)
	send(m, toHostNotify...)
	send(m, "$")
	send(m, typed(hiddenA)...)
	send(m, "down")
	send(m, typed(hiddenB)...)
	send(m, "ctrl+s")
	contains(t, m, "The two entries differ.")
	if len(f.reqs) != 0 {
		t.Fatalf("a command ran: %+v", f.reqs)
	}
	send(m, "up", "down")
	// The repeat field now holds both entries joined; clear it by choosing the strict way after a fresh form.
	send(m, "esc", "y")
	send(m, "$")
	send(m, typed(hiddenA)...)
	send(m, "down")
	send(m, typed(hiddenA)...)
	send(m, "down", "pick:next", "ctrl+s")
	if command := "sudo qhost vault setup --strict --stdin --output json"; !shows(m.render(), command) {
		t.Fatalf("the question lacks %q:\n%s", command, m.render())
	}
}

func TestVaultChangeOffersTheFourChanges(t *testing.T) {
	for name, tc := range map[string]struct {
		keys    []string
		args    []string
		secrets string
	}{
		"strict on":  {nil, []string{"vault", "strict", "--stdin", "--output", "json", "--", "on"}, hiddenA},
		"strict off": {[]string{"pick:next"}, []string{"vault", "strict", "--stdin", "--output", "json", "--", "off"}, hiddenA},
		"recovery":   {[]string{"pick:next", "pick:next", "pick:next"}, []string{"vault", "recovery", "--stdin", "--output", "json"}, hiddenA},
	} {
		t.Run(name, func(t *testing.T) {
			m, f := sudoDetailModel(t, i18n.English, vaultBackend(control.VaultStatusResult{State: control.VaultOpen})(), wideWidth, 40)
			send(m, toHostNotify...)
			send(m, "$")
			send(m, tc.keys...)
			send(m, "down")
			send(m, typed(hiddenA)...)
			send(m, "ctrl+s")
			if command := "sudo qhost " + strings.Join(tc.args, " "); !shows(m.render(), command) {
				t.Fatalf("the question lacks %q:\n%s", command, m.render())
			}
			noLeak(t, m.render(), hiddenA)
			if len(f.reqs) != 0 {
				t.Fatalf("a command ran before the answer: %+v", f.reqs)
			}
		})
	}
}

func TestVaultChangePassphraseHandsBothOnStandardInput(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, vaultBackend(control.VaultStatusResult{State: control.VaultOpen})(), wideWidth, 40)
	f.report = `{"changed":true}`
	send(m, toHostNotify...)
	send(m, "$", "pick:next", "pick:next", "down")
	send(m, typed(hiddenA)...)
	send(m, "down")
	send(m, typed(hiddenB)...)
	send(m, "down")
	send(m, typed(hiddenB)...)
	send(m, "ctrl+s", "y")
	args := []string{"vault", "passphrase", "--stdin", "--output", "json"}
	if got := string(secretRun(t, f, args)); got != hiddenA+"\n"+hiddenB {
		t.Fatalf("standard input %q", got)
	}
	noValueIn(t, f, hiddenA, hiddenB)
	contains(t, m, "The passphrase is changed.")
}

func TestVaultKeyIsOnlyOnTheHostChannelsPage(t *testing.T) {
	m := newSettingsModel(t, vaultBackend(lockedStrict)())
	send(m, toNotify...)
	send(m, "$")
	if m.set.form != nil {
		t.Fatal("the vault form opened on the page of an instance")
	}
	if !slices.Contains(actionPages[actVault], onHostNotify) || len(actionPages[actVault]) != 1 {
		t.Fatalf("pages %v", actionPages[actVault])
	}
}

func TestGoldenSettingsHostChannelsVaultLocked(t *testing.T) {
	goldenScreens(t, "settings.hostnotify.vault.locked", settingsRows, vaultBackend(lockedStrict), toHostNotify...)
}

func TestGoldenSettingsHostChannelsVaultPlain(t *testing.T) {
	goldenScreens(t, "settings.hostnotify.vault.plain", settingsRows, vaultBackend(plainVault), toHostNotify...)
}

func TestGoldenSettingsVaultUnlockForm(t *testing.T) {
	goldenScreens(t, "settings.vault.unlock", settingsRows, vaultBackend(lockedStrict), seq(toHostNotify, keys("$", "pick:next", "down"), typed(hiddenA))...)
}

func TestGoldenSettingsVaultChangeForm(t *testing.T) {
	goldenScreens(t, "settings.vault.change", settingsRows, vaultBackend(control.VaultStatusResult{State: control.VaultOpen}), seq(toHostNotify, keys("$"))...)
}

func TestGoldenSudoVaultSetupQuestion(t *testing.T) {
	goldenSecretSudo(t, "settings.vault.setup.sudo", vaultBackend(plainVault), func(m *Model, _ string) {
		send(m, toHostNotify...)
		send(m, "$")
		send(m, typed(hiddenA)...)
		send(m, "down")
		send(m, typed(hiddenA)...)
		send(m, "ctrl+s")
	})
}

func TestGoldenVaultRecoveryKeyShownOnce(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, vaultBackend(plainVault)(), wideWidth, 40)
	f.report = `{"state":"open","strict":false,"recovery_key":"recovery-demo-key-0123456789","machine_key_file":"/x/machine-key"}`
	send(m, toHostNotify...)
	send(m, "$")
	send(m, typed(hiddenA)...)
	send(m, "down")
	send(m, typed(hiddenA)...)
	send(m, "ctrl+s", "y")
	screen := m.render()
	checkScreen(t, screen, wideWidth, 40)
	noLeak(t, screen, hiddenA)
	checkGolden(t, "settings.vault.recovery.en.wide.golden", screen+"\n")
}

func TestVaultRenewKeysIsOfferedOnlyWhileTheMoveIsOpen(t *testing.T) {
	m := newSettingsModel(t, vaultBackend(control.VaultStatusResult{State: control.VaultOpen})())
	send(m, toHostNotify...)
	send(m, "$")
	if strings.Contains(m.render(), "Renew keys") {
		t.Fatalf("the action is offered without an open move:\n%s", m.render())
	}
}

func TestVaultRenewKeysRunsTheCommandAndShowsTheNewRecoveryKeyOnce(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, vaultBackend(control.VaultStatusResult{State: control.VaultOpen, RenewKeys: true})(), wideWidth, 40)
	recovery := "recovery-" + strings.Repeat("n", 8)
	f.report = `{"recovery_key":"` + recovery + `","machine_key_file":"/x/machine-key"}`
	send(m, toHostNotify...)
	send(m, "$", "pick:next", "pick:next", "pick:next", "pick:next", "down")
	send(m, typed(hiddenA)...)
	send(m, "ctrl+s", "y")
	args := []string{"vault", "renew-keys", "--stdin", "--output", "json"}
	if got := string(secretRun(t, f, args)); got != hiddenA {
		t.Fatalf("standard input %q", got)
	}
	noValueIn(t, f, hiddenA, recovery)
	contains(t, m, "The keys are renewed.", recovery)
	if n := strings.Count(m.render(), recovery); n != 1 {
		t.Fatalf("the recovery key shows %d times:\n%s", n, m.render())
	}
}
