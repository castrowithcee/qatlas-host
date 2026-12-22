package hostchange

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func demoStationBlob(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(k.Marshal())
}

// stationsWorld plays the step of this file next to those of the other station actions.
type stationsWorld struct{ stationWorld }

func (w stationsWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Argv[0] == stepRestoreStations {
		return runRestoreStationsStep(ctx, c)
	}
	return w.stationWorld.Run(ctx, c)
}

// restoreStationsFixture is a host with both key files and a snapshot of an old server.
func restoreStationsFixture(t *testing.T, here string) (*fileFixture, *restoreWorld, map[string]string) {
	t.Helper()
	snap := newRestoreWorld(t)
	f, read := stationFixture(t, here)
	f.runner.Exec = stationsWorld{stationWorld{f.fileWorld}}
	propose := stationKeysFiles[StationRolePropose]
	mkdir(t, filepath.Dir(propose), 0o755)
	if err := os.WriteFile(propose, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return f, snap, map[string]string{StationRoleRead: read, StationRolePropose: propose}
}

func snapshotKeys(snap *restoreWorld, role string, lines ...string) {
	snap.snapshot[stationSnapshotFolders[role]+"/authorized_keys"] = strings.Join(lines, "\n") + "\n"
}

func stationChecks(t *testing.T) map[string]RestoreCheck {
	t.Helper()
	found, err := CheckRestoreStations(t.Context(), "disk", "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]RestoreCheck{}
	for _, c := range found {
		out[c.ID] = c
	}
	return out
}

func applyStations(t *testing.T, r *Runner, ids ...string) (Result, error) {
	t.Helper()
	return r.Apply(t.Context(), ActionBackupRestoreStations, append([]string{"disk", "0123abcd"}, ids...), nil)
}

func readKeys(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// wantStationList checks the entries of a snapshot with an invitation of gamma, alpha to read and beta to propose.
func wantStationList(t *testing.T) {
	t.Helper()
	got := stationChecks(t)
	if c := got["station:alpha"]; c.Problem != "" || !strings.Contains(c.Name, "may only read, SHA256:") {
		t.Fatalf("alpha %+v", c)
	}
	if c := got["station:beta"]; !strings.Contains(c.Name, "may read and propose") {
		t.Fatalf("beta %+v", c)
	}
	if c := got["old-line-read-1"]; c.Name != "open invitation of gamma" || got["station:gamma"].ID != "" {
		t.Fatalf("invitation %+v", c)
	}
}

func TestRestoreStationsTakesBothAccountsAndUndoRemovesOnlyThem(t *testing.T) {
	own := stationLineOf("own", demoStationBlob(t), StationRoleRead, "") + "\n# written by hand\n"
	f, snap, files := restoreStationsFixture(t, own)
	alpha := stationLineOf("alpha", demoStationBlob(t), StationRoleRead, "")
	beta := stationLineOf("beta", demoStationBlob(t), StationRolePropose, "")
	invite := InviteLine("gamma", "20300101000000Z", demoStationBlob(t), StationRoleRead, true)
	snapshotKeys(snap, StationRoleRead, invite, alpha)
	voucher := VoucherComment(base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize)))
	snapshotKeys(snap, StationRolePropose, beta+voucher)

	wantStationList(t)
	res, err := applyStations(t, f.runner, "station:alpha", "station:beta")
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	if readKeys(t, files[StationRoleRead]) != own+alpha+"\n" || readKeys(t, files[StationRolePropose]) != beta+"\n" {
		t.Fatalf("read:\n%s\npropose:\n%s", readKeys(t, files[StationRoleRead]), readKeys(t, files[StationRolePropose]))
	}
	// A second run changes nothing.
	for _, id := range []string{"station:alpha", "station:beta"} {
		if !stationChecks(t)[id].Present {
			t.Errorf("%s is not present", id)
		}
	}
	if _, err := applyStations(t, f.runner, "station:alpha"); err == nil || !strings.Contains(err.Error(), "here already") {
		t.Errorf("second run: %v", err)
	}
	added := stationLineOf("later", demoStationBlob(t), StationRoleRead, "") + "\n"
	if err := os.WriteFile(files[StationRoleRead], []byte(readKeys(t, files[StationRoleRead])+added), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if readKeys(t, files[StationRoleRead]) != own+added || readKeys(t, files[StationRolePropose]) != "" {
		t.Errorf("after undo:\n%s\npropose:\n%s", readKeys(t, files[StationRoleRead]), readKeys(t, files[StationRolePropose]))
	}
}

func TestRestoreStationsTakesNoForeignLine(t *testing.T) {
	f, snap, files := restoreStationsFixture(t, "")
	blob := demoStationBlob(t)
	good := stationLineOf("alpha", blob, StationRoleRead, "")
	bad := []string{
		strings.Replace(good, "control serve", "control pair", 1),
		strings.Replace(good, "serve alpha", "serve alpha; sh", 1),
		strings.Replace(good, `alpha" `, `alpha",permitopen="localhost:22" `, 1),
		strings.TrimPrefix(good, "restrict,"),
		"no-pty," + good,
		good + "\r",
		good + " extra",
		strings.Replace(good, "role=read", "role=propose", 1),
		strings.Replace(good, "ssh-ed25519", "ssh-rsa", 1),
		"ssh-ed25519 " + blob,
		strings.Replace(good, blob, "AAAA", 1),
		good + " escrow=nothing",
		good + VoucherComment(base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))),
	}
	snapshotKeys(snap, StationRoleRead, bad...)
	got := stationChecks(t)
	for i := range bad {
		c, ok := got["old-line-read-"+strconv.Itoa(i+1)]
		if !ok || c.Problem == "" || strings.Contains(c.Problem+c.Name, blob) {
			t.Errorf("line %d %q: %+v", i+1, bad[i], c)
		}
	}
	for id := range got {
		if strings.HasPrefix(id, RestoreStationPrefix) {
			t.Errorf("taken: %s", id)
		}
	}
	if _, err := applyStations(t, f.runner, "station:alpha"); err == nil || readKeys(t, files[StationRoleRead]) != "" {
		t.Errorf("apply: %v", err)
	}

	// A line break inside a line makes two lines, neither of which is taken.
	snapshotKeys(snap, StationRoleRead, strings.Replace(good, " ssh-ed25519", "\nssh-ed25519", 1))
	if got := stationChecks(t); got["old-line-read-1"].Problem == "" || got["old-line-read-2"].Problem == "" || got["station:alpha"].ID != "" {
		t.Errorf("broken line: %+v", got)
	}
	snapshotKeys(snap, StationRoleRead, slices.Repeat([]string{"#"}, maxStationLines+1)...)
	if got := stationChecks(t); !strings.Contains(got["old-file-read"].Problem, "lines") {
		t.Errorf("too many lines: %+v", got)
	}
}

