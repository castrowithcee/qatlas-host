package doctor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
)

// secretValue is made at run time, so no value of a credential stands in the repository.
func secretValue(t *testing.T) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "sample-" + hex.EncodeToString(b)
}

// storeAt fills the store below state with one key and one credential, both private.
func (f *fixture) storeAt(state string) (key, cred, value string) {
	f.t.Helper()
	value = secretValue(f.t)
	key, cred = filepath.Join(state, "deploy-key"), filepath.Join(state, "credentials", "api-token")
	f.dir(filepath.Join(state, "credentials"), 0o700)
	f.write(key, []byte(value), 0o600)
	f.write(cred, []byte(value), 0o600)
	return key, cred, value
}

func (f *fixture) onlyFinding(id string) kit.Finding {
	f.t.Helper()
	var got []kit.Finding
	for _, x := range f.run().Findings {
		if x.Check == id && x.Severity != kit.SeverityOK {
			got = append(got, x)
		}
	}
	if len(got) != 1 {
		f.t.Fatalf("findings of %s: %+v", id, got)
	}
	return got[0]
}

// noValue fails when a finding or its repair text carries the value.
func noValue(t *testing.T, f kit.Finding, value string) {
	t.Helper()
	text := strings.Join(append([]string{f.ID, f.Subject, f.Cause, f.NextStep, f.Repair.Summary}, f.Repair.Display...), "\n")
	if strings.Contains(text, value) {
		t.Errorf("the finding shows the value: %s", text)
	}
}

func TestHealthyCredentialStoreHasNoFinding(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.storeAt(DeployStateDir)
	f.setUpInstance()
	f.storeAt(aliceState)
	r := f.run()
	for _, id := range []string{"deploy-credentials", "instance-alice-credentials"} {
		if got, ok := r.Find(id); !ok || got.Severity != kit.SeverityOK {
			t.Errorf("%s: %+v (found %v)", id, got, ok)
		}
	}
}

func TestCredentialFileWithWideModeIsRepairedAndTheServiceRestarts(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	_, cred, value := f.storeAt(DeployStateDir)
	f.write(cred, []byte(value), 0o644)
	var c calls
	f.env.Run = c.run
	got := f.onlyFinding("deploy-credentials")
	if got.Subject != cred || got.Repair == nil || !strings.Contains(got.Cause, "mode is 0644") {
		t.Fatalf("finding %+v", got)
	}
	noValue(t, got, value)
	if last := got.Repair.Display[len(got.Repair.Display)-1]; last != "systemctl restart qhost-deploy" {
		t.Errorf("display %v", got.Repair.Display)
	}
	if err := got.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(c) != 3 || !strings.HasPrefix(c[1], "chmod 0600 "+filepath.Join(f.root, cred)) || c[2] != "systemctl restart qhost-deploy" {
		t.Errorf("commands %v", c)
	}
}

func TestCredentialsFolderWithWideModeIsRepaired(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.storeAt(DeployStateDir)
	f.dir(filepath.Join(DeployStateDir, "credentials"), 0o755)
	var c calls
	f.env.Run = c.run
	got := f.onlyFinding("deploy-credentials")
	if err := got.Repair.Run(context.Background()); err != nil || !strings.HasPrefix(c[len(c)-2], "chmod 0700 ") {
		t.Errorf("commands %v, error %v", c, err)
	}
}

func TestWrongOwnerInARootlessInstanceIsRepaired(t *testing.T) {
	f := newFixture(t)
	f.setUpInstance()
	_, _, value := f.storeAt(aliceState)
	f.env.LookupUser = func(name string) (uint32, error) {
		if name == "alice" {
			return uint32(os.Getuid()) + 1, nil
		}
		return uint32(os.Getuid()), nil
	}
	var c calls
	f.env.Run = c.run
	// The folder, the key and the credential each have the wrong owner.
	got, ok := f.run().Find("instance-alice-credentials.var-lib-qhost-deploy-alice-credentials-api-token")
	if !ok || got.Repair == nil || !strings.Contains(got.Cause, "owner is uid") {
		t.Fatalf("finding %+v", got)
	}
	noValue(t, got, value)
	if err := got.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(c, "\n")
	if !strings.Contains(joined, "chown -h alice ") || !strings.HasSuffix(joined, "systemctl restart "+aliceUnit) {
		t.Errorf("commands %v", c)
	}
}

