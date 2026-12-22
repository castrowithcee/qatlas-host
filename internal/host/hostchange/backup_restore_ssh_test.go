package hostchange

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

const maxAuthTries = RestoreSSHSetting + "MaxAuthTries"

func TestRestoreSSHAndBackAfterTheDeadline(t *testing.T) {
	for _, unit := range []string{"ssh", "sshd"} {
		w := newRestoreSSHWorld(t)
		w.unit = unit + ".service"
		w.snapshot[sshConfig] += "MaxAuthTries 4\nX11Forwarding yes\n"
		before, oldKey := w.sshTree(t), w.snapshot["/etc/ssh/ssh_host_ed25519_key"]
		e := w.apply(t, RestoreSSHKeys, maxAuthTries, RestoreSSHSetting+"X11Forwarding")
		if want := []string{"sshd -t", "systemctl try-reload-or-restart " + unit}; !slices.Equal(w.calls, want) {
			t.Errorf("programs %q", w.calls)
		}
		after := w.sshTree(t)
		if got := after[SSHRestoredDropIn]; !strings.HasSuffix(got, restoredSSHHead+"MaxAuthTries 4\nX11Forwarding yes\n") {
			t.Errorf("settings %q", got)
		}
		now, meta, err := readKeyFile(w.path("/etc/ssh/ssh_host_ed25519_key"))
		if err != nil || fingerprintIn(now) != fingerprintIn([]byte(oldKey)) || meta.Mode != 0o640 {
			t.Errorf("the key is not the old one: %v %v", meta, err)
		}
		for f, content := range before {
			if !strings.Contains(f, "ed25519") && after[f] != content {
				t.Errorf("%s changed", f)
			}
		}
		if got, _ := w.host().effective(t.Context()); got["permitrootlogin"][0] != "no" || got["passwordauthentication"][0] != "no" || got["port"][0] != "2222" {
			t.Errorf("hardening and port after the change: %v", got)
		}
		w.calls = nil
		takeBack(t, w.r, e)
		w.sameTree(t, before)
		if got := w.calls; !slices.Equal(got, []string{"systemctl try-reload-or-restart " + unit}) {
			t.Errorf("programs of the take-back %q", got)
		}
		if got := w.kept(t); len(got) != 0 {
			t.Errorf("previous keys stay behind: %v", got)
		}
	}
}

func TestRestoreSSHKeepsPrivateKeysOutOfSight(t *testing.T) {
	w := newRestoreSSHWorld(t)
	w.snapshot[sshConfig] += "MaxAuthTries 4\n"
	var secrets []string
	for _, content := range []string{w.snapshot["/etc/ssh/ssh_host_ed25519_key"], w.sshTree(t)["/etc/ssh/ssh_host_ed25519_key"]} {
		lines := strings.Split(strings.TrimSpace(content), "\n")
		secrets = append(secrets, lines[2], lines[3])
	}
	var seen strings.Builder
	w.r.Record = func(a AuditEntry) error {
		seen.WriteString(strings.Join(append(a.Commands, a.Sentence), "\n"))
		return nil
	}
	for _, c := range w.checksOf(t) {
		seen.WriteString(c.Name + c.Problem + strings.Join(c.Notes, " "))
	}
	if !strings.Contains(seen.String(), "ED25519 SHA256:") {
		t.Errorf("the checks name no fingerprint: %s", seen.String())
	}
	res, err := w.r.Apply(t.Context(), ActionBackupRestoreSSH, []string{"disk", "0123abcd", RestoreSSHKeys, maxAuthTries}, nil)
	if err != nil || !strings.Contains(res.Warning, "ED25519 SHA256:") {
		t.Fatalf("%+v %v", res, err)
	}
	seen.WriteString(res.Warning + res.Entry.Error)
	kept := w.kept(t)
	if len(kept) != 1 || !strings.HasSuffix(kept[0], "/"+res.Entry.ID) {
		t.Fatalf("kept %v", kept)
	}
	keptForRootOnly(t, kept[0])
	takeBack(t, w.r, res.Entry)
	seen.WriteString(w.journalText(t))
	for _, s := range append(secrets, "PRIVATE KEY") {
		if strings.Contains(seen.String(), s) {
			t.Error("a private key is visible")
		}
	}
}