func TestRestoreStationsKeepsNamesAndKeysThatAreHere(t *testing.T) {
	blob := demoStationBlob(t)
	here := stationLineOf("alpha", demoStationBlob(t), StationRoleRead, "") + "\n" + stationLineOf("other", blob, StationRoleRead, "") + "\n"
	f, snap, files := restoreStationsFixture(t, here)
	snapshotKeys(snap, StationRoleRead, stationLineOf("alpha", demoStationBlob(t), StationRoleRead, ""), stationLineOf("beta", blob, StationRoleRead, ""))
	got := stationChecks(t)
	if !strings.Contains(got["station:alpha"].Problem, "another key") || !got["station:beta"].Present {
		t.Fatalf("%+v", got)
	}
	if _, err := applyStations(t, f.runner, "station:alpha"); err == nil || readKeys(t, files[StationRoleRead]) != here {
		t.Errorf("apply: %v", err)
	}
}

func TestRestoreStationsNeedsTheAccounts(t *testing.T) {
	_, snap, files := restoreStationsFixture(t, "")
	if err := os.Remove(files[StationRolePropose]); err != nil {
		t.Fatal(err)
	}
	snapshotKeys(snap, StationRolePropose, stationLineOf("beta", demoStationBlob(t), StationRolePropose, ""))
	if c := stationChecks(t)["station:beta"]; !strings.Contains(c.Problem, "qhost update migrate") {
		t.Errorf("%+v", c)
	}
}

func TestARestoredStationStartsWithoutTheGrantsOfAnEarlierOne(t *testing.T) {
	f, snap, _ := restoreStationsFixture(t, "")
	snapshotKeys(snap, StationRolePropose, stationLineOf("beta", demoStationBlob(t), StationRolePropose, ""))
	res, err := applyStations(t, f.runner, "station:beta")
	if err != nil {
		t.Fatal(err)
	}
	added := couplingOf(t, "beta")
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if undone := couplingOf(t, "beta"); added == "" || undone == "" || undone == added {
		t.Errorf("marks %q, after the undo %q", added, undone)
	}
}