func TestSymlinkInTheStoreIsSetAsideWithoutFollowing(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	_, cred, value := f.storeAt(DeployStateDir)
	f.env.Now = func() time.Time { return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC) }
	target := filepath.Join(f.root, "outside")
	if err := os.WriteFile(target, []byte(value), 0o644); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(f.root, cred)
	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, full); err != nil {
		t.Fatal(err)
	}
	var c calls
	f.env.Run = c.run
	got := f.onlyFinding("deploy-credentials")
	if got.Repair == nil || !strings.Contains(got.Cause, "symbolic link") {
		t.Fatalf("finding %+v", got)
	}
	noValue(t, got, value)
	if err := got.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	aside := filepath.Join(f.root, DeployStateDir, "aside-credentials-api-token.aside-20300102T030405Z")
	if info, err := os.Lstat(aside); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link is not at the new name: %v", err)
	}
	if _, err := os.Lstat(full); !os.IsNotExist(err) {
		t.Errorf("the name is still taken: %v", err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("the target was touched: %v %v", info, err)
	}
	if len(c) != 1 || c[0] != "systemctl restart qhost-deploy" {
		t.Errorf("commands %v", c)
	}
	if r := f.run(); r.HasError() {
		t.Errorf("findings after the repair %v", severities(r))
	}
}

func TestSymlinkedCredentialsFolderIsSetAsideNotEntered(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.storeAt(DeployStateDir)
	other := filepath.Join(f.root, "elsewhere")
	if err := os.Rename(filepath.Join(f.root, DeployStateDir, "credentials"), other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(f.root, DeployStateDir, "credentials")); err != nil {
		t.Fatal(err)
	}
	f.env.Run = (&calls{}).run
	got := f.onlyFinding("deploy-credentials")
	if got.Repair == nil || got.Subject != DeployStateDir+"/credentials" || !strings.Contains(got.Cause, "symbolic link") {
		t.Fatalf("finding %+v", got)
	}
	if err := got.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(other, "api-token")); err != nil {
		t.Errorf("the target was changed: %v", err)
	}
}

func TestHardlinkedCredentialIsReplacedByAPrivateCopy(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	_, cred, value := f.storeAt(DeployStateDir)
	outside := filepath.Join(f.root, "second-name")
	if err := os.Link(filepath.Join(f.root, cred), outside); err != nil {
		t.Fatal(err)
	}
	var c calls
	f.env.Run = c.run
	got := f.onlyFinding("deploy-credentials")
	if got.Repair == nil || !strings.Contains(got.Cause, "2 names") || !strings.Contains(got.Repair.Summary, "outside the store may remain") {
		t.Fatalf("finding %+v", got)
	}
	noValue(t, got, value)
	if err := got.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	wantPrivateCopy(t, filepath.Join(f.root, cred), value)
	if left, _ := os.ReadFile(outside); string(left) != value {
		t.Error("the other name lost its content")
	}
	if entries, _ := os.ReadDir(filepath.Dir(filepath.Join(f.root, cred))); len(entries) != 1 {
		t.Errorf("leftovers in the store: %v", entries)
	}
	if len(c) != 1 || c[0] != "systemctl restart qhost-deploy" {
		t.Errorf("commands %v", c)
	}
	if r := f.run(); r.HasError() {
		t.Errorf("findings after the repair %v", severities(r))
	}
}

func wantPrivateCopy(t *testing.T, p, value string) {
	t.Helper()
	info, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	st := info.Sys().(*syscall.Stat_t)
	data, _ := os.ReadFile(p)
	if st.Nlink != 1 || info.Mode().Perm() != 0o600 || int(st.Uid) != os.Getuid() || string(data) != value {
		t.Errorf("copy: nlink %d, mode %v, uid %d", st.Nlink, info.Mode(), st.Uid)
	}
}

func TestUnexpectedEntryInTheStoreIsReportedWithoutRepair(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	state := DeployStateDir
	f.storeAt(state)
	f.write(filepath.Join(state, "credentials", "Not-A-Name"), []byte(secretValue(t)), 0o600)
	f.write(filepath.Join(state, ".tmp-leftover"), nil, 0o600)
	got := f.onlyFinding("deploy-credentials")
	if got.Repair != nil || got.Subject != state+"/credentials/Not-A-Name" {
		t.Fatalf("finding %+v", got)
	}
	f.dir(filepath.Join(state, "credentials", "folder"), 0o700)
	if r := f.run(); fmt.Sprint(severities(r)["deploy-credentials.var-lib-qhost-deploy-credentials-folder"]) != "error" {
		t.Errorf("a folder in the store is no finding: %v", severities(r))
	}
}