func keptForRootOnly(t *testing.T, dir string) {
	t.Helper()
	if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("the kept folder: %v %v", fi, err)
	}
	files, _ := filepath.Glob(dir + "/*")
	for _, f := range files {
		if fi, err := os.Stat(f); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", f, fi, err)
		}
	}
	if len(files) != 2 {
		t.Errorf("kept files %v", files)
	}
}

// journalText is the change and its take-back as the journal holds them.
func (w *restoreSSHWorld) journalText(t *testing.T) string {
	t.Helper()
	files, _ := filepath.Glob(w.path(DefaultJournalDir) + "/*.json")
	if len(files) != 2 {
		t.Errorf("journal %v", files)
	}
	var out strings.Builder
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(data)
	}
	return out.String()
}

func TestRestoreSSHTwiceChangesNothing(t *testing.T) {
	w := newRestoreSSHWorld(t)
	w.snapshot[sshConfig] += "MaxAuthTries 4\n"
	e := w.apply(t, RestoreSSHKeys, maxAuthTries)
	after := w.sshTree(t)
	for id, c := range w.checksOf(t) {
		if !c.Present {
			t.Errorf("%s is not present: %+v", id, c)
		}
	}
	if _, err := w.r.Apply(t.Context(), ActionBackupRestoreSSH, []string{"disk", "0123abcd", maxAuthTries}, nil); err == nil || !strings.Contains(err.Error(), "still waits") {
		t.Errorf("while the first waits: %v", err)
	}
	if _, err := w.r.Confirm(e.ID, func() (time.Time, error) { return e.RevertOrderedAt.Add(time.Second), nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := w.r.Apply(t.Context(), ActionBackupRestoreSSH, []string{"disk", "0123abcd", maxAuthTries}, nil); err == nil || !strings.Contains(err.Error(), "here already") {
		t.Errorf("second run: %v", err)
	}
	w.sameTree(t, after)
	// Another setting of a later run joins the first one.
	w.snapshot[sshConfig] += "UseDNS yes\n"
	e = w.apply(t, RestoreSSHSetting+"UseDNS")
	if got := w.sshTree(t)[SSHRestoredDropIn]; !strings.HasSuffix(got, restoredSSHHead+"UseDNS yes\nMaxAuthTries 4\n") {
		t.Errorf("settings %q", got)
	}
	takeBack(t, w.r, e)
	w.sameTree(t, after)
}

func TestRestoreSSHConfirmedDeletesThePreviousKeys(t *testing.T) {
	w := newRestoreSSHWorld(t)
	e := w.apply(t, RestoreSSHKeys)
	if len(w.kept(t)) != 1 {
		t.Fatal("no previous keys are kept")
	}
	if _, err := w.r.Confirm(e.ID, func() (time.Time, error) { return e.Time.Add(-time.Hour), nil }); !errors.Is(err, ErrNoNewLogin) || len(w.kept(t)) != 1 {
		t.Errorf("an old login: %v, kept %v", err, w.kept(t))
	}
	after := w.sshTree(t)
	got, err := w.r.Confirm(e.ID, func() (time.Time, error) { return e.RevertOrderedAt.Add(time.Second), nil })
	if err != nil || got.Reversible || len(w.kept(t)) != 0 {
		t.Errorf("%+v %v, kept %v", got, err, w.kept(t))
	}
	if _, err := w.r.Undo(t.Context(), e.ID); err == nil || !strings.Contains(err.Error(), "deleted when the change was confirmed") {
		t.Errorf("undo: %v", err)
	}
	w.sameTree(t, after)
	// Settings alone can still be undone.
	w.snapshot[sshConfig] += "MaxAuthTries 4\n"
	e = w.apply(t, maxAuthTries)
	if _, err := w.r.Confirm(e.ID, func() (time.Time, error) { return e.RevertOrderedAt.Add(time.Second), nil }); err != nil {
		t.Fatal(err)
	}
	if res, err := w.r.Undo(t.Context(), e.ID); err != nil || res.Entry.Result != ResultApplied {
		t.Errorf("undo of settings: %+v %v", res.Entry, err)
	}
	w.sameTree(t, after)
}

func TestRestoreSSHWithoutTheKeysLeavesThem(t *testing.T) {
	w := newRestoreSSHWorld(t)
	w.snapshot[sshConfig] += "MaxAuthTries 4\n"
	before := w.sshTree(t)
	w.apply(t, maxAuthTries)
	after := w.sshTree(t)
	delete(after, SSHRestoredDropIn)
	for f := range before {
		if after[f] != before[f] {
			t.Errorf("%s changed", f)
		}
	}
	if len(after) != len(before) || len(w.kept(t)) != 0 {
		t.Errorf("files %d, kept %v", len(after), w.kept(t))
	}
}

func TestRestoreSSHTakesAFailedChangeBack(t *testing.T) {
	for name, tc := range map[string]struct {
		breakIt func(*restoreSSHWorld)
		want    string
	}{
		"sshd -t":                {func(w *restoreSSHWorld) { w.failTest = true }, "bad configuration"},
		"a key sshd refuses":     {func(w *restoreSSHWorld) { w.refuseKeys = true }, "does not accept the ed25519 key"},
		"a setting that is lost": {func(w *restoreSSHWorld) { w.afterStep = func(Command) { w.ignore = "maxauthtries" } }, "sshd -T does not report"},
		"a lost hardening": {func(w *restoreSSHWorld) { w.afterStep = func(Command) { w.ignore = "permitrootlogin" } },
			"sshd -T does not report what it must after the change: permitrootlogin"},
		"no order": {func(w *restoreSSHWorld) { w.r.OrderRevert = nil }, ""},
	} {
		w := newRestoreSSHWorld(t)
		w.snapshot[sshConfig] += "MaxAuthTries 4\n"
		before := w.sshTree(t)
		tc.breakIt(w)
		res, err := w.r.Apply(t.Context(), ActionBackupRestoreSSH, []string{"disk", "0123abcd", RestoreSSHKeys, maxAuthTries}, nil)
		if tc.want != "" && (err != nil || res.Entry.Result != ResultRestored || !strings.Contains(res.Entry.Error, tc.want)) {
			t.Errorf("%s: %+v %v", name, res.Entry, err)
		}
		if tc.want == "" && err == nil {
			t.Errorf("%s: it ran without a way back", name)
		}
		w.sameTree(t, before)
		if len(w.kept(t)) != 0 {
			t.Errorf("%s: kept %v", name, w.kept(t))
		}
	}
}

// oldSettingsWorld has an old server that sets much of what must not come over.
func oldSettingsWorld(t *testing.T) *restoreSSHWorld {
	t.Helper()
	w := newRestoreSSHWorld(t)
	w.snapshot[sshConfig] = "PermitRootLogin yes\nPrintMotd yes\nMaxAuthTries 5\n" + includeLine + "\nAcceptEnv LANG\nUsePAM yes\nLogLevel DEBUG3\n" +
		"LoginGraceTime 5\nMaxSessions=20 # demo\nClientAliveInterval \"5m\"\nGatewayPorts clientspecified\nDebianBanner no\n" +
		"AllowUsers demo-old\nPort 2200\nAuthorizedKeysCommand /opt/demo/keys\nCiphers aes256-ctr\nBanner /etc/issue.demo\nDemoSetting 1\n" +
		"Match User demo-old\n  UseDNS yes\n  PasswordAuthentication yes\n"
	w.snapshot["/etc/ssh/sshd_config.d/10-demo.conf"] = "MaxAuthTries 3\nX11Forwarding yes\nMatch all\nAllowTcpForwarding no\n"
	w.snapshot["/etc/ssh/sshd_config.d/ignored.txt"] = "UseDNS yes\n"
	return w
}

func TestRestoreSSHSettingsOfThisServerWin(t *testing.T) {
	w := oldSettingsWorld(t)
	got := w.checksOf(t)
	for id, want := range map[string]string{
		"PermitRootLogin": "decides who gets in", "PrintMotd": "this server sets it itself to no", "AcceptEnv": "lets a client change how programs run",
		"LogLevel": "only the values INFO, VERBOSE", "LoginGraceTime": "from 30 seconds", "DebianBanner": "does not know it",
		"AllowUsers": "decides who gets in", "Port": "keeps the address and port", "AuthorizedKeysCommand": "runs a program",
		"Ciphers": "could not log in any more", "Banner": "names a file", "DemoSetting": "does not know whether it is safe",
	} {
		if c := got[RestoreSSHSetting+id]; !strings.Contains(c.Problem, want) {
			t.Errorf("%s: %+v", id, c)
		}
	}
	for _, id := range []string{"MaxAuthTries", "MaxSessions", "ClientAliveInterval"} {
		if c := got[RestoreSSHSetting+id]; c.Problem != "" || c.Off || c.Present {
			t.Errorf("%s: %+v", id, c)
		}
	}
	for _, id := range []string{"X11Forwarding", "GatewayPorts"} {
		if c := got[RestoreSSHSetting+id]; c.Problem != "" || !c.Off {
			t.Errorf("%s: %+v", id, c)
		}
	}
	if c := got[RestoreSSHSetting+"UsePAM"]; !c.Present {
		t.Errorf("UsePAM: %+v", c)
	}
	for _, id := range []string{"PermitRootLogin", "AllowUsers", "PrintMotd", "LogLevel", "Match"} {
		if _, err := w.r.Apply(t.Context(), ActionBackupRestoreSSH, []string{"disk", "0123abcd", RestoreSSHSetting + id}, nil); err == nil {
			t.Errorf("%s was taken over", id)
		}
	}
	w.apply(t, maxAuthTries, RestoreSSHSetting+"ClientAliveInterval")
}

func TestRestoreSSHLeavesOutWhatFollowsAMatch(t *testing.T) {
	got := oldSettingsWorld(t).checksOf(t)
	if got[maxAuthTries].Name != "MaxAuthTries 5" {
		t.Errorf("the first value does not win: %+v", got[maxAuthTries])
	}
	for _, id := range []string{RestoreSSHSetting + "UseDNS", RestoreSSHSetting + "AllowTcpForwarding", RestoreSSHSetting + "PasswordAuthentication"} {
		if c, ok := got[id]; ok {
			t.Errorf("a setting behind a Match counts: %+v", c)
		}
	}
	if got["old-match-1"].Name != "Match all" || got["old-match-2"].Name != "Match User demo-old" {
		t.Errorf("Match: %+v %+v", got["old-match-1"], got["old-match-2"])
	}
}

func TestRestoreSSHRefusesWhatIsForged(t *testing.T) {
	w := newRestoreSSHWorld(t)
	w.snapshot[sshConfig] = "MaxAuthTries 4\rPermitRootLogin yes\nUseDNS yes PermitRootLogin=yes\nMaxSessions 10\x00\nLogin\x1b[2JGraceTime 60\n" +
		"ClientAliveInterval 60 -o PermitRootLogin=yes\nX11Forwarding \"no\nInclude /home/demo/evil.conf ../../tmp/evil.conf\n" + includeLine + "\n"
	w.snapshot["/home/demo/evil.conf"] = "TCPKeepAlive no\n"
	w.snapshot["/etc/ssh/sshd_config.d/link.conf"], w.links = "TCPKeepAlive no\n", []string{"/etc/ssh/sshd_config.d/link.conf"}
	w.snapshot["/etc/ssh/sshd_config.d/a\nb.conf"] = "TCPKeepAlive no\n"
	w.snapshot["/etc/ssh/ssh_host_../../x_key"] = "demo"
	got := w.checksOf(t)
	for _, id := range []string{maxAuthTries, RestoreSSHSetting + "UseDNS", RestoreSSHSetting + "MaxSessions", "old-line-4",
		RestoreSSHSetting + "ClientAliveInterval", RestoreSSHSetting + "X11Forwarding", "old-include-1", "old-include-2"} {
		if got[id].Problem == "" {
			t.Errorf("%s: %+v", id, got[id])
		}
	}
	if c, ok := got[RestoreSSHSetting+"TCPKeepAlive"]; ok {
		t.Errorf("a file that is not read counts: %+v", c)
	}
	if len(w.options) != 0 {
		t.Errorf("forged values reached sshd: %q", w.options)
	}
	for _, args := range [][]string{{}, {"setting:"}, {"setting:maxauthtries"}, {maxAuthTries, maxAuthTries}, {"MaxAuthTries"}, {"host-keys\n"}} {
		if _, err := w.r.Registry.Describe(ActionBackupRestoreSSH, append([]string{"disk", "0123abcd"}, args...), nil); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
	w.snapshot[sshConfig] = strings.Repeat("UseDNS yes\n", maxSSHSettings+1)
	target, _ := listedTarget("disk")
	if _, err := w.host().restoreView(t.Context(), "disk", target, "0123abcd"); !errors.Is(err, errTooManySSHSettings) {
		t.Errorf("an endless configuration: %v", err)
	}
}

func TestRestoreSSHRefusesKeysThatDoNotFit(t *testing.T) {
	key, pub := "/etc/ssh/ssh_host_ed25519_key", "/etc/ssh/ssh_host_ed25519_key.pub"
	for name, tc := range map[string]struct {
		change func(*testing.T, *restoreSSHWorld)
		want   string
	}{
		"another public part": {func(t *testing.T, w *restoreSSHWorld) { _, w.snapshot[pub] = demoHostKey(t, "ed25519") }, "do not belong together"},
		"no public part":      {func(_ *testing.T, w *restoreSSHWorld) { delete(w.snapshot, pub) }, "public part cannot be read"},
		"no key at all":       {func(_ *testing.T, w *restoreSSHWorld) { w.snapshot[key] = "demo\n" }, "private part cannot be read"},
		"another type": {func(t *testing.T, w *restoreSSHWorld) { w.snapshot[key], w.snapshot[pub] = demoHostKey(t, "ecdsa") },
			"no key of this type"},
		"options before the public part": {func(_ *testing.T, w *restoreSSHWorld) { w.snapshot[pub] = `command="demo" ` + w.snapshot[pub] }, "public part cannot be read"},
		"a private part that is not its own": {func(t *testing.T, w *restoreSSHWorld) {
			_, one, _ := ed25519.GenerateKey(rand.Reader)
			_, other, _ := ed25519.GenerateKey(rand.Reader)
			w.snapshot[key], w.snapshot[pub] = hostKeyFiles(t, append(slices.Clone(one[:32]), other[32:]...))
		}, "do not belong together"},
		"a passphrase": {func(t *testing.T, w *restoreSSHWorld) {
			_, k, _ := ed25519.GenerateKey(rand.Reader)
			block, err := ssh.MarshalPrivateKeyWithPassphrase(k, "", []byte("demo"))
			if err != nil {
				t.Fatal(err)
			}
			w.snapshot[key] = string(pem.EncodeToMemory(block))
		}, "private part cannot be read"},
		"a link": {func(_ *testing.T, w *restoreSSHWorld) { w.links = []string{key} }, "no SSH key that fits"},
	} {
		w := newRestoreSSHWorld(t)
		tc.change(t, w)
		before := w.sshTree(t)
		if c := w.checksOf(t)[RestoreSSHKeys]; !strings.Contains(c.Problem, tc.want) || strings.Contains(c.Problem, "PRIVATE") {
			t.Errorf("%s: %+v", name, c)
		}
		if _, err := w.r.Apply(t.Context(), ActionBackupRestoreSSH, []string{"disk", "0123abcd", RestoreSSHKeys}, nil); err == nil {
			t.Errorf("%s: it was taken over", name)
		}
		w.sameTree(t, before)
	}
}

func TestRestoreSSHNeverFollowsALinkHere(t *testing.T) {
	w := newRestoreSSHWorld(t)
	w.snapshot[sshConfig] += "MaxAuthTries 4\n"
	key := w.path("/etc/ssh/ssh_host_ed25519_key")
	if err := errors.Join(os.Rename(key, w.path("/etc/demo_key")), os.Symlink(w.path("/etc/demo_key"), key)); err != nil {
		t.Fatal(err)
	}
	got := w.checksOf(t)
	if c := got[RestoreSSHKeys]; !strings.Contains(c.Problem, "links are not followed") {
		t.Errorf("%+v", c)
	}
	if c := got[maxAuthTries]; c.Problem != "" {
		t.Errorf("the settings do not come either: %+v", c)
	}
}

func TestRestoreSSHTakesTheKeysThatFit(t *testing.T) {
	w := newRestoreSSHWorld(t)
	w.addOldKey(t, "ecdsa")
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	w.snapshot["/etc/ssh/ssh_host_rsa_key"], w.snapshot["/etc/ssh/ssh_host_rsa_key.pub"] = hostKeyFiles(t, weak)
	w.snapshot["/etc/ssh/ssh_host_dsa_key"] = "demo"
	before := w.sshTree(t)
	notes := strings.Join(w.checksOf(t)[RestoreSSHKeys].Notes, "\n")
	for _, want := range []string{"RSA is left out: it has fewer than 2048 bits", "ssh_host_dsa_key is left out", "is added", " replaces SHA256:", "no attacker ever had access"} {
		if !strings.Contains(notes, want) {
			t.Errorf("the notes lack %q:\n%s", want, notes)
		}
	}
	e := w.apply(t, RestoreSSHKeys)
	after := w.sshTree(t)
	if after["/etc/ssh/ssh_host_rsa_key"] != before["/etc/ssh/ssh_host_rsa_key"] {
		t.Error("the key of a type that does not come over changed")
	}
	if got := after["/etc/ssh/ssh_host_ecdsa_key"]; !strings.Contains(got, " 0640 ") {
		t.Errorf("the added key has not the rights of the others: %.30q", got)
	}
	takeBack(t, w.r, e)
	w.sameTree(t, before)
}

func TestRestoreSSHLeavesWhatChangedSince(t *testing.T) {
	w := newRestoreSSHWorld(t)
	w.addOldKey(t, "rsa")
	w.snapshot[sshConfig] += "MaxAuthTries 4\n"
	before := w.sshTree(t)
	e := w.apply(t, RestoreSSHKeys, maxAuthTries)
	private, public := demoHostKey(t, "ed25519")
	w.write(t, "/etc/ssh/ssh_host_ed25519_key", private)
	w.write(t, "/etc/ssh/ssh_host_ed25519_key.pub", public)
	res := takeBack(t, w.r, e)
	if !strings.Contains(res.Warning, "the ed25519 key of this server") {
		t.Errorf("warning %q", res.Warning)
	}
	after := w.sshTree(t)
	if !strings.HasSuffix(after["/etc/ssh/ssh_host_ed25519_key"], private) || after["/etc/ssh/ssh_host_rsa_key"] != before["/etc/ssh/ssh_host_rsa_key"] || after[SSHRestoredDropIn] != "" {
		t.Error("the rest did not go back")
	}
}

// TestRestoreSSHStopsAtAnyPoint ends the process after each step and finds a configuration and keys that sshd takes.
func TestRestoreSSHStopsAtAnyPoint(t *testing.T) {
	type killed struct{}
	for stop := range 2 {
		w := newRestoreSSHWorld(t)
		w.snapshot[sshConfig] += "MaxAuthTries 4\n"
		n := 0
		w.afterStep = func(Command) {
			if n++; n > stop {
				panic(killed{})
			}
		}
		func() {
			defer func() {
				if _, ok := recover().(killed); !ok {
					t.Error("it did not stop")
				}
			}()
			_, _ = w.r.Apply(t.Context(), ActionBackupRestoreSSH, []string{"disk", "0123abcd", RestoreSSHKeys, maxAuthTries}, nil)
		}()
		w.afterStep = nil
		got, err := w.host().effective(t.Context())
		if err != nil || got["port"][0] != "2222" || got["permitrootlogin"][0] != "no" {
			t.Errorf("stop %d: %v %v", stop, got, err)
		}
		here, err := readHereKey("ed25519")
		if err != nil || here.fingerprint == "" || here.private.Mode != 0o640 {
			t.Errorf("stop %d: %+v %v", stop, here, err)
		}
		// The previous keys stay until the change is taken back, and nothing comes on top of it before.
		w.addOldKey(t, "rsa")
		again := []string{"disk", "0123abcd", RestoreSSHKeys}
		if _, err := w.r.Apply(t.Context(), ActionBackupRestoreSSH, again, nil); !isRefused(err, "did not finish") || len(w.kept(t)) != 1 {
			t.Errorf("stop %d: %v, kept %v", stop, err, w.kept(t))
		}
	}
}

func TestSweepKeptKeysDeletesOnlyWhatIsOver(t *testing.T) {
	w := newRestoreSSHWorld(t)
	e := w.apply(t, RestoreSSHKeys)
	gone := w.path(previousKeysDir) + "/20300101T000000.000000Z-0a0b0c"
	if err := os.MkdirAll(gone, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	sweep := func() {
		if err := sweepKeptKeys(context.WithValue(ctx, runnerKey{}, w.r)); err != nil {
			t.Fatal(err)
		}
	}
	sweep()
	if got := w.kept(t); len(got) != 1 || !strings.HasSuffix(got[0], e.ID) {
		t.Errorf("kept %v", got)
	}
	e.ConfirmedAt = e.RevertOrderedAt.Add(time.Minute)
	if err := w.r.Journal.Write(e); err != nil {
		t.Fatal(err)
	}
	if sweep(); len(w.kept(t)) != 0 {
		t.Errorf("kept %v", w.kept(t))
	}
}

func TestSSHRuleValues(t *testing.T) {
	for name, tc := range map[string]struct{ good, bad []string }{
		"LoginGraceTime": {[]string{"30", "2m", "1m30s", "600"}, []string{"0", "29", "11m", "1h", "-1", "60 ", "m", "1x", "99999999999"}},
		"MaxStartups":    {[]string{"10", "10:30:100"}, []string{"1:30:60", "10:30", "10:0:100", "10:30:5", "10:30:100:1", "", ":"}},
		"MaxAuthTries":   {[]string{"3", "6"}, []string{"2", "7", "+3", "0x3", "3\n", "003000000"}},
		"LogLevel":       {[]string{"info", "VERBOSE"}, []string{"QUIET", "DEBUG", "INFO\nPort 1"}},
	} {
		for _, v := range tc.good {
			if clean, _, problem := sshRules[name].judge(v); problem != "" || clean == "" {
				t.Errorf("%s %q: %s", name, v, problem)
			}
		}
		for _, v := range tc.bad {
			if clean, _, problem := sshRules[name].judge(v); problem == "" || clean != "" {
				t.Errorf("%s %q was accepted", name, v)
			}
		}
	}
	for name := range sshRules {
		if neverRestored(name) != sshKeepsUnknown {
			t.Errorf("%s is allowed and never taken over at once", name)
		}
	}
}
