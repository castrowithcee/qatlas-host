package pairings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestPairingsOfFormat4StandAndAreWrittenWithAChangeOnly(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema":4,"pairings":[{"address":"a","port":22,"host_key_type":"t","host_key_fingerprint":"f","id":"x","role":"read",` +
		`"paired_at":"2030-01-02T03:04:05Z","key_fingerprint":"SHA256:k","group":"Family"}]}`
	ok(t, os.WriteFile(filepath.Join(dir, File), []byte(doc), 0o600))
	s := Open(Folder(dir))
	list, err := s.List()
	ok(t, err)
	if len(list) != 1 || list[0].Waiting() || readFile(t, dir, File) != doc {
		t.Fatalf("list = %+v", list)
	}
	ok(t, s.RenameGroup("Family", "Friends"))
	if got := readFile(t, dir, File); !strings.Contains(got, `"schema": 5`) || strings.Contains(got, "admission") {
		t.Fatalf("file = %s", got)
	}
	ok(t, os.WriteFile(filepath.Join(dir, File), []byte(strings.Replace(doc, `"group":"Family"`, `"admission":"open"`, 1)), 0o600))
	if _, err := s.List(); err == nil {
		t.Fatal("a pairing of format 4 waits for its admission")
	}
}

// waitingPairing is a pairing of a list of another control station.
func waitingPairing(address, hostKey, admission string) Pairing {
	return Pairing{Address: address, Port: 22, HostKeyType: "t", HostKeyFingerprint: hostKey, ID: "laptop", Role: "read", KeyFingerprint: "SHA256:k", Admission: admission}
}

func notRejected(p Pairing) bool { return p.Admission != control.ProposalRejected }

func importInto(t *testing.T, s *Store, save bool, want []string, list ...Pairing) []Pairing {
	t.Helper()
	got, err := s.Import(list, notRejected, save)
	ok(t, err)
	if !slices.Equal(got, want) {
		t.Fatalf("import = %v, want %v", got, want)
	}
	now, err := s.List()
	ok(t, err)
	return now
}

func TestAnImportAddsNewHostsAndNeverChangesOneThatStands(t *testing.T) {
	dir := t.TempDir()
	s := Open(Folder(dir))
	standing := waitingPairing("a", "fa", "")
	standing.Group, standing.Role, standing.ID = "Family", "propose", "office"
	ok(t, s.Add(standing))

	list := []Pairing{waitingPairing("elsewhere", "fa", "open"), waitingPairing("a", "other", "open"), waitingPairing("b", "fb", "open"), waitingPairing("c", "fc", "rejected")}
	want := []string{control.DeviceHostKept, control.DeviceHostConflict, control.DeviceHostNew, control.DeviceHostSkipped}
	before := readFile(t, dir, File)
	importInto(t, s, false, want, list...)
	if readFile(t, dir, File) != before {
		t.Fatal("a look at the import changed the file")
	}
	now := importInto(t, s, true, want, list...)
	if len(now) != 2 || now[0] != standing || now[1].Address != "b" || !now[1].Waiting() {
		t.Fatalf("pairings %+v", now)
	}
}

func TestAHostThatWaitsTakesItsStateFromANewerListUntilItIsAdmitted(t *testing.T) {
	s := Open(Folder(t.TempDir()))
	importInto(t, s, true, []string{control.DeviceHostNew}, waitingPairing("b", "fb", "open"))
	newer := waitingPairing("moved", "fb", control.DeviceNotRead)
	newer.ID, newer.Group = "laptop-2", "Nobody"
	if now := importInto(t, s, true, []string{control.DeviceHostKept}, newer); now[0].Admission != "open" || now[0].ID != "laptop" {
		t.Fatalf("a list that knows nothing new = %+v", now)
	}
	newer.Admission = "rejected"
	now := importInto(t, s, true, []string{control.DeviceHostUpdated}, newer)
	if p := now[0]; p.Admission != "rejected" || p.ID != "laptop-2" || p.Address != "b" || p.Group != "" {
		t.Fatalf("a newer list = %+v", p)
	}
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	ok(t, s.Admit(now[0], at))
	if now = importInto(t, s, true, []string{control.DeviceHostKept}, newer); now[0].Waiting() || !now[0].PairedAt.Equal(at) {
		t.Fatalf("an admitted host = %+v", now)
	}
}
